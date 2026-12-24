package post

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"

	"folio/internal/idgen"
)

// 上传规则（design/03-post.md）。
const (
	presignTTL     = 10 * time.Minute // 预签名上传 URL 的有效期
	maxContentSize = 1 << 20          // 正文最大 1 MiB
	maxImageSize   = 8 << 20
	readTTL        = 2 * time.Minute
	confirmTimeout = time.Minute // 短于清理消息的十分钟延迟。
)

// uploadKind 是上传对象的用途，决定允许的类型与 key 的形式。
type uploadKind string

const (
	kindContent uploadKind = "content" // Markdown 正文
	kindImage   uploadKind = "image"   // 封面或正文中的图片
)

// allowedTypes 列出每种用途允许的 Content-Type 及对应的文件扩展名。
var allowedTypes = map[uploadKind]map[string]string{
	kindContent: {"text/markdown": ".md"},
	kindImage:   {"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"},
}

// storage 的两个客户端分别使用服务端地址和客户端可达的签名地址。
type storage struct {
	mc            *minio.Client
	upload        *minio.Client
	bucket        string
	publicBaseURL string
}

// EnsureBucket 为集成测试准备私有桶。
func EnsureBucket(ctx context.Context, mc *minio.Client, bucket string) error {
	exists, err := mc.BucketExists(ctx, bucket)
	if err != nil {
		return fmt.Errorf("check bucket %s: %w", bucket, err)
	}
	if !exists {
		if err := mc.MakeBucket(ctx, bucket, minio.MakeBucketOptions{}); err != nil {
			return fmt.Errorf("create bucket %s: %w", bucket, err)
		}
	}

	if err := mc.SetBucketPolicy(ctx, bucket, ""); err != nil {
		return fmt.Errorf("set bucket %s policy: %w", bucket, err)
	}
	return nil
}

// newObjectKey 为笔记生成一个新的对象 key：posts/{笔记 ID}/{随机串}{扩展名}。
// 前缀用于核对归属，随机串用于区分上传，读权限由服务端另外检查。
func newObjectKey(postID idgen.ID, ext string) string {
	return fmt.Sprintf("posts/%s/%s%s", postID, strings.ToLower(rand.Text()), ext)
}

var objectName = regexp.MustCompile(`^[a-z2-7]+\.[a-z]+$`)

func validKey(key string, postID idgen.ID, kind uploadKind) bool {
	name, ok := strings.CutPrefix(key, "posts/"+postID.String()+"/")
	if !ok || !objectName.MatchString(name) || len(name) > 64 {
		return false
	}
	for _, ext := range allowedTypes[kind] {
		if path.Ext(name) == ext {
			return true
		}
	}
	return false
}

// presignPut 返回一个限时的上传 URL，客户端用 HTTP PUT 直接把文件传到对象存储。
func (s *storage) presignPut(ctx context.Context, key string) (string, error) {
	u, err := s.upload.PresignedPutObject(ctx, s.bucket, key, presignTTL)
	if err != nil {
		return "", fmt.Errorf("presign put %s: %w", key, err)
	}
	return u.String(), nil
}

func (s *storage) imageURL(id idgen.ID, name string) string {
	return s.publicBaseURL + "/api/v1/posts/" + id.String() + "/images/" + name
}

func (s *storage) validImageURL(id idgen.ID, ref string) bool {
	name := path.Base(ref)
	return ref == s.imageURL(id, name) && validKey("posts/"+id.String()+"/"+name, id, kindImage)
}

func (s *storage) presignGet(ctx context.Context, key string) (string, error) {
	if key == "" {
		return "", nil
	}
	u, err := s.upload.PresignedGetObject(ctx, s.bucket, key, readTTL, url.Values{"response-cache-control": {"private, no-store"}})
	if err != nil {
		return "", fmt.Errorf("presign read %s: %w", key, err)
	}
	return u.String(), nil
}

// confirmImage 只有图片需要稳定地址，重复确认同一张图时复用原文件。
func (s *storage) confirmImage(ctx context.Context, key string) error {
	_, err := s.mc.StatObject(ctx, s.bucket, key, minio.StatObjectOptions{})
	if err == nil {
		return nil
	}
	if minio.ToErrorResponse(err).Code != minio.NoSuchKey {
		return fmt.Errorf("stat image %s: %w", key, err)
	}
	data, err := s.readUpload(ctx, "uploads/"+key, maxImageSize)
	if err != nil {
		return err
	}
	typ := http.DetectContentType(data)
	if len(data) > maxImageSize || allowedTypes[kindImage][typ] != path.Ext(key) {
		return ErrInvalidImage
	}
	if err := s.putFile(ctx, key, data, typ); err != nil && minio.ToErrorResponse(err).StatusCode != http.StatusPreconditionFailed {
		return fmt.Errorf("confirm image %s: %w", key, err)
	}
	return nil
}

func (s *storage) readUpload(ctx context.Context, key string, limit int64) ([]byte, error) {
	obj, err := s.mc.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("get upload %s: %w", key, err)
	}
	defer func() { _ = obj.Close() }()
	data, err := io.ReadAll(io.LimitReader(obj, limit+1))
	if err != nil {
		if minio.ToErrorResponse(err).Code == minio.NoSuchKey {
			return nil, ErrContentNotUploaded
		}
		return nil, fmt.Errorf("read upload %s: %w", key, err)
	}
	return data, nil
}

func (s *storage) putFile(ctx context.Context, key string, data []byte, typ string) error {
	opts := minio.PutObjectOptions{ContentType: typ, DisableMultipart: true}
	opts.SetMatchETagExcept("*")
	_, err := s.mc.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)), opts)
	return err
}

func (s *storage) readContent(ctx context.Context, key string) (string, error) {
	obj, err := s.mc.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return "", fmt.Errorf("get object %s: %w", key, err)
	}
	defer func() { _ = obj.Close() }()

	data, err := io.ReadAll(io.LimitReader(obj, maxContentSize))
	if err != nil {
		return "", fmt.Errorf("read object %s: %w", key, err)
	}
	return string(data), nil
}
