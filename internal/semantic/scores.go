package semantic

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"slices"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

// 仅复用本机重排数值。键覆盖端点、已脱敏问句、提示和全部段落及其顺序。
// 不保存问题、原文、权限、来源编号或生成答案，任何段落改动都会产生新的键。
type scoreEntry struct {
	scores  []float64
	expires time.Time
}

type scoreMemo struct {
	mu    sync.Mutex
	calls singleflight.Group
	data  map[[sha256.Size]byte]scoreEntry
}

var recentScores scoreMemo

func (m *scoreMemo) lookup(ctx context.Context, payload map[string]any, fetch func() ([]float64, error)) ([]float64, error) {
	origin := titleOrigin()
	if origin == "" || ctx.Err() != nil {
		return nil, errTitles
	}
	raw, err := json.Marshal([]any{origin, payload})
	if err != nil || len(raw) > 129<<10 {
		return nil, errTitles
	}
	key := sha256.Sum256(raw)
	result := m.calls.DoChan(string(key[:]), func() (any, error) {
		m.mu.Lock()
		hit := m.data[key]
		m.mu.Unlock()
		if hit.scores != nil && time.Now().Before(hit.expires) {
			return hit.scores, nil
		}
		scores, err := fetch()
		if err != nil || ctx.Err() != nil {
			return nil, errTitles
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.data == nil {
			m.data = make(map[[sha256.Size]byte]scoreEntry)
		}
		if len(m.data) >= 128 {
			var first time.Time
			var victim [sha256.Size]byte
			for id, item := range m.data {
				if first.IsZero() || item.expires.Before(first) {
					first = item.expires
					victim = id
				}
			}
			delete(m.data, victim)
		}
		m.data[key] = scoreEntry{scores: scores, expires: time.Now().Add(2 * time.Minute)}
		return scores, nil
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case r := <-result:
		if r.Err != nil {
			return nil, r.Err
		}
		return slices.Clone(r.Val.([]float64)), nil
	}
}
