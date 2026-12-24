// Package config 在进程启动时加载一次配置，之后只读。
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// Config 是 api 和 worker 共用的配置。
type Config struct {
	API           APIConfig           `yaml:"api"`
	Auth          AuthConfig          `yaml:"auth"`
	Worker        WorkerConfig        `yaml:"worker"`
	MySQL         MySQLConfig         `yaml:"mysql"`
	Redis         RedisConfig         `yaml:"redis"`
	Kafka         KafkaConfig         `yaml:"kafka"`
	Elasticsearch ElasticsearchConfig `yaml:"elasticsearch"`
	MinIO         MinIOConfig         `yaml:"minio"`
}

// APIConfig 是 HTTP 服务的配置。
type APIConfig struct {
	Addr            string        `yaml:"addr"`
	ShutdownTimeout time.Duration `yaml:"shutdown_timeout"`
}

// AuthConfig 是 JWT 签名密钥的位置（PEM 文件）。
type AuthConfig struct {
	PrivateKeyPath string `yaml:"private_key_path"`
	PublicKeyPath  string `yaml:"public_key_path"`
}

// WorkerConfig 是 worker 的配置。
type WorkerConfig struct {
	ShutdownTimeout   time.Duration `yaml:"shutdown_timeout"`
	OutboxConcurrency int           `yaml:"outbox_concurrency"`
	OutboxRetention   time.Duration `yaml:"outbox_retention"`
	SearchConsumers   int           `yaml:"search_consumers"`
	CacheConsumers    int           `yaml:"cache_consumers"`
}

// MySQLConfig 是 MySQL 连接与连接池的配置。
type MySQLConfig struct {
	DSN          string `yaml:"dsn"`
	MaxOpenConns int    `yaml:"max_open_conns"`
	MaxIdleConns int    `yaml:"max_idle_conns"`
}

// RedisConfig 是 Redis 连接的配置。
type RedisConfig struct {
	Addr string `yaml:"addr"`
}

// KafkaConfig 是 Kafka 连接的配置。
type KafkaConfig struct {
	Brokers []string `yaml:"brokers"`
}

// ElasticsearchConfig 是 Elasticsearch 连接的配置。
type ElasticsearchConfig struct {
	Addresses []string `yaml:"addresses"`
}

// MinIOConfig 是对象存储的配置。
type MinIOConfig struct {
	Endpoint  string `yaml:"endpoint"`
	UploadURL string `yaml:"upload_url"` // 客户端可访问的 S3 入口，空时使用 endpoint
	AccessKey string `yaml:"access_key"`
	SecretKey string `yaml:"secret_key"`
	Bucket    string `yaml:"bucket"`
	UseSSL    bool   `yaml:"use_ssl"`
	// PublicBaseURL 是用于生成图片引用的 API 地址，不含路径。
	PublicBaseURL string `yaml:"public_base_url"`
}

// Load 读取并校验 path 指向的 YAML 配置。
// 文件中出现未知字段时报错，避免拼错的配置项被静默忽略。
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}

	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)

	var cfg Config
	if err := decoder.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("invalid config %s: %w", path, err)
	}
	return &cfg, nil
}

// validate 只检查「缺了就无法启动」的配置项。
func (c *Config) validate() error {
	var errs []error
	if c.API.Addr == "" {
		errs = append(errs, errors.New("api.addr is required"))
	}
	if c.API.ShutdownTimeout <= 0 {
		errs = append(errs, errors.New("api.shutdown_timeout must be positive"))
	}
	if c.Worker.ShutdownTimeout <= 0 {
		errs = append(errs, errors.New("worker.shutdown_timeout must be positive"))
	}
	if c.Worker.OutboxConcurrency <= 0 {
		errs = append(errs, errors.New("worker.outbox_concurrency must be positive"))
	}
	if c.Worker.OutboxRetention <= 0 {
		errs = append(errs, errors.New("worker.outbox_retention must be positive"))
	}
	if c.Worker.SearchConsumers <= 0 {
		errs = append(errs, errors.New("worker.search_consumers must be positive"))
	}
	if c.Worker.CacheConsumers <= 0 {
		errs = append(errs, errors.New("worker.cache_consumers must be positive"))
	}
	if c.MySQL.DSN == "" {
		errs = append(errs, errors.New("mysql.dsn is required"))
	}
	if c.Redis.Addr == "" {
		errs = append(errs, errors.New("redis.addr is required"))
	}
	if len(c.Kafka.Brokers) == 0 {
		errs = append(errs, errors.New("kafka.brokers is required"))
	}
	if len(c.Elasticsearch.Addresses) == 0 {
		errs = append(errs, errors.New("elasticsearch.addresses is required"))
	}
	if c.MinIO.Endpoint == "" || c.MinIO.Bucket == "" || c.MinIO.PublicBaseURL == "" {
		errs = append(errs, errors.New("minio.endpoint, minio.bucket and minio.public_base_url are required"))
	}
	return errors.Join(errs...)
}
