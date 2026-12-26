package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"

	"folio/internal/infra"
	"folio/internal/search"
)

// 只写当前项目的物理索引。启动时还需核对读别名、数据库和各个容器端口。
const index = "folio_posts_v3"

type writer struct {
	deps             *infra.Deps
	url, bucket, api string
	client           *http.Client
}

func (w *writer) request(ctx context.Context, method, path string, data []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, w.url+path, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	content := "application/json"
	if strings.HasSuffix(path, "/_bulk") {
		content = "application/x-ndjson"
	}
	req.Header.Set("Content-Type", content)
	res, err := w.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	buf, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("索引 %s %s 返回 %d", method, path, res.StatusCode)
	}
	return buf, nil
}

func checkBulk(data []byte, ids []string) error {
	var resp struct {
		Errors bool
		Items  []struct {
			Index struct {
				ID     string `json:"_id"`
				Status int
				Error  struct{ Type string }
			}
		}
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return err
	}
	if len(ids) != len(resp.Items) {
		return fmt.Errorf("索引回执条数不符 %d/%d", len(resp.Items), len(ids))
	}
	for i, item := range resp.Items {
		v := item.Index
		if v.ID != ids[i] || (v.Status != 201 && v.Status != 200) || v.Error.Type != "" {
			return fmt.Errorf("索引项 %s 失败 %d %s", ids[i], v.Status, v.Error.Type)
		}
	}
	if resp.Errors {
		return fmt.Errorf("索引报告批量写入失败")
	}
	return nil
}

func (w *writer) bulk(ctx context.Context, b *batch) error {
	var buf bytes.Buffer
	buf.Grow(len(b.Data) * 3)
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	ids := make([]string, 0, len(b.Rows))
	for _, r := range b.Rows {
		id := r.Post.ID.String()
		ids = append(ids, id)
		fmt.Fprintf(&buf, "{\"index\":{\"_id\":\"%s\",\"version\":1,\"version_type\":\"external_gte\"}}\n", id)
		if err := enc.Encode(search.PublicDocument(&r.Post, r.Body)); err != nil {
			return err
		}
	}
	data, err := w.request(ctx, http.MethodPost, "/"+index+"/_bulk", buf.Bytes())
	if err != nil {
		return err
	}
	return checkBulk(data, ids)
}

// 私有对象先落盘。重放碰到相同 key 只核对内容，绝不覆盖已存在对象。
func (w *writer) upload(ctx context.Context, b *batch) error {
	mc := w.deps.MinIO
	opts := minio.PutObjectOptions{ContentType: "application/octet-stream", DisableMultipart: true}
	opts.SetMatchETagExcept("*")
	n := int64(len(b.Data))
	info, err := mc.PutObject(ctx, w.bucket, b.Object, bytes.NewReader(b.Data), n, opts)
	if err == nil {
		if info.Size != n {
			return fmt.Errorf("对象上传字节数不符")
		}
		return nil
	}
	if minio.ToErrorResponse(err).StatusCode != http.StatusPreconditionFailed {
		return err
	}
	obj, err := mc.GetObject(ctx, w.bucket, b.Object, minio.GetObjectOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = obj.Close() }()
	h := sha256.New()
	got, err := io.Copy(h, io.LimitReader(obj, n+1))
	if err != nil {
		return err
	}
	sum := sha256.Sum256(b.Data)
	if got != n || !bytes.Equal(h.Sum(nil), sum[:]) {
		return fmt.Errorf("同名归档内容冲突")
	}
	return nil
}

func tuple(n, columns int) string {
	group := "(" + strings.TrimSuffix(strings.Repeat("?,", columns), ",") + ")"
	return strings.TrimSuffix(strings.Repeat(group+",", n), ",")
}

func (w *writer) insert(ctx context.Context, b *batch) error {
	tx, err := w.deps.MySQL.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `INSERT INTO scale_batches
    (seq, fingerprint, object_key, posts, answers, text_bytes, stored_bytes)
    VALUES (?,?,?,?,?,?,?)`, b.Number, b.Fingerprint[:], b.Object, len(b.Rows), b.Answers, b.TextBytes, len(b.Data))
	if err != nil {
		return err
	}
	posts := make([]any, 0, len(b.Rows)*10)
	origins := make([]any, 0, len(b.Rows)*7)
	for i := range b.Rows {
		r := &b.Rows[i]
		p := &r.Post
		posts = append(posts, p.ID, p.AuthorID, p.Title, p.Description, p.Tags, p.ContentKey, p.ContentSize, p.CreatedAt, p.CreatedAt, p.PublishedAt)
		origins = append(origins, p.ID, b.Number, r.Site, r.SourceID, r.Digest[:], r.Bytes, r.Answers)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO posts
      (id,author_id,title,description,tags,content_key,content_size,created_at,updated_at,published_at) VALUES `+tuple(len(b.Rows), 10), posts...)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO scale_origins
      (post_id,seq,site,source_id,body_sha256,text_bytes,answers) VALUES `+tuple(len(b.Rows), 7), origins...)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// MySQL 事务同时落帖子、来源和待索引标记。ES 全部单项确认后才推进检查点。
// 任一阶段被打断都可以用原命令重放，无须清空库表或重传成功的归档。
func (w *writer) write(ctx context.Context, b *batch) error {
	var digest []byte
	var done bool
	db := w.deps.MySQL
	err := db.QueryRowContext(ctx, "SELECT fingerprint,indexed FROM scale_batches WHERE seq=?", b.Number).Scan(&digest, &done)
	switch err {
	case sql.ErrNoRows:
		if err := w.upload(ctx, b); err != nil {
			return fmt.Errorf("归档上传: %w", err)
		}
		if err := w.insert(ctx, b); err != nil {
			return fmt.Errorf("事务写入: %w", err)
		}
	case nil:
		if !bytes.Equal(digest, b.Fingerprint[:]) {
			return fmt.Errorf("批次指纹不符，停止续写")
		}
		if done {
			return nil
		}
	default:
		return err
	}
	if err := w.bulk(ctx, b); err != nil {
		return fmt.Errorf("索引写入: %w", err)
	}
	_, err = db.ExecContext(ctx, "UPDATE scale_batches SET indexed=1 WHERE seq=? AND fingerprint=?", b.Number, b.Fingerprint[:])
	return err
}

func (w *writer) retry(ctx context.Context, b *batch) error {
	var err error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Second << uint(attempt-1)):
			}
		}
		if err = w.write(ctx, b); err == nil {
			return nil
		}
	}
	return fmt.Errorf("第 %d 批写入失败: %w", b.Number, err)
}
