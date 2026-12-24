package idgen

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestUUIDv7StorageAndJSONUseDifferentRepresentations(t *testing.T) {
	id, err := New()
	if err != nil {
		t.Fatal(err)
	}
	value, err := id.Value()
	if err != nil {
		t.Fatal(err)
	}
	raw, ok := value.([]byte)
	if !ok || len(raw) != 16 || !slices.Equal(raw, id[:]) {
		t.Fatalf("SQL value = %v (%T), want UUID bytes", value, value)
	}
	var scanned ID
	if err := scanned.Scan(value); err != nil || scanned != id {
		t.Fatalf("Scan = %s, %v; want %s", scanned, err, id)
	}
	rawJSON, err := json.Marshal(id)
	if err != nil || string(rawJSON) != `"`+id.String()+`"` {
		t.Fatalf("json.Marshal = %s, %v", rawJSON, err)
	}
	var decoded ID
	if err := json.Unmarshal(rawJSON, &decoded); err != nil || decoded != id {
		t.Fatalf("json.Unmarshal = %s, %v; want %s", decoded, err, id)
	}
	if err := json.Unmarshal([]byte(`"123456"`), &decoded); err == nil {
		t.Fatal("numeric string accepted as UUIDv7")
	}
}
