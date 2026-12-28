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
	return s.executeWithCache(ctx, query, nil)
}

func (s *Service) executeWithCache(ctx context.Context, query map[string]any, cache *bool) (searchResponse, error) {
	var result searchResponse
	body, err := esutil.JSONBody(query)
	if err != nil {
		return result, err
	}
	request := esapi.SearchRequest{
		Index: []string{readIndex}, Body: body,
		AllowPartialSearchResults: new(false), RequestCache: cache,
	}
	if err := esutil.Do(ctx, s.es, request, &result); err != nil {
		return searchResponse{}, fmt.Errorf("search: %w", err)
	}
	return result, nil
}

func (s *Service) keyword(ctx context.Context, q, tag, requestID string) (searchResponse, bool, error) {
	if len(requestID) > 80 {
		resp, err := s.firstKeywordPage(ctx, q, tag)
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
			resp, err := s.firstKeywordPage(ctx, q, tag)
			return resp, false, err
		}
		var task context.Context
		var cancel context.CancelFunc
		if requestID == "" {
			// 纯列表只合并同时在途的相同查询。最后一个读者退出时立即取消。
			task, cancel = context.WithCancel(context.WithoutCancel(ctx))
		} else {
			task, cancel = context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		}
		call = &pending{done: make(chan struct{}), cancel: cancel}
		pairs.active[key] = call
		go func() {
			defer cancel()
			if requestID != "" {
				// 列表和解答保留原请求对，底层查询还可与其他请求对的在途检索合并。
				call.response, _, call.err = s.keyword(task, q, tag, "")
			} else {
				call.response, call.err = s.firstKeywordPage(task, q, tag)
			}
			if requestID == "" {
				pairs.mu.Lock()
				if pairs.active[key] == call {
					delete(pairs.active, key)
				}
				pairs.mu.Unlock()
				close(call.done)
				return
			}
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
