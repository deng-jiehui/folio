package postpack

import (
	"bytes"
	"crypto/sha256"
	"strings"
	"testing"

	"folio/internal/idgen"
)

func TestPackBindsContentToPost(t *testing.T) {
	data := []byte("头部\nhello 世界\ntail")
	from := len("头部\n")
	n := len("hello 世界")
	id := idgen.ID{5: 12}
	pack := sha256.Sum256(data)
	key, err := Key(pack, int64(from), id, data[from:from+n])
	if err != nil {
		t.Fatal(err)
	}
	ref, err := parse(key, int64(n))
	if err != nil {
		t.Fatal(err)
	}
	if len(key) > 256 || ref.object != Object(pack) || ref.start != int64(from) || ref.end != int64(from+n-1) {
		t.Fatal(key, ref)
	}
	for _, tc := range []struct {
		id   idgen.ID
		data []byte
		ok   bool
	}{
		{id, data[from : from+n], true},
		{idgen.ID{}, data[from : from+n], false},
		{id, data[from:], false},
		{id, data[from : from+n-1], false},
		{id, bytes.Repeat([]byte{'z'}, n), false},
	} {
		got, err := ref.decode(tc.id, bytes.NewReader(tc.data))
		if (err == nil) != tc.ok || (tc.ok && got != "hello 世界") || (!tc.ok && got != "") {
			t.Fatalf("正文校验错误 %q %v", got, err)
		}
	}
}

func TestInvalidPackRange(t *testing.T) {
	hash := strings.Repeat("1", 64)
	key := Prefix + hash + ".pack@0:2:" + hash
	for _, bad := range []string{
		key + "x", "x" + key, strings.Replace(key, hash, "../other", 1),
		strings.Replace(key, "@0:", "@-1:", 1), strings.Replace(key, "@0:", "@50000000:", 1),
		strings.Replace(key, "@0:", "@9223372036854775807:", 1),
		strings.Replace(key, ":2:", ":1:", 1), strings.Replace(key, ".pack", ".md", 1),
	} {
		if _, err := parse(bad, 2); err == nil {
			t.Errorf("接受了非法归档路径 %s", bad)
		}
	}
	for _, n := range []int64{0, 1, 3, 1<<20 + 1} {
		if _, err := parse(key, n); err == nil {
			t.Errorf("接受了错误大小 %d", n)
		}
	}
}
