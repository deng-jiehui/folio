package post

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/redis/go-redis/v9"

	"folio/internal/idgen"
	"folio/internal/user"
)

const (
	detailTTL        = 30 * time.Second
	missingDetailTTL = 3 * time.Second
	missingDetail    = "__folio_post_missing__"
)

// DetailSnapshot 只保存正文文件名。读取版本和权限由站内接口实时检查。
type DetailSnapshot struct {
	postFields
	Counts
	Revision     uint64 `json:"revision"`
	Hidden       bool   `json:"-"`
	ContentKey   string `json:"content_key"`
	DraftVersion uint64 `json:"-"`
}

// NewDetailSnapshot 从同一条发布记录提取展示字段、发布版本和正文文件名。
func NewDetailSnapshot(p *Post, author user.Profile, counts Counts) *DetailSnapshot {
	var draftVersion uint64
	if p.Status == statusDraft {
		draftVersion = p.EditVersion
	}
	return &DetailSnapshot{
		postFields: fieldsFromPost(p, author), Counts: counts, DraftVersion: draftVersion,
		Revision: p.Revision, ContentKey: p.ContentKey, Hidden: p.Hidden,
	}
}

func snapshotTTL() time.Duration {
	return detailTTL + rand.N(detailTTL/10)
}

// DetailCacheKey 由笔记变更消息触发失效。
func DetailCacheKey(id idgen.ID) string { return "post:detail:v4:" + id.String() }

// cachedPublic 只向其他读者返回公开快照，作者始终读取自己的当前稿件。
func (h *Handler) cachedPublic(ctx context.Context, viewer uint64, id idgen.ID) (*DetailSnapshot, error) {
	raw, err := h.rdb.Get(ctx, DetailCacheKey(id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get cached post %s: %w", id, err)
	}
	if string(raw) == missingDetail {
		// 负缓存只服务未登录请求。已登录请求仍需回源，以免作者刚创建的草稿
		// 因为其他请求留下的空值而无法预览。
		if viewer == 0 {
			return nil, ErrPostNotFound
		}
		return nil, nil
	}
	d, err := decodePublic(raw, viewer, id)
	if err != nil || d == nil {
		return d, err
	}
	// Redis 只缓存展示数据。读权限与正文对象必须仍属于当前发布版。
	current, err := h.verifyPublic(ctx, d)
	if err != nil || !current {
		return nil, err
	}
	return d, nil
}

// Redis 与 singleflight 的读取者都要核验当前发布版。只有缓存版本不符时才允许重新回源。
func (s *Service) matchesPublicSnapshot(ctx context.Context, d *DetailSnapshot) (bool, error) {
	rows, err := s.PublicPosts(ctx, []idgen.ID{d.ID})
	if err != nil {
		return false, err
	}
	p := rows[d.ID]
	if p == nil {
		return false, ErrPostNotFound
	}
	return p.Revision == d.Revision && p.ContentKey == d.ContentKey, nil
}

func decodePublic(raw []byte, viewer uint64, id idgen.ID) (*DetailSnapshot, error) {
	var d DetailSnapshot
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, fmt.Errorf("decode cached post %s: %w", id, err)
	}
	if d.ID != id || d.Author.ID == 0 || d.Status != statusPublished || d.Visibility != visibilityPublic {
		return nil, fmt.Errorf("invalid public post snapshot %s", id)
	}
	if d.Author.ID == viewer {
		return nil, nil
	}
	return &d, nil
}

func (h *Handler) detail(ctx context.Context, viewer uint64, id idgen.ID) (*PostResponse, error) {
	d, err := h.cachedPublic(ctx, viewer, id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		d, err = h.readDetail(ctx, viewer, id)
		if err != nil {
			return nil, err
		}
	}
	url := h.svc.storage.contentURL(d.ID, d.ContentKey, d.Revision, d.DraftVersion)
	return &PostResponse{postFields: d.postFields, Counts: &d.Counts, ContentURL: url, Revision: d.Revision, Hidden: d.Hidden}, nil
}

func (h *Handler) loadDetail(ctx context.Context, p *Post) (*DetailSnapshot, error) {
	author, err := h.users.Get(ctx, p.AuthorID)
	if err != nil {
		return nil, err
	}
	counts, err := ReadCounts(ctx, h.svc.db, []idgen.ID{p.ID})
	if err != nil {
		return nil, err
	}
	return NewDetailSnapshot(p, user.ToProfile(author), counts[p.ID]), nil
}

// 一次回源只共享查库结果，不共享发起者的阅读权限。只有公开发布版才组装共享详情。
type detailRead struct {
	post   *Post
	public *DetailSnapshot
}

func (h *Handler) readDetail(ctx context.Context, viewer uint64, id idgen.ID) (*DetailSnapshot, error) {
	key := DetailCacheKey(id)
	leader := false
	value, err, _ := h.flight.Do(key, func() (any, error) {
		leader = true
		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		return h.fetchDetail(loadCtx, id)
	})
	if err != nil {
		return nil, err
	}
	return h.detailForViewer(ctx, value.(detailRead), viewer, !leader)
}

func (h *Handler) detailForViewer(ctx context.Context, read detailRead, viewer uint64, waited bool) (*DetailSnapshot, error) {
	// 作者可能在这次查询开始后才发布新版，不能沿用其他请求先前读到的版本。
	if waited && read.post.isAuthor(viewer) {
		var err error
		read, err = h.fetchDetail(ctx, read.post.ID)
		if err != nil {
			return nil, err
		}
	}
	if !read.post.visibleTo(viewer) {
		return nil, ErrPostNotFound
	}
	if read.public != nil {
		// 单次回源可能跨越可见性变更。所有参与者在复用结果和组装读取地址前均按发布版复查。
		current, err := h.verifyPublic(ctx, read.public)
		if err != nil {
			return nil, err
		}
		if !current {
			return nil, ErrPostNotFound
		}
		return read.public, nil
	}
	return h.loadDetail(ctx, read.post)
}

func (h *Handler) fetchDetail(ctx context.Context, id idgen.ID) (detailRead, error) {
	p, err := findPost(ctx, h.svc.db, id)
	if errors.Is(err, ErrPostNotFound) {
		// 空值写入失败只影响后续命中率，不改变本次查无记录的结果。
		_ = h.rdb.SetNX(ctx, DetailCacheKey(id), missingDetail, missingDetailTTL).Err()
		return detailRead{}, ErrPostNotFound
	}
	if err != nil {
		return detailRead{}, err
	}
	read := detailRead{post: p}
	if !p.public() {
		return read, nil
	}
	read.public, err = h.loadDetail(ctx, p)
	if err != nil {
		return detailRead{}, err
	}
	raw, err := json.Marshal(read.public)
	if err != nil {
		return detailRead{}, err
	}
	// 与列表共用同一个键。回源期间其他请求可能已经写入新版。
	if err := h.rdb.SetNX(ctx, DetailCacheKey(id), raw, snapshotTTL()).Err(); err != nil {
		return detailRead{}, fmt.Errorf("cache public post %s: %w", id, err)
	}
	return read, nil
}

// CachedDetails 批量读取公开详情，作者自己的笔记和空值交给列表查询主库。
func CachedDetails(ctx context.Context, rdb *redis.Client, viewer uint64, ids []idgen.ID) (map[idgen.ID]*DetailSnapshot, error) {
	details := make(map[idgen.ID]*DetailSnapshot, len(ids))
	if len(ids) == 0 {
		return details, nil
	}
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = DetailCacheKey(id)
	}
	values, err := rdb.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, fmt.Errorf("get cached post details: %w", err)
	}
	for i, value := range values {
		if value == nil || value == missingDetail {
			continue
		}
		d, err := decodePublic([]byte(value.(string)), viewer, ids[i])
		if err != nil {
			return nil, err
		}
		if d != nil {
			details[ids[i]] = d
		}
	}
	return details, nil
}

// FillPublicDetails 仅填充缺失的公开详情，避免较慢的列表请求覆盖并发回填的新版。
func FillPublicDetails(ctx context.Context, rdb *redis.Client, details []*DetailSnapshot) error {
	if len(details) == 0 {
		return nil
	}
	_, err := rdb.Pipelined(ctx, func(pipe redis.Pipeliner) error {
		for _, d := range details {
			if d.Hidden || d.Status != statusPublished || d.Visibility != visibilityPublic || d.Author.ID == 0 {
				return fmt.Errorf("invalid public post snapshot %s", d.ID)
			}
			raw, err := json.Marshal(d)
			if err != nil {
				return err
			}
			pipe.SetNX(ctx, DetailCacheKey(d.ID), raw, snapshotTTL())
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("fill public post details: %w", err)
	}
	return nil
}
