// Package feed 提供笔记列表并复用展示数据的组装（design/06-feed.md）。
package feed

import (
	"context"
	"slices"
	"time"

	"github.com/redis/go-redis/v9"

	"folio/internal/counter"
	"folio/internal/idgen"
	"folio/internal/interaction"
	"folio/internal/post"
	"folio/internal/user"
)

// PageSize 是每页的笔记数。
const PageSize = 20

// Item 是 Feed 中的一篇笔记。
type Item struct {
	ID          idgen.ID     `json:"id"`
	Author      user.Profile `json:"author"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
	Tags        []string     `json:"tags"`
	CoverURL    string       `json:"cover_url"`
	PublishedAt *time.Time   `json:"published_at"`
	Status      string       `json:"status,omitempty"`     // 只在「我的笔记」中出现
	Visibility  string       `json:"visibility,omitempty"` // 仅作者的已发布列表
	Likes       *uint32      `json:"likes"`
	Favs        *uint32      `json:"favs"`
	Liked       bool         `json:"liked"` // 当前用户是否点过赞，未登录时为 false
	Faved       bool         `json:"faved"`
}

// Page 是一页 Feed。
type Page struct {
	Items      []Item `json:"items"`
	NextCursor string `json:"next_cursor"` // 为空表示没有下一页
}

// Service 组装 Feed 和笔记卡片，按入口选择查询方式。
type Service struct {
	rdb          *redis.Client
	posts        *post.Service
	users        *user.Service
	counters     *counter.Service
	interactions *interaction.Service
}

// NewService 创建 Feed 服务。
func NewService(rdb *redis.Client, posts *post.Service, users *user.Service,
	counters *counter.Service, interactions *interaction.Service) *Service {
	return &Service{rdb: rdb, posts: posts, users: users, counters: counters, interactions: interactions}
}

// PublicCatalog 从 MySQL 分页枚举公开笔记，供内部服务回灌。
func (s *Service) PublicCatalog(ctx context.Context, cursor string) (Page, error) {
	at, id, err := decodeCursor(cursor)
	if err != nil {
		return Page{}, err
	}
	positions, more, err := s.posts.ListPublicPositions(ctx, post.FeedPosition{PublishedAt: at, ID: id}, PageSize)
	if err != nil {
		return Page{}, err
	}
	return s.pageFromPositions(ctx, positions, more)
}

// AuthorPublicPosts 供作者主页和「我的关注」共用。读者身份只影响本人的互动状态。
func (s *Service) AuthorPublicPosts(ctx context.Context, authorID, viewerID uint64, cursor string) (Page, error) {
	at, id, err := decodeCursor(cursor)
	if err != nil {
		return Page{}, err
	}
	positions, hasMore, err := s.posts.ListAuthorPublicPositions(ctx, authorID, post.FeedPosition{PublishedAt: at, ID: id}, PageSize)
	if err != nil {
		return Page{}, err
	}
	page, err := s.pageFromPositions(ctx, positions, hasMore)
	if err != nil {
		return Page{}, err
	}
	return s.withViewerState(ctx, viewerID, page)
}

func (s *Service) pageFromPositions(ctx context.Context, positions []post.FeedPosition, hasMore bool) (Page, error) {
	ids := make([]idgen.ID, len(positions))
	for i, p := range positions {
		ids[i] = p.ID
	}
	items, err := s.publicItems(ctx, ids)
	if err != nil {
		return Page{}, err
	}
	page := Page{Items: items}
	if hasMore {
		last := positions[len(positions)-1]
		page.NextCursor = encodeCursor(last.PublishedAt, last.ID)
	}
	return page, nil
}

func (s *Service) publicItems(ctx context.Context, ids []idgen.ID) ([]Item, error) {
	posts, err := s.posts.PublicPosts(ctx, ids)
	if err != nil {
		return nil, err
	}
	ordered := make([]*post.Post, 0, len(posts))
	for _, id := range ids {
		if p, ok := posts[id]; ok {
			ordered = append(ordered, p)
		}
	}
	return s.itemsFromPosts(ctx, ordered)
}

func (s *Service) itemsFromPosts(ctx context.Context, posts []*post.Post) ([]Item, error) {
	authors, err := s.authorProfiles(ctx, posts)
	if err != nil {
		return nil, err
	}
	items := make([]Item, len(posts))
	for i, p := range posts {
		items[i] = toItem(p, authors[p.AuthorID])
	}
	if err := s.fillCounts(ctx, items); err != nil {
		return nil, err
	}
	return items, nil
}

// authorProfiles 批量读取笔记作者的公开资料。
func (s *Service) authorProfiles(ctx context.Context, posts []*post.Post) (map[uint64]user.Profile, error) {
	var authorIDs []uint64
	for _, p := range posts {
		authorIDs = append(authorIDs, p.AuthorID)
	}
	slices.Sort(authorIDs)
	authorIDs = slices.Compact(authorIDs)

	users, err := s.users.GetMany(ctx, authorIDs)
	if err != nil {
		return nil, err
	}
	profiles := make(map[uint64]user.Profile, len(users))
	for _, u := range users {
		profiles[u.ID] = user.ToProfile(u)
	}
	return profiles, nil
}

// fillCounts 批量读取计数并填入条目。
func (s *Service) fillCounts(ctx context.Context, items []Item) error {
	if len(items) == 0 {
		return nil
	}
	counts, err := s.counters.PostCounts(ctx, itemIDs(items))
	if err != nil {
		return err
	}
	for i := range items {
		c := counts[items[i].ID]
		items[i].Likes, items[i].Favs = &c.Likes, &c.Favs
	}
	return nil
}

func itemIDs(items []Item) []idgen.ID {
	ids := make([]idgen.ID, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}
	return ids
}

func (s *Service) withViewerState(ctx context.Context, viewerID uint64, page Page) (Page, error) {
	if viewerID == 0 || len(page.Items) == 0 {
		return page, nil
	}
	states, err := s.interactions.States(ctx, viewerID, itemIDs(page.Items))
	if err != nil {
		return Page{}, err
	}
	for i := range page.Items {
		state := states[page.Items[i].ID]
		page.Items[i].Liked, page.Items[i].Faved = state.Liked, state.Faved
	}
	return page, nil
}

// Items 为批量卡片接口直查主库，按 ids 的顺序返回公开笔记。
func (s *Service) Items(ctx context.Context, viewerID uint64, ids []idgen.ID) ([]Item, error) {
	items, err := s.publicItems(ctx, ids)
	if err != nil {
		return nil, err
	}
	page, err := s.withViewerState(ctx, viewerID, Page{Items: items})
	if err != nil {
		return nil, err
	}
	return page.Items, nil
}

// TrashPage 按删除时间展示可恢复的笔记。
type TrashPage struct {
	Items      []post.TrashItem `json:"items"`
	NextCursor string           `json:"next_cursor"`
}

// MyTrash 只读取请求者自己的回收站。
func (s *Service) MyTrash(ctx context.Context, author uint64, cursor string) (TrashPage, error) {
	at, id, err := decodeCursor(cursor)
	if err != nil {
		return TrashPage{}, err
	}
	rows, err := s.posts.Trash(ctx, author, at, id, PageSize+1)
	if err != nil {
		return TrashPage{}, err
	}
	page := TrashPage{Items: rows}
	if len(rows) > PageSize {
		last := rows[PageSize-1]
		page.Items = rows[:PageSize]
		page.NextCursor = encodeCursor(last.DeletedAt, last.ID)
	}
	return page, nil
}

// DraftPage 返回草稿箱摘要，草稿不组装互动数据。
type DraftPage struct {
	Items      []post.DraftSummary `json:"items"`
	NextCursor string              `json:"next_cursor"`
}

// MyDrafts 返回当前作者的新稿和修改稿。
func (s *Service) MyDrafts(ctx context.Context, authorID uint64, cursor string) (DraftPage, error) {
	at, id, err := decodeCursor(cursor)
	if err != nil {
		return DraftPage{}, err
	}
	rows, err := s.posts.AuthorDrafts(ctx, authorID, at, id, PageSize+1)
	if err != nil {
		return DraftPage{}, err
	}
	page := DraftPage{Items: rows}
	if len(rows) > PageSize {
		page.Items = rows[:PageSize]
		last := rows[PageSize-1]
		page.NextCursor = encodeCursor(last.UpdatedAt, last.ID)
	}
	return page, nil
}

// MyPosts 返回作者已发布的笔记，按创建时间倒序，不缓存。
// cursor 包含上一页最后一篇的创建时间和 ID。
func (s *Service) MyPosts(ctx context.Context, authorID uint64, cursor string) (Page, error) {
	at, id, err := decodeCursor(cursor)
	if err != nil {
		return Page{}, err
	}
	posts, err := s.posts.AuthorPosts(ctx, authorID, at, id, PageSize+1)
	if err != nil {
		return Page{}, err
	}
	hasMore := len(posts) > PageSize
	if hasMore {
		posts = posts[:PageSize]
	}
	author, err := s.users.Get(ctx, authorID)
	if err != nil {
		return Page{}, err
	}

	items := make([]Item, len(posts))
	for i, p := range posts {
		items[i] = toItem(p, user.ToProfile(author))
		items[i].Status = p.Status
		items[i].Visibility = p.Visibility
	}
	if err := s.fillCounts(ctx, items); err != nil {
		return Page{}, err
	}
	page := Page{Items: items}
	if hasMore {
		last := posts[len(posts)-1]
		page.NextCursor = encodeCursor(last.CreatedAt, last.ID)
	}
	return s.withViewerState(ctx, authorID, page)
}

// MyFavorites 返回当前用户按收藏时间倒序排列的一页笔记。
func (s *Service) MyFavorites(ctx context.Context, viewerID uint64, cursor string) (Page, error) {
	at, id, err := decodeCursor(cursor)
	if err != nil {
		return Page{}, err
	}
	favorites, err := s.posts.ListFavoritePosts(ctx, viewerID, at, id, PageSize+1)
	if err != nil {
		return Page{}, err
	}
	var page Page
	if len(favorites) > PageSize {
		favorites = favorites[:PageSize]
		last := favorites[PageSize-1]
		page.NextCursor = encodeCursor(last.FavoritedAt, last.ID)
	}
	posts := make([]*post.Post, len(favorites))
	for i := range favorites {
		posts[i] = &favorites[i].Post
	}
	page.Items, err = s.itemsFromPosts(ctx, posts)
	if err != nil {
		return Page{}, err
	}
	return s.withViewerState(ctx, viewerID, page)
}

func toItem(p *post.Post, author user.Profile) Item {
	return Item{
		ID:          p.ID,
		Author:      author,
		Title:       p.Title,
		Description: p.Description,
		Tags:        p.Tags,
		CoverURL:    p.CoverURL,
		PublishedAt: p.PublishedAt,
	}
}

// DiscoveryFilter 限定卡片的标签和发布版本。只有关键词搜索需要匹配索引中的版本。
type DiscoveryFilter struct {
	Tag       string
	Revisions map[idgen.ID]uint64
}

func (f DiscoveryFilter) matchesRevision(d *post.DetailSnapshot) bool {
	return f.Revisions == nil || (d.Revision != 0 && f.Revisions[d.ID] == d.Revision)
}

// DiscoveryItems 为首页、标签页和搜索结果组装卡片，个人状态只加入本次响应。
func (s *Service) DiscoveryItems(ctx context.Context, viewer uint64, ids []idgen.ID, filter DiscoveryFilter) ([]Item, error) {
	details, err := post.CachedDetails(ctx, s.rdb, viewer, ids)
	if err != nil {
		return nil, err
	}
	// ES 和 Redis 可以同时滞后，每页用一次主库查询确定资格，批量补齐展示信息。
	visible, err := s.posts.PublicPosts(ctx, ids)
	if err != nil {
		return nil, err
	}
	missing := make(map[idgen.ID]*post.Post)
	for _, id := range ids {
		p := visible[id]
		if p == nil {
			delete(details, id)
			continue
		}
		if d := details[id]; d == nil || d.Revision != p.Revision || d.ContentKey != p.ContentKey {
			delete(details, id)
			missing[id] = p
		}
	}
	if len(missing) != 0 {
		fresh, err := s.publicDetails(ctx, missing)
		if err != nil {
			return nil, err
		}
		if err := post.FillPublicDetails(ctx, s.rdb, fresh); err != nil {
			return nil, err
		}
		for _, d := range fresh {
			details[d.ID] = d
		}
	}

	items := make([]Item, 0, len(ids))
	for _, id := range ids {
		d := details[id]
		if d == nil || !filter.matchesRevision(d) || (filter.Tag != "" && !slices.Contains(d.Tags, filter.Tag)) {
			continue
		}
		items = append(items, Item{
			ID: d.ID, Author: d.Author, Title: d.Title, Description: d.Description,
			Tags: d.Tags, CoverURL: d.CoverURL, PublishedAt: d.PublishedAt,
			Likes: &d.Likes, Favs: &d.Favs,
		})
	}
	page, err := s.withViewerState(ctx, viewer, Page{Items: items})
	return page.Items, err
}

func (s *Service) loadPublicDetails(ctx context.Context, ids []idgen.ID) ([]*post.DetailSnapshot, error) {
	posts, err := s.posts.PublicPosts(ctx, ids)
	if err != nil || len(posts) == 0 {
		return nil, err
	}
	return s.publicDetails(ctx, posts)
}

func (s *Service) publicDetails(ctx context.Context, posts map[idgen.ID]*post.Post) ([]*post.DetailSnapshot, error) {
	visible := make([]*post.Post, 0, len(posts))
	publicIDs := make([]idgen.ID, 0, len(posts))
	for id, p := range posts {
		visible = append(visible, p)
		publicIDs = append(publicIDs, id)
	}
	authors, err := s.authorProfiles(ctx, visible)
	if err != nil {
		return nil, err
	}
	counts, err := s.counters.PostCounts(ctx, publicIDs)
	if err != nil {
		return nil, err
	}
	details := make([]*post.DetailSnapshot, 0, len(posts))
	for _, p := range posts {
		// 详情读取依赖作者 ID 判断是否绕过缓存，缺少作者资料的笔记不能共享。
		if author, ok := authors[p.AuthorID]; ok {
			details = append(details, post.NewDetailSnapshot(p, author, counts[p.ID]))
		}
	}
	return details, nil
}

// Recent 返回当前用户仍有权访问的最近浏览笔记。
func (s *Service) Recent(ctx context.Context, viewer uint64) (Page, error) {
	posts, err := s.posts.RecentPosts(ctx, s.rdb, viewer)
	if err != nil {
		return Page{}, err
	}
	items, err := s.itemsFromPosts(ctx, posts)
	if err != nil {
		return Page{}, err
	}
	return s.withViewerState(ctx, viewer, Page{Items: items})
}
