package main

import (
	"crypto/sha256"
	"testing"

	"folio/internal/idgen"
	"folio/internal/postpack"
)

func TestCheckArchive(t *testing.T) {
	content := []byte("hello世界")
	hash := sha256.Sum256(content)
	first, second := idgen.ID{1}, idgen.ID{2}
	a, _ := postpack.Key(hash, 0, first, content[:5])
	b, _ := postpack.Key(hash, 5, second, content[5:])
	rows := []storedPost{{ID: second, Key: b, Size: 6}, {ID: first, Key: a, Size: 5}}
	pack := archiveInfo{Object: postpack.Object(hash), Stored: int64(len(content)), Posts: 2}
	if err := checkArchive(pack, rows, content); err != nil {
		t.Fatal(err)
	}
	if rows[0].Body != "hello" || rows[1].Body != "世界" {
		t.Fatal("恢复对象中的帖子顺序错误")
	}
	if err := checkArchive(pack, rows, []byte("hellO世界")); err == nil {
		t.Fatal("未拒绝修改的归档")
	}
	rows[1].Key = a
	if err := checkArchive(pack, rows, content); err == nil {
		t.Fatal("未拒绝重叠的区间")
	}
	if err := checkArchive(pack, rows[:1], content); err == nil {
		t.Fatal("未拒绝丢失的帖子")
	}
}
