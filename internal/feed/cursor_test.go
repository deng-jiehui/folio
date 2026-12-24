package feed

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"folio/internal/idgen"
)

const sampleID = "019b76da-a800-7123-89ab-0123456789ab"

func TestCursorRoundTrip(t *testing.T) {
	id, err := idgen.Parse(sampleID)
	if err != nil {
		t.Fatal(err)
	}
	at := time.UnixMilli(1_790_000_000_123).UTC()
	gotAt, gotID, err := decodeCursor(encodeCursor(at, id))
	if err != nil || !gotAt.Equal(at) || gotID != id {
		t.Fatalf("round trip = %v, %s, %v; want %v, %s", gotAt, gotID, err, at, id)
	}

	if at, id, err := decodeCursor(""); err != nil || !at.IsZero() || id != (idgen.ID{}) {
		t.Fatalf("empty cursor = %v, %s, %v; want zero position", at, id, err)
	}
}

func TestDecodeCursorRejectsGarbage(t *testing.T) {
	for _, cursor := range []string{"abc", "123", "x-" + sampleID, "1-x", "1-0"} {
		if _, _, err := decodeCursor(cursor); !errors.Is(err, errBadCursor) {
			t.Errorf("decodeCursor(%q) error = %v, want errBadCursor", cursor, err)
		}
	}
}

func TestParseIDs(t *testing.T) {
	want := []string{sampleID, "019b76da-a801-7123-89ab-0123456789ab", "019b76da-a802-7123-89ab-0123456789ab"}
	ids, err := parseIDs(strings.Join(want, ", "))
	got := make([]string, len(ids))
	for i, id := range ids {
		got[i] = id.String()
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("parseIDs = %v, %v; want %v", got, err, want)
	}
	tooMany := strings.Repeat(sampleID+",", maxCardIDs) + sampleID
	for _, raw := range []string{"", sampleID + ",x", tooMany} {
		if _, err := parseIDs(raw); err == nil {
			t.Errorf("parseIDs(%q) should fail", raw)
		}
	}
}
