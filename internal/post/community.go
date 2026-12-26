package post

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jmoiron/sqlx"

	"folio/internal/httpx"
	"folio/internal/idgen"
	"folio/internal/messaging"
)

// Comment 只展示公开昵称，不返回邮箱或举报者信息。
type Comment struct {
	ID        uint64    `db:"id" json:"id"`
	ParentID  uint64    `db:"parent_id" json:"parent_id"`
	AuthorID  uint64    `db:"author_id" json:"author_id"`
	Nickname  string    `db:"nickname" json:"nickname"`
	Body      string    `db:"body" json:"body"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

type Report struct {
	ID        uint64    `db:"id" json:"id"`
	PostID    idgen.ID  `db:"post_id" json:"post_id"`
	CommentID uint64    `db:"comment_id" json:"comment_id"`
	Title     string    `db:"title" json:"title"`
	Reason    string    `db:"reason" json:"reason"`
	Hidden    bool      `db:"hidden" json:"hidden"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

const discussionSize = 50

func (s *Service) listComments(ctx context.Context, id idgen.ID, after uint64) ([]Comment, error) {
	posts, err := s.PublicPosts(ctx, []idgen.ID{id})
	if err != nil {
		return nil, err
	}
	if posts[id] == nil {
		return nil, ErrPostNotFound
	}
	rows := make([]Comment, 0)
	// 父评论被下架时，其回复也不展示。发布状态和评论在同一次查询中再次检查。
	err = s.db.SelectContext(ctx, &rows, `SELECT c.id,c.parent_id,c.author_id,u.nickname,c.body,c.created_at
 FROM post_comments c JOIN users u ON u.id=c.author_id JOIN posts p ON p.id=c.post_id
 LEFT JOIN post_comments parent ON parent.id=c.parent_id AND parent.post_id=c.post_id
 WHERE p.id=? AND p.deleted_at IS NULL AND p.hidden_at IS NULL AND p.visibility='public'
 AND c.id>? AND c.hidden_at IS NULL AND (c.parent_id=0 OR (parent.id IS NOT NULL AND parent.hidden_at IS NULL))
 ORDER BY c.id LIMIT ?`, id, after, discussionSize+1)
	return rows, err
}

func (s *Service) withPublicPost(ctx context.Context, id idgen.ID, fn func(*sqlx.Tx) error) error {
	return s.writePost(ctx, func(tx *sqlx.Tx) error {
		p, err := lockPost(ctx, tx, id)
		if err != nil {
			return err
		}
		if !p.public() {
			return ErrPostNotFound
		}
		return fn(tx)
	})
}

func validCommunityText(value string, limit int) bool {
	return strings.TrimSpace(value) != "" && utf8.RuneCountInString(value) <= limit
}

func (s *Service) addComment(ctx context.Context, id idgen.ID, uid, parent uint64, body string) (int64, error) {
	if !validCommunityText(body, 1200) {
		return 0, invalidArgument(errors.New("评论需为 1 至 1200 字"))
	}
	var result int64
	err := s.withPublicPost(ctx, id, func(tx *sqlx.Tx) error {
		if parent != 0 {
			var root uint64
			err := tx.GetContext(ctx, &root, "SELECT id FROM post_comments WHERE post_id=? AND id=? AND parent_id=0 AND hidden_at IS NULL", id, parent)
			if errors.Is(err, sql.ErrNoRows) {
				return invalidArgument(errors.New("只能回复本帖可见的一级评论"))
			}
			if err != nil {
				return err
			}
		}
		res, err := tx.ExecContext(ctx, "INSERT INTO post_comments(post_id,author_id,parent_id,body) VALUES(?,?,?,?)", id, uid, parent, strings.TrimSpace(body))
		if err != nil {
			return err
		}
		result, err = res.LastInsertId()
		return err
	})
	return result, err
}

func (s *Service) addReport(ctx context.Context, id idgen.ID, uid, comment uint64, reason string) error {
	if !validCommunityText(reason, 300) {
		return invalidArgument(errors.New("请提供 1 至 300 字的举报理由"))
	}
	return s.withPublicPost(ctx, id, func(tx *sqlx.Tx) error {
		if comment != 0 {
			var target uint64
			err := tx.GetContext(ctx, &target, `SELECT c.id FROM post_comments c
    LEFT JOIN post_comments parent ON parent.id=c.parent_id AND parent.post_id=c.post_id
    WHERE c.post_id=? AND c.id=? AND c.hidden_at IS NULL
    AND (c.parent_id=0 OR (parent.id IS NOT NULL AND parent.hidden_at IS NULL))`, id, comment)
			if errors.Is(err, sql.ErrNoRows) {
				return ErrPostNotFound
			}
			if err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO post_reports(post_id,comment_id,reporter_id,reason)
    VALUES(?,?,?,?) ON DUPLICATE KEY UPDATE reason=?`, id, comment, uid, strings.TrimSpace(reason), strings.TrimSpace(reason))
		return err
	})
}

func (s *Service) isModerator(ctx context.Context, uid uint64) (bool, error) {
	var ok bool
	err := s.db.GetContext(ctx, &ok, "SELECT EXISTS(SELECT 1 FROM community_moderators WHERE user_id=?)", uid)
	return ok, err
}

func forbidden() error {
	return httpx.NewError(http.StatusForbidden, httpx.CodePermissionDenied, "需要社区管理员权限")
}

func (s *Service) listReports(ctx context.Context, uid, before uint64, hidden bool) ([]Report, error) {
	ok, err := s.isModerator(ctx, uid)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, forbidden()
	}
	rows := make([]Report, 0)
	if hidden {
		// 从治理审计选每个目标的最后一次操作。未收到举报而直接下架的内容也必须可以恢复。
		err = s.db.SelectContext(ctx, &rows, `SELECT a.id,a.post_id,a.comment_id,p.title,a.reason,a.created_at,1 AS hidden
 FROM moderation_actions a JOIN posts p ON a.post_id=p.id
 LEFT JOIN post_comments c ON a.comment_id=c.id AND c.post_id=p.id
 WHERE p.visibility='public' AND p.deleted_at IS NULL AND (?=0 OR a.id<?)
 AND a.action='hide' AND IF(a.comment_id=0,p.hidden_at IS NOT NULL,c.hidden_at IS NOT NULL)
 AND NOT EXISTS (SELECT 1 FROM moderation_actions n WHERE n.post_id=a.post_id AND n.comment_id=a.comment_id AND n.id>a.id)
 ORDER BY a.id DESC LIMIT ?`, before, before, discussionSize+1)
		return rows, err
	}
	// 只有管理员能看到下架目标的标题。转私密和已删除的文章不向队列暴露。
	err = s.db.SelectContext(ctx, &rows, `SELECT r.id,r.post_id,r.comment_id,p.title,r.reason,r.created_at,
 IF(r.comment_id=0,p.hidden_at IS NOT NULL,c.hidden_at IS NOT NULL) AS hidden
 FROM post_reports r JOIN posts p ON r.post_id=p.id
 LEFT JOIN post_comments c ON c.id=r.comment_id AND c.post_id=p.id
 WHERE p.visibility='public' AND p.deleted_at IS NULL AND (?=0 OR r.id<?)
 ORDER BY r.id DESC LIMIT ?`, before, before, discussionSize+1)
	return rows, err
}

// moderate 锁定管理员资格和目标发布行。状态、审计和变更事件同一事务提交。
// 下架标志和作者可见性相互独立，恢复操作不能把私密文章转成公开。
func (s *Service) moderate(ctx context.Context, id idgen.ID, uid, comment uint64, action, reason string) error {
	return s.writePost(ctx, func(tx *sqlx.Tx) error {
		var moderator uint64
		err := tx.GetContext(ctx, &moderator, "SELECT user_id FROM community_moderators WHERE user_id=? FOR SHARE", uid)
		if errors.Is(err, sql.ErrNoRows) {
			return forbidden()
		}
		if err != nil {
			return err
		}
		if (action != "hide" && action != "restore") || !validCommunityText(reason, 300) {
			return invalidArgument(errors.New("请选择下架或恢复，并填写 1 至 300 字的原因"))
		}
		p, err := lockPost(ctx, tx, id)
		if err != nil {
			return err
		}
		if !p.Published() {
			return ErrPostNotFound
		}
		hide := action == "hide"
		var stamp *time.Time
		if hide {
			now := time.Now().UTC()
			stamp = &now
		}
		if comment == 0 {
			if p.Hidden != hide {
				if _, err := tx.ExecContext(ctx, "UPDATE posts SET hidden_at=?,revision=revision+1 WHERE id=?", stamp, id); err != nil {
					return err
				}
				if err := s.appendPostMessage(ctx, tx, p, messaging.PostUpdated); err != nil {
					return err
				}
			}
		} else {
			var target uint64
			err = tx.GetContext(ctx, &target, "SELECT id FROM post_comments WHERE id=? AND post_id=? FOR UPDATE", comment, id)
			if errors.Is(err, sql.ErrNoRows) {
				return ErrPostNotFound
			}
			if err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, "UPDATE post_comments SET hidden_at=? WHERE id=? AND post_id=?", stamp, comment, id); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO moderation_actions(post_id,comment_id,moderator_id,action,reason) VALUES(?,?,?,?,?)`, id, comment, uid, action, strings.TrimSpace(reason))
		return err
	})
}
