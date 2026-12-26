package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"

	"folio/internal/idgen"
	"folio/internal/postpack"
)

type archiveInfo struct {
	Seq, Posts int
	Stored     int64 `db:"stored_size"`
	Object     string
}

type storedPost struct {
	ID               idgen.ID
	Title, Key, Body string
	Size, Offset     int
	Author, Revision uint64
}

func checkArchive(a archiveInfo, rows []storedPost, data []byte) error {
	sum := sha256.Sum256(data)
	if int64(len(data)) != a.Stored || postpack.Object(sum) != a.Object || len(rows) != a.Posts {
		return fmt.Errorf("归档长度、摘要或记录数不一致")
	}
	for i := range rows {
		part, ok := strings.CutPrefix(rows[i].Key, a.Object+"@")
		off, _, colon := strings.Cut(part, ":")
		start, err := strconv.Atoi(off)
		if !ok || !colon || err != nil || start < 0 {
			return fmt.Errorf("归档偏移无效")
		}
		rows[i].Offset = start
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Offset < rows[j].Offset })
	pos := 0
	for i := range rows {
		r := &rows[i]
		if pos != r.Offset || r.Size < 2 || r.Size > len(data)-pos {
			return fmt.Errorf("正文区间有重叠、空洞或越界")
		}
		segment := data[pos : pos+r.Size]
		key, err := postpack.Key(sum, int64(pos), r.ID, segment)
		if err != nil || key != r.Key {
			return fmt.Errorf("原始正文与数据库记录不对应 %s", r.ID)
		}
		r.Body = string(segment)
		pos += r.Size
	}
	if pos != len(data) {
		return fmt.Errorf("存在未归属任何帖子的字节")
	}
	return nil
}

func (w *writer) readPack(ctx context.Context, a archiveInfo) ([]storedPost, error) {
	if a.Stored > postpack.MaxPackSize || a.Stored <= 0 || a.Posts < 1 || a.Posts > batchSize || !strings.HasPrefix(a.Object, postpack.Prefix) {
		return nil, fmt.Errorf("归档检查点无效")
	}
	rows, err := w.deps.MySQL.QueryContext(ctx, `SELECT p.id,p.title,p.content_key,p.content_size,p.author_id,p.revision
        FROM scale_origins o JOIN posts p ON p.id=o.post_id
        WHERE o.seq=? AND p.deleted_at IS NULL AND p.hidden_at IS NULL AND p.visibility='public'`, a.Seq)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	posts := make([]storedPost, 0, a.Posts)
	for rows.Next() {
		var p storedPost
		if err := rows.Scan(&p.ID, &p.Title, &p.Key, &p.Size, &p.Author, &p.Revision); err != nil {
			return nil, err
		}
		posts = append(posts, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	obj, err := w.deps.MinIO.GetObject(ctx, w.bucket, a.Object, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = obj.Close() }()
	data, err := io.ReadAll(io.LimitReader(obj, a.Stored+1))
	if err != nil {
		return nil, err
	}
	if err := checkArchive(a, posts, data); err != nil {
		return nil, err
	}
	return posts, nil
}

func (w *writer) compareIndex(ctx context.Context, rows []storedPost) error {
	ids := make([]string, len(rows))
	for i, p := range rows {
		ids[i] = p.ID.String()
	}
	data, err := json.Marshal(map[string][]string{"ids": ids})
	if err != nil {
		return err
	}
	res, err := w.request(ctx, "POST", "/"+index+"/_mget?_source_includes=title,body,author_id,revision,visible", data)
	if err != nil {
		return err
	}
	var answer struct {
		Docs []struct {
			ID     string `json:"_id"`
			Found  bool
			Source struct {
				Title, Body string
				Visible     bool
				Revision    uint64
				Author      uint64 `json:"author_id"`
			} `json:"_source"`
		}
	}
	if err := json.NewDecoder(bytes.NewReader(res)).Decode(&answer); err != nil {
		return err
	}
	if len(answer.Docs) != len(rows) {
		return fmt.Errorf("索引回读数量不符")
	}
	for i, d := range answer.Docs {
		p, s := rows[i], d.Source
		if !d.Found || !s.Visible || d.ID != ids[i] || s.Revision != p.Revision || s.Author != p.Author || s.Title != p.Title || s.Body != p.Body {
			return fmt.Errorf("索引与业务数据不符 %s", p.ID)
		}
	}
	return nil
}

// 独立于输入文件全量回读。按包校验，不把几 GB 的数据载入内存。
func (w *writer) audit(ctx context.Context, t totals) (map[string]any, error) {
	start := time.Now()
	var packs []archiveInfo
	if err := w.deps.MySQL.SelectContext(ctx, &packs, `SELECT seq,posts,object_key AS object,stored_bytes AS stored_size
        FROM scale_batches WHERE indexed=1 ORDER BY seq`); err != nil {
		return nil, err
	}
	var textBytes, stored int64
	var answers, count int
	if err := w.deps.MySQL.QueryRowContext(ctx, "SELECT SUM(text_bytes),SUM(answers) FROM scale_origins").Scan(&textBytes, &answers); err != nil {
		return nil, err
	}
	if textBytes != t.TextBytes || answers != t.Answers {
		return nil, fmt.Errorf("来源统计与批次不符")
	}
	for i, p := range packs {
		if p.Seq != i+1 {
			return nil, fmt.Errorf("缺少批次 %d", i+1)
		}
		posts, err := w.readPack(ctx, p)
		if err != nil {
			return nil, fmt.Errorf("核对归档 %d: %w", p.Seq, err)
		}
		if err := w.compareIndex(ctx, posts); err != nil {
			return nil, fmt.Errorf("核对索引 %d: %w", p.Seq, err)
		}
		stored += p.Stored
		count += len(posts)
		if p.Seq%250 == 0 {
			log.Printf("全量回读 %d/%d 帖，耗时 %.1f 秒", count, t.Posts, time.Since(start).Seconds())
		}
	}
	if count != t.Posts || stored != t.StoredBytes || len(packs) != t.Batches {
		return nil, fmt.Errorf("全量统计不一致")
	}
	return map[string]any{"verified": t, "pack_sha256_checked": len(packs), "compared_bodies": count, "compared_bytes": stored, "seconds": time.Since(start).Seconds()}, nil
}
