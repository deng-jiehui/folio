// Package idgen 生成 UUIDv7，并统一 MySQL 和 JSON 中的 ID 表示。
package idgen

import (
	"database/sql/driver"
	"fmt"

	"github.com/google/uuid"
)

// ID 是笔记和消息使用的 UUIDv7。零值表示未指定 ID。
type ID uuid.UUID

// New 在应用进程内生成 UUIDv7。
func New() (ID, error) {
	value, err := uuid.NewV7()
	if err != nil {
		return ID{}, fmt.Errorf("generate UUIDv7: %w", err)
	}
	return ID(value), nil
}

// Parse 解析带连字符的 UUIDv7。
func Parse(text string) (ID, error) {
	if len(text) == 36 {
		value, err := uuid.Parse(text)
		if err == nil && value.Version() == 7 && value.Variant() == uuid.RFC4122 {
			return ID(value), nil
		}
	}
	return ID{}, fmt.Errorf("invalid UUIDv7 %q", text)
}

// String 返回带连字符的 UUID 文本。
func (id ID) String() string { return uuid.UUID(id).String() }

// MarshalText 以标准 UUID 字符串输出 ID，包括 JSON 中的 ID 字段。
func (id ID) MarshalText() ([]byte, error) { return uuid.UUID(id).MarshalText() }

// UnmarshalText 从标准 UUID 字符串读取 ID。
func (id *ID) UnmarshalText(text []byte) error {
	value, err := Parse(string(text))
	if err != nil {
		return err
	}
	*id = value
	return nil
}

// Value 使用原始 16 字节作为 MySQL 参数，保留 UUIDv7 的字节顺序。
func (id ID) Value() (driver.Value, error) { return id[:], nil }

// Scan 从 MySQL 的 BINARY(16) 列读取 ID。
func (id *ID) Scan(src any) error {
	raw, ok := src.([]byte)
	if !ok || len(raw) != len(*id) {
		return fmt.Errorf("scan UUIDv7: expected 16 bytes, got %T with length %d", src, len(raw))
	}
	*id = ID(raw)
	return nil
}
