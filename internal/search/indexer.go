package search

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"time"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/elastic/go-elasticsearch/v8/esapi"
	"github.com/minio/minio-go/v7"

	"folio/internal/esutil"
	"folio/internal/idgen"
	"folio/internal/messaging"
	"folio/internal/passage"
	"folio/internal/post"
	"folio/internal/semantic"
)

// Indexer 把笔记写入、删除搜索索引。
type Indexer struct {
	es    *elasticsearch.Client
	posts *post.Service
}

// NewIndexer 创建索引器。
func NewIndexer(es *elasticsearch.Client, posts *post.Service) *Indexer {
	return &Indexer{es: es, posts: posts}
}

// IndexGroup 标识维护搜索索引的消费组。
const IndexGroup = "search-index"

// NewConsumer 创建搜索组的一个消费者，按笔记变更消息维护索引。
func (ix *Indexer) NewConsumer(kafka messaging.ConsumerConfig) (*messaging.Consumer, error) {
	return messaging.NewConsumer(kafka, IndexGroup, ix.Handle, 0)
}

// Handle 处理一条笔记变更消息。
//
// 按「当前状态」同步，而不是按消息类型：发布、修改和删除都回查笔记，可见（已发布且公开）就写入，
// 不可见就将原文替换为仅有版本号和 ID 的撤回标记。重复投递、乱序都得到与数据库一致的结果。
func (ix *Indexer) Handle(ctx context.Context, msg messaging.Message) error {
	switch msg.Type {
	case messaging.PostPublished, messaging.PostUpdated, messaging.PostDeleted:
		return ix.sync(ctx, msg.AggregateID)
	default:
		// 其他消息与搜索无关
		return nil
	}
}

// sync 回查当前状态。公开帖写入原文，其余只保留撤回标记。
func (ix *Indexer) sync(ctx context.Context, postID idgen.ID) error {
	p, version, err := ix.posts.IndexState(ctx, postID)
	if err != nil {
		return err
	}
	if p == nil {
		return ix.write(ctx, postID, version, map[string]any{"post_id": postID, "visible": false, "revision": version})
	}
	return ix.upsert(ctx, p)
}

// PublicDocument 统一构造公开帖的关键词文档，供在线同步和离线归档导入使用。
// 调用方负责确认发布状态和版本，向量由在线索引任务另行附加。
func PublicDocument(p *post.Post, body string) map[string]any {
	return map[string]any{
		"post_id":       p.ID,
		"revision":      p.Revision,
		"author_id":     p.AuthorID,
		"title":         p.Title,
		"description":   p.Description,
		"body":          body,
		"visible":       true,
		"blocks":        passage.Split(body),
		"tags":          []string(p.Tags),
		"published_at":  p.PublishedAt,
		"title_suggest": p.Title,
	}
}

// upsert 写入一篇笔记（文档 ID 为笔记 ID，已存在时整体覆盖）。正文从对象存储读取。
func (ix *Indexer) upsert(ctx context.Context, p *post.Post) error {
	body, err := ix.posts.Content(ctx, p)
	if err != nil {
		var response minio.ErrorResponse
		if errors.As(err, &response) && response.Code == minio.NoSuchKey {
			return fmt.Errorf("%w: missing body for post %s: %w", messaging.ErrInvalidData, p.ID, err)
		}
		return err
	}

	doc := PublicDocument(p, body)
	if semantic.Enabled() {
		// 读对象可能花费较长时间，交给本机模型前重新确认授权。
		current, err := ix.posts.PublicPosts(ctx, []idgen.ID{p.ID})
		if err != nil {
			return err
		}
		if !matches(current, p.ID, p.Revision, "") {
			return nil
		}
		vectorCtx, cancel := context.WithTimeout(ctx, 900*time.Millisecond)
		vector, err := semantic.Embed(vectorCtx, p.Title+" "+p.Description+" "+passage.Short(body, 1300), false)
		cancel()
		if err == nil {
			doc["embedding"] = vector
		}
	}
	return ix.write(ctx, p.ID, p.Revision, doc)
}

// 不使用 ES 物理删除的短期版本记录。无内容的撤回标记在长积压期间持续挡住旧写入。
func (ix *Indexer) write(ctx context.Context, id idgen.ID, version uint64, doc map[string]any) error {
	if version == 0 || version > math.MaxInt {
		return fmt.Errorf("%w: invalid revision", messaging.ErrInvalidData)
	}
	reader, err := esutil.JSONBody(doc)
	if err != nil {
		return err
	}
	req := esapi.IndexRequest{Index: indexName, DocumentID: id.String(), Body: reader, Version: new(int(version)), VersionType: "external_gte"}
	if err := esutil.Do(ctx, ix.es, req, nil); err != nil {
		var response *esutil.ResponseError
		if errors.As(err, &response) && response.Status == http.StatusConflict && response.Type == "version_conflict_engine_exception" {
			return nil
		}
		if errors.As(err, &response) && response.Status == http.StatusBadRequest &&
			(response.Type == "document_parsing_exception" || response.Type == "mapper_parsing_exception") {
			return fmt.Errorf("%w: post %s: %s", messaging.ErrInvalidData, id, response.Type)
		}
		return fmt.Errorf("index post %s: %w", id, err)
	}
	return nil
}

// Backfill 把全部已发布的公开笔记写入索引，在索引新建时调用一次。
// 按 MySQL 的公开笔记游标逐页读取，在索引消费组开始处理消息前完成。
func (ix *Indexer) Backfill(ctx context.Context) error {
	var after post.FeedPosition
	total := 0
	for {
		positions, hasMore, err := ix.posts.ListPublicPositions(ctx, after, 100)
		if err != nil {
			return err
		}
		ids := make([]idgen.ID, len(positions))
		for i, p := range positions {
			ids[i] = p.ID
		}
		posts, err := ix.posts.PublicPosts(ctx, ids)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if p, ok := posts[id]; ok {
				if err := ix.upsert(ctx, p); err != nil {
					return err
				}
				total++
			}
		}
		if !hasMore {
			break
		}
		after = positions[len(positions)-1]
	}
	slog.Info("search index backfilled", "posts", total)
	return nil
}
