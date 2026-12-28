// Package infra 创建外部依赖的客户端，并检查它们是否可用。
package infra

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/elastic/go-elasticsearch/v8"
	_ "github.com/go-sql-driver/mysql" // 注册 MySQL 驱动
	"github.com/jmoiron/sqlx"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/redis/go-redis/v9"
	"github.com/twmb/franz-go/pkg/kgo"

	"folio/internal/config"
)

// checkTimeout 是单个依赖连通检查的超时。
const checkTimeout = time.Second

// Deps 是进程持有的全部外部依赖客户端。客户端都是并发安全的，整个进程共用一份。
type Deps struct {
	MySQL       *sqlx.DB
	Redis       *redis.Client
	Kafka       *kgo.Client
	ES          *elasticsearch.Client
	MinIO       *minio.Client
	MinIOUpload *minio.Client

	minioBucket string
	esTransport *http.Transport
}

// ES 的并发搜索会在短时间内同时归还多条连接。只调整独立传输层的空闲池，保留代理和超时设置。
func elasticTransport() (*http.Transport, error) {
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, fmt.Errorf("cannot clone default HTTP transport")
	}
	tr := base.Clone()
	tr.MaxIdleConnsPerHost = 64
	return tr, nil
}

// Open 创建全部客户端。创建时不会连接依赖（各客户端都是按需建连），是否可用由 Check 判断。
// 先创建不持有连接的客户端（ES、MinIO），这样后面出错时需要释放的资源最少。
func Open(cfg *config.Config) (*Deps, error) {
	tr, err := elasticTransport()
	if err != nil {
		return nil, err
	}
	es, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: cfg.Elasticsearch.Addresses, Transport: tr})
	if err != nil {
		return nil, fmt.Errorf("create elasticsearch client: %w", err)
	}

	mc, err := minio.New(cfg.MinIO.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.MinIO.AccessKey, cfg.MinIO.SecretKey, ""),
		Secure: cfg.MinIO.UseSSL,
	})
	if err != nil {
		return nil, fmt.Errorf("create minio client: %w", err)
	}

	upload := mc
	if cfg.MinIO.UploadURL != "" {
		u, err := url.Parse(cfg.MinIO.UploadURL)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") ||
			u.Path != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return nil, fmt.Errorf("minio upload_url must be an http or https origin")
		}
		// 签名绑定客户端看到的 Host。指定本地桶的区域，签发时无需从公网入口探测桶。
		upload, err = minio.New(u.Host, &minio.Options{
			Creds:  credentials.NewStaticV4(cfg.MinIO.AccessKey, cfg.MinIO.SecretKey, ""),
			Secure: u.Scheme == "https", Region: "us-east-1", BucketLookup: minio.BucketLookupPath,
		})
		if err != nil {
			return nil, fmt.Errorf("create minio upload signer: %w", err)
		}
	}

	db, err := sqlx.Open("mysql", cfg.MySQL.DSN)
	if err != nil {
		return nil, fmt.Errorf("open mysql: %w", err)
	}
	db.SetMaxOpenConns(cfg.MySQL.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MySQL.MaxIdleConns)

	kafka, err := kgo.NewClient(kgo.SeedBrokers(cfg.Kafka.Brokers...), kgo.RequiredAcks(kgo.AllISRAcks()))
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("create kafka client: %w", err)
	}

	return &Deps{
		MySQL:       db,
		Redis:       redis.NewClient(&redis.Options{Addr: cfg.Redis.Addr, ContextTimeoutEnabled: true}),
		Kafka:       kafka,
		ES:          es,
		esTransport: tr,
		MinIO:       mc,
		MinIOUpload: upload,
		minioBucket: cfg.MinIO.Bucket,
	}, nil
}

// Close 释放连接池和独立的 ES 空闲连接。
// 进程正在退出，关闭失败不影响结果，因此忽略错误。
func (d *Deps) Close() {
	if d.esTransport != nil {
		d.esTransport.CloseIdleConnections()
	}
	d.Kafka.Close()
	_ = d.Redis.Close()
	_ = d.MySQL.Close()
}

// CheckResult 是一个依赖的连通检查结果。Err 为 nil 表示可用。
type CheckResult struct {
	Name string
	Err  error
}

// 依赖的名字，用于 Check 只检查其中几个。
const (
	DepMySQL         = "mysql"
	DepRedis         = "redis"
	DepKafka         = "kafka"
	DepElasticsearch = "elasticsearch"
	DepMinIO         = "minio"
)

// Check 依次检查 names 指定的依赖（不传则检查全部），每个依赖最多等待 checkTimeout。
func (d *Deps) Check(ctx context.Context, names ...string) []CheckResult {
	checks := []struct {
		name  string
		check func(ctx context.Context) error
	}{
		{DepMySQL, d.MySQL.PingContext},
		{DepRedis, func(ctx context.Context) error { return d.Redis.Ping(ctx).Err() }},
		{DepKafka, d.Kafka.Ping},
		{DepElasticsearch, d.pingElasticsearch},
		{DepMinIO, d.pingMinIO},
	}

	var results []CheckResult
	for _, c := range checks {
		if len(names) > 0 && !slices.Contains(names, c.name) {
			continue
		}
		results = append(results, CheckResult{c.name, withTimeout(ctx, c.check)})
	}
	return results
}

// withTimeout 以 checkTimeout 为上限执行一次检查。
func withTimeout(ctx context.Context, check func(ctx context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	return check(ctx)
}

// pingElasticsearch 检查 ES 是否可达。ES 返回非 2xx 时请求本身不报错，需要看状态码。
func (d *Deps) pingElasticsearch(ctx context.Context) error {
	res, err := d.ES.Ping(d.ES.Ping.WithContext(ctx))
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.IsError() {
		return fmt.Errorf("elasticsearch ping: %s", res.Status())
	}
	return nil
}

// pingMinIO 检查部署时初始化的存储桶是否可用。
func (d *Deps) pingMinIO(ctx context.Context) error {
	exists, err := d.MinIO.BucketExists(ctx, d.minioBucket)
	if err == nil && !exists {
		return fmt.Errorf("bucket %s does not exist", d.minioBucket)
	}
	return err
}

// FirstError 返回检查结果中的第一个错误（带依赖名），全部可用时返回 nil。
func FirstError(results []CheckResult) error {
	for _, r := range results {
		if r.Err != nil {
			return fmt.Errorf("%s: %w", r.Name, r.Err)
		}
	}
	return nil
}
