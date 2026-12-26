// Package post 管理笔记的创建、预签名直传、草稿保存、发布、删除与详情（design/03-post.md）。
package post

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/minio/minio-go/v7"

	"folio/internal/idgen"
	"folio/internal/messaging"
	"folio/internal/postpack"
)

// Service 是笔记模块的业务逻辑。
type Service struct {
	db      *sqlx.DB
	storage *storage
}

// NewService 创建笔记服务。存储桶由部署初始化。
func NewService(db *sqlx.DB, mc, upload *minio.Client, bucket, publicBaseURL string) *Service {
	return &Service{
		db:      db,
		storage: &storage{mc: mc, upload: upload, bucket: bucket, publicBaseURL: publicBaseURL},
	}
}

// CreateDraft 创建一篇空草稿，返回笔记 ID。后续的上传、编辑都以这个 ID 为上下文。
func (s *Service) CreateDraft(ctx context.Context, authorID uint64) (idgen.ID, error) {
	id, err := idgen.New()
	if err != nil {
		return idgen.ID{}, err
	}
	if err := insertDraft(ctx, s.db, id, authorID); err != nil {
		return idgen.ID{}, err
	}
	return id, nil
}

// Upload 是一次预签名上传的信息。
type Upload struct {
	ObjectKey string    // 保存正文或确认图片时回传
	UploadURL string    // 客户端用 HTTP PUT 上传到这个地址
	ImageURL  string    // 图片确认后可用的稳定引用，读图时再校验权限
	ExpiresAt time.Time // UploadURL 的过期时间
}

// PresignUpload 为直传临时对象签名，保存正文或确认图片时由服务端写入正式路径。
func (s *Service) PresignUpload(ctx context.Context, authorID uint64, postID idgen.ID, kind uploadKind, contentType string) (Upload, error) {
	if _, err := s.editablePost(ctx, authorID, postID); err != nil {
		return Upload{}, err
	}
	ext, ok := allowedTypes[kind][contentType]
	if !ok {
		return Upload{}, ErrUnsupportedUpload
	}

	key := newObjectKey(postID, ext)
	temporary := "uploads/" + key
	uploadURL, err := s.storage.presignPut(ctx, temporary)
	if err != nil {
		return Upload{}, err
	}
	var imageURL string
	if kind == kindImage {
		imageURL = s.storage.imageURL(postID, path.Base(key))
	} else {
		key = temporary
	}
	return Upload{
		ObjectKey: key,
		UploadURL: uploadURL,
		ImageURL:  imageURL,
		ExpiresAt: time.Now().Add(presignTTL),
	}, nil
}

// DraftUpdate 表示一次保存的内容，未提交的字段保留原值。
type DraftUpdate struct {
	Title       *string
	Description *string
	Tags        *[]string
	CoverURL    *string
	ObjectKey   *string
	EditVersion uint64
}

func (u DraftUpdate) hasMetadata() bool {
	return u.Title != nil || u.Description != nil || u.Tags != nil || u.CoverURL != nil
}

// preparedContent 写入正式文件前先登记清理消息。只有保存事务能撤销这次清理。
type preparedContent struct {
	key       string
	size      int64
	cleanupID idgen.ID
}

func (s *Service) prepareContent(ctx context.Context, author uint64, id idgen.ID, upload string, version uint64) (preparedContent, error) {
	before, err := s.Edit(ctx, author, id)
	if err != nil {
		return preparedContent{}, err
	}
	name, ok := strings.CutPrefix(upload, "uploads/")
	if !ok || !validKey(name, id, kindContent) {
		return preparedContent{}, ErrObjectKeyMismatch
	}
	if version != before.EditVersion {
		return preparedContent{}, ErrEditConflict
	}
	data, err := s.storage.readBounded(ctx, upload, maxContentSize)
	if err != nil {
		return preparedContent{}, err
	}
	if len(data) > maxContentSize {
		return preparedContent{}, ErrContentTooLarge
	}
	// 每次尝试都用独立的正式对象。临时文件复用或覆盖都不能让已废弃的正式对象重新生效。
	key := newObjectKey(id, ".md")
	cleanupID, err := scheduleContentCleanup(ctx, s.db, id, key)
	if err != nil {
		return preparedContent{}, err
	}
	if err := s.storage.putFile(ctx, key, data, "text/markdown"); err != nil {
		return preparedContent{}, fmt.Errorf("write post content %s: %w", key, err)
	}
	return preparedContent{key: key, size: int64(len(data)), cleanupID: cleanupID}, nil
}

// SaveDraft 在一次事务中合并所有改动，标题和正文一起保存时只递增一次编辑版本。
func (s *Service) SaveDraft(ctx context.Context, authorID uint64, postID idgen.ID, upd DraftUpdate) (*Post, error) {
	if upd.ObjectKey == nil && !upd.hasMetadata() {
		return nil, ErrEmptyDraftUpdate
	}
	if upd.CoverURL != nil && *upd.CoverURL != "" && !s.storage.validImageURL(postID, *upd.CoverURL) {
		return nil, ErrInvalidImage
	}

	// 只有提交了正文才预读版本。MinIO 读写期间不占用稿件行锁。
	var content preparedContent
	if upd.ObjectKey != nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, confirmTimeout)
		defer cancel()
		var err error
		content, err = s.prepareContent(ctx, authorID, postID, *upd.ObjectKey, upd.EditVersion)
		if err != nil {
			return nil, err
		}
	}

	var p *Post
	err := s.writePost(ctx, func(tx *sqlx.Tx) error {
		var err error
		p, err = s.lockEditablePost(ctx, tx, authorID, postID)
		if err != nil {
			return err
		}
		if upd.EditVersion != p.EditVersion {
			return ErrEditConflict
		}
		publishedKey := ""
		if p.Published() {
			publishedKey = p.ContentKey
			if _, err := loadEdit(ctx, tx, p); err != nil {
				return err
			}
		}
		if upd.ObjectKey != nil {
			// 没有成功撤销就不能挂接文件，否则迟到的保存会引用已被清理的正文。
			if err := messaging.CancelUnclaimed(ctx, tx, content.cleanupID); err != nil {
				return err
			}
			if p.ContentKey != "" && p.ContentKey != publishedKey {
				if _, err := scheduleContentCleanup(ctx, tx, postID, p.ContentKey); err != nil {
					return err
				}
			}
			p.ContentKey, p.ContentSize = content.key, content.size
		}
		if upd.Title != nil {
			p.Title = *upd.Title
		}
		if upd.Description != nil {
			p.Description = *upd.Description
		}
		if upd.Tags != nil {
			p.Tags = *upd.Tags
		}
		if upd.CoverURL != nil {
			p.CoverURL = *upd.CoverURL
		}
		return saveDraft(ctx, tx, p)
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// SetVisibility 单独修改发布版的可见性，不改变编辑版本。
func (s *Service) SetVisibility(ctx context.Context, authorID uint64, postID idgen.ID, visibility string) (*Post, error) {
	var p *Post
	err := s.writePost(ctx, func(tx *sqlx.Tx) error {
		var err error
		p, err = s.lockEditablePost(ctx, tx, authorID, postID)
		if err != nil {
			return err
		}
		if !p.Published() || !validVisibility(visibility) {
			return ErrInvalidVisibility
		}
		if p.Visibility == visibility {
			return nil
		}
		p.Visibility = visibility
		p.Revision++
		if _, err := tx.ExecContext(ctx, "UPDATE posts SET visibility=?, revision=revision+1 WHERE id=?", visibility, postID); err != nil {
			return fmt.Errorf("update post %s visibility: %w", p.ID, err)
		}
		return s.appendPostMessage(ctx, tx, p, messaging.PostUpdated)
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

func validVisibility(value string) bool {
	return value == visibilityPublic || value == "private"
}

// Publish 首次发布时写入可见性。重试只返回当前发布版，避免覆盖后来修改的权限。
func (s *Service) Publish(ctx context.Context, authorID uint64, postID idgen.ID, visibility string, version uint64) (*Post, error) {
	if !validVisibility(visibility) {
		return nil, ErrInvalidVisibility
	}
	var p *Post
	err := s.writePost(ctx, func(tx *sqlx.Tx) error {
		var err error
		p, err = s.lockEditablePost(ctx, tx, authorID, postID)
		if err != nil {
			return err
		}
		if p.Published() {
			return nil
		}
		if version != p.EditVersion {
			return ErrEditConflict
		}
		if p.Title == "" || p.ContentKey == "" {
			return ErrNotReadyToPublish
		}
		p.Visibility = visibility
		if err := markPublished(ctx, tx, p); err != nil {
			return err
		}
		return s.appendPostMessage(ctx, tx, p, messaging.PostPublished)
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// Delete 直接删除未发布的新稿，已发布的笔记移入回收站。
//
// 在锁住这一行的事务里读状态：否则读到「草稿」之后、删除之前，并发的发布写了「已发布」消息，
// 这次删除又按草稿处理、不写「已删除」消息，下游就会一直保留这篇已删除的笔记。
func (s *Service) Delete(ctx context.Context, authorID uint64, postID idgen.ID) error {
	return s.writePost(ctx, func(tx *sqlx.Tx) error {
		p, err := lockPost(ctx, tx, postID)
		if errors.Is(err, ErrPostNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		switch {
		case p.AuthorID != authorID:
			// 不是作者
			return ErrNotAuthor
		case p.Status == statusDeleted:
			// 已删除：重复请求
			return nil
		case p.Status == statusDraft:
			if err := removeDraft(ctx, tx, postID); err != nil {
				return err
			}
			return enqueuePurge(ctx, tx, postID)
		default:
			if err := discardEdit(ctx, tx, p); err != nil {
				return err
			}
			if err := markDeleted(ctx, tx, postID); err != nil {
				return err
			}
			return s.appendPostMessage(ctx, tx, p, messaging.PostDeleted)
		}
	})
}

func (p *Post) public() bool {
	return p.Published() && !p.Hidden && p.Visibility == visibilityPublic
}

func (p *Post) isAuthor(viewerID uint64) bool {
	return viewerID != 0 && p.AuthorID == viewerID
}

func (p *Post) visibleTo(viewerID uint64) bool {
	return p.public() || (p.Status != statusDeleted && p.isAuthor(viewerID))
}

// Get 从 MySQL 读取笔记并按可见性规则判断。viewerID 为 0 表示未登录。
func (s *Service) Get(ctx context.Context, viewerID uint64, postID idgen.ID) (*Post, error) {
	p, err := findPost(ctx, s.db, postID)
	if err != nil {
		return nil, err
	}
	if !p.visibleTo(viewerID) {
		return nil, ErrPostNotFound
	}
	return p, nil
}

// Content 读取笔记的 Markdown 正文，还没上传正文时返回空字符串。
func (s *Service) Content(ctx context.Context, p *Post) (string, error) {
	if p.ContentKey == "" {
		return "", nil
	}
	if strings.HasPrefix(p.ContentKey, postpack.Prefix) {
		return postpack.Read(ctx, s.storage.mc, s.storage.bucket, p.ID, p.ContentKey, p.ContentSize)
	}
	return s.storage.readContent(ctx, p.ContentKey)
}

func (s *Service) appendPostMessage(ctx context.Context, tx *sqlx.Tx, p *Post, typ string) error {
	return messaging.Append(ctx, tx, "post", p.ID, typ, messaging.PostPayload{AuthorID: p.AuthorID})
}

// editablePost 读出作者可以修改的笔记（修改前的检查，design/03-post.md）：
// 已删除的视为不存在，不是作者返回 ErrNotAuthor。不加锁，读到的状态在写入前可能已经变了，
// 要按状态决定写不写消息时用 lockEditablePost。
func (s *Service) editablePost(ctx context.Context, authorID uint64, postID idgen.ID) (*Post, error) {
	p, err := findPost(ctx, s.db, postID)
	if err != nil {
		return nil, err
	}
	if err := checkEditable(p, authorID); err != nil {
		return nil, err
	}
	return p, nil
}

// lockEditablePost 在事务中锁住笔记这一行，再做修改前的检查。
func (s *Service) lockEditablePost(ctx context.Context, tx *sqlx.Tx, authorID uint64, postID idgen.ID) (*Post, error) {
	p, err := lockPost(ctx, tx, postID)
	if err != nil {
		return nil, err
	}
	if err := checkEditable(p, authorID); err != nil {
		return nil, err
	}
	return p, nil
}

// checkEditable 是修改前的检查：已删除的视为不存在，不是作者返回 ErrNotAuthor。
func checkEditable(p *Post, authorID uint64) error {
	switch {
	case p.Status == statusDeleted:
		// 已删除：不能再修改
		return ErrPostNotFound
	case p.AuthorID != authorID:
		// 不是作者
		return ErrNotAuthor
	default:
		return nil
	}
}
