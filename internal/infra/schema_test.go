package infra

import (
	"database/sql"
	"os"
	"testing"
)

func TestCommunitySchemaBeforeStartup(t *testing.T) {
	if os.Getenv("FOLIO_INTEGRATION") != "1" {
		t.Skip("仅隔离测试库")
	}
	db, err := sql.Open("mysql", "folio:folio@tcp(127.0.0.1:3306)/folio")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := CheckCommunitySchema(ctx, conn); err != nil {
		t.Fatal(err)
	}

	// 临时表只在当前物理连接上遮蔽 posts，不会修改其他连接看到的表或任何原有数据。
	if _, err := conn.ExecContext(ctx, "CREATE TEMPORARY TABLE posts (id BINARY(16) PRIMARY KEY, revision BIGINT)"); err != nil {
		t.Fatal(err)
	}
	if err := CheckCommunitySchema(ctx, conn); err == nil {
		t.Fatal("缺少下架字段时不应启动")
	}
	if err := CheckCommunitySchema(ctx, db); err != nil {
		t.Fatal("其他连接应继续可用", err)
	}
}
