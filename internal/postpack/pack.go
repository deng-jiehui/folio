// Package postpack 给只读归档帖提供按字节范围读取的私有正文。普通上传不接受这种 key。
package postpack

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"regexp"
	"strconv"

	"github.com/minio/minio-go/v7"

	"folio/internal/idgen"
)

const (
	Prefix      = "archive/v1/"
	MaxPackSize = 8 << 20
	MaxBodySize = 1 << 20
)

var packed = regexp.MustCompile("^" + regexp.QuoteMeta(Prefix) + `([a-f0-9]{64}\.pack)@([0-9]{1,7}):([0-9]{1,7}):([a-f0-9]{64})$`)

type reference struct {
	object     string
	start, end int64
	digest     string
}

// Object 以完整归档的内容摘要命名，重复导入使用相同对象。
func Object(sum [32]byte) string {
	return fmt.Sprintf("%s%x.pack", Prefix, sum)
}

func digest(id idgen.ID, body []byte) string {
	h := sha256.New()
	h.Write(id[:])
	h.Write(body)
	return fmt.Sprintf("%x", h.Sum(nil))
}

// Key 同时绑定帖子、版本对应的正文和精确区间，避免偏移配错时显示相邻帖。
func Key(pack [32]byte, start int64, id idgen.ID, body []byte) (string, error) {
	key := fmt.Sprintf("%s@%d:%d:%s", Object(pack), start, len(body), digest(id, body))
	if _, err := parse(key, int64(len(body))); err != nil {
		return "", err
	}
	return key, nil
}

func parse(key string, size int64) (reference, error) {
	m := packed.FindStringSubmatch(key)
	if m == nil {
		return reference{}, fmt.Errorf("非法归档正文键")
	}
	start, _ := strconv.ParseInt(m[2], 10, 64)
	n, _ := strconv.ParseInt(m[3], 10, 64)
	// MinIO 中 SetRange(0, 0) 表示无范围限制。导入的正文至少含两个字节。
	if n < 2 || n > MaxBodySize || n != size || start+n > MaxPackSize {
		return reference{}, fmt.Errorf("非法归档正文范围")
	}
	return reference{Prefix + m[1], start, start + n - 1, m[4]}, nil
}

func (ref reference) decode(id idgen.ID, r io.Reader) (string, error) {
	size := ref.end - ref.start + 1
	data, err := io.ReadAll(io.LimitReader(r, size+1))
	if err != nil {
		return "", err
	}
	if int64(len(data)) != size || digest(id, data) != ref.digest {
		return "", fmt.Errorf("归档正文校验失败")
	}
	return string(data), nil
}

// Read 仅供服务端在原有帖子可见性及版本检查后调用，不向浏览器签发整包地址。
func Read(ctx context.Context, mc *minio.Client, bucket string, id idgen.ID, key string, size int64) (string, error) {
	ref, err := parse(key, size)
	if err != nil {
		return "", err
	}
	opts := minio.GetObjectOptions{}
	if err := opts.SetRange(ref.start, ref.end); err != nil {
		return "", err
	}
	obj, err := mc.GetObject(ctx, bucket, ref.object, opts)
	if err != nil {
		return "", err
	}
	defer func() { _ = obj.Close() }()
	return ref.decode(id, obj)
}
