package search

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/elastic/go-elasticsearch/v8/esapi"

	"folio/internal/esutil"
)

// 客户端同一次提交发出两个 HTTP 请求。只共享 ES 首屏命中，禁止缓存整段回答、用户态或鉴权决定。
type pairKey struct{ request, query, tag string }
type pairedQueries struct {
	mu     sync.Mutex
	active map[pairKey]*pending
}
type pending struct {
	waiters  int
	done     chan struct{}
	cancel   context.CancelFunc
	response searchResponse
	err      error
}

func (s *Service) execute(ctx context.Context, query map[string]any) (searchResponse, error) {
	var result searchResponse
	body, err := esutil.JSONBody(query)
	if err != nil {
		return result, err
	}
	if err := esutil.Do(ctx, s.es, esapi.SearchRequest{Index: []string{readIndex}, Body: body, AllowPartialSearchResults: new(false)}, &result); err != nil {
		return searchResponse{}, fmt.Errorf("search: %w", err)
	}
	return result, nil
}

func (s *Service) keyword(ctx context.Context, q, tag, requestID string) (searchResponse, bool, error) {
	if requestID == "" || len(requestID) > 80 {
		resp, err := s.execute(ctx, searchQuery(q, tag))
		return resp, false, err
	}
	key := pairKey{requestID, q, tag}
	pairs := &s.pairs
	pairs.mu.Lock()
	if pairs.active == nil {
		pairs.active = make(map[pairKey]*pending)
	}
	call, shared := pairs.active[key]
	if !shared {
		if len(pairs.active) >= 128 {
			pairs.mu.Unlock()
			return s.keyword(ctx, q, tag, "")
		}
		task, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		call = &pending{done: make(chan struct{}), cancel: cancel}
		pairs.active[key] = call
		go func() {
			defer cancel()
			call.response, call.err = s.execute(task, searchQuery(q, tag))
			close(call.done)
			// 允许另一条稍后到达的请求复用一页候选。过期任务不能删掉相同键下的新任务。
			time.AfterFunc(1500*time.Millisecond, func() {
				pairs.mu.Lock()
				defer pairs.mu.Unlock()
				if pairs.active[key] == call {
					delete(pairs.active, key)
				}
			})
		}()
	}
	call.waiters++
	pairs.mu.Unlock()

	select {
	case <-ctx.Done():
		pairs.mu.Lock()
		call.waiters--
		if call.waiters == 0 {
			call.cancel()
			if pairs.active[key] == call {
				delete(pairs.active, key)
			}
		}
		pairs.mu.Unlock()
		return searchResponse{}, shared, ctx.Err()
	case <-call.done:
		pairs.mu.Lock()
		call.waiters--
		if call.err != nil && pairs.active[key] == call {
			delete(pairs.active, key)
		}
		pairs.mu.Unlock()
		return call.response, shared, call.err
	}
}
