// Package answer 为社区搜索提供独立的答疑通路，引用只使用当前公开的原文。
package answer

import (
	"context"
	"crypto/cipher"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/errgroup"

	"folio/internal/idgen"
	"folio/internal/passage"
	"folio/internal/post"
	"folio/internal/search"
)

type Question struct {
	RequestID    string `json:"request_id"`
	Question     string `json:"question"`
	Tag          string `json:"tag"`
	FollowUp     string `json:"follow_up,omitempty"`
	Continuation string `json:"continuation,omitempty"`
	viewer       uint64
}

type Stats struct {
	RetrievalMS      float64 `json:"retrieval_ms"`
	RerankMS         float64 `json:"rerank_ms"`
	RankingFallback  string  `json:"ranking_fallback,omitempty"`
	VerificationMS   float64 `json:"verification_ms"`
	ModelMS          float64 `json:"model_ms"`
	TotalMS          float64 `json:"total_ms"`
	FirstMS          float64 `json:"first_ms"`
	Shared           bool    `json:"shared_candidates"`
	Vector           bool    `json:"vector"`
	Searches         int     `json:"searches"`
	ModelCalls       int     `json:"model_calls"`
	PromptTokens     int     `json:"prompt_tokens"`
	CompletionTokens int     `json:"completion_tokens"`
	Fallback         string  `json:"fallback,omitempty"`
}

type Event struct {
	RequestID    string   `json:"request_id"`
	Name         string   `json:"-"`
	Text         string   `json:"text,omitempty"`
	Code         string   `json:"code,omitempty"`
	Mode         string   `json:"mode,omitempty"`
	Sources      []Source `json:"sources,omitempty"`
	Citations    []int    `json:"citations,omitempty"`
	Stats        *Stats   `json:"timings,omitempty"`
	Continuation string   `json:"continuation,omitempty"`
}
type finder interface {
	Candidates(context.Context, string, string, string, bool) (search.Selection, error)
}
type authority interface {
	PublicPosts(context.Context, []idgen.ID) (map[idgen.ID]*post.Post, error)
	Content(context.Context, *post.Post) (string, error)
}

type Service struct {
	finder     finder
	posts      authority
	redis      *redis.Client
	options    Options
	slots      chan struct{}
	contextBox cipher.AEAD
}

func New(f finder, p authority, redis *redis.Client, o Options) *Service {
	o.defaults()
	return &Service{finder: f, posts: p, redis: redis, options: o, slots: make(chan struct{}, o.Concurrency), contextBox: newContextBox()}
}

func elapsed(start time.Time) float64 { return float64(time.Since(start).Microseconds()) / 1000 }

var errWithdrawn = errors.New("evidence withdrawn")

// verify 每次核对所有参与本次答案的来源；核验失败不得沿用任何旧权限。
// 首次还要用私有桶中的当前文件逐段比对，不能仅凭 ES 标题和 revision 相等就认可原文。
func (s *Service) verify(ctx context.Context, ev []evidence, tag string, original bool) error {
	ids := make([]idgen.ID, len(ev))
	for i, v := range ev {
		ids[i] = v.PostID
	}
	rows, err := s.posts.PublicPosts(ctx, ids)
	if err != nil {
		return err
	}
	for _, v := range ev {
		p := rows[v.PostID]
		if p == nil || p.Hidden || p.Revision == 0 || p.Revision != v.Revision || passage.Redact(p.Title) != v.Title ||
			(tag != "" && !slices.Contains(p.Tags, tag)) {
			return errWithdrawn
		}
	}
	if !original {
		return nil
	}
	group, gctx := errgroup.WithContext(ctx)
	for _, v := range ev {
		group.Go(func() error {
			body, err := s.posts.Content(gctx, rows[v.PostID])
			if err != nil {
				return err
			}
			for _, b := range passage.Split(body) {
				if b.Anchor == v.Anchor && b.Text == v.raw && passage.Redact(b.Heading) == v.Heading && strings.Contains(b.Text, v.Quote) {
					return nil
				}
			}
			return errWithdrawn
		})
	}
	return group.Wait()
}

// Run 分开发送核验过的原文和模型生成的正文。调用者断开即取消下游操作。
func (s *Service) Run(parent context.Context, q Question, emit func(Event) error) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(parent, s.options.Timeout)
	defer cancel()
	stats := &Stats{}
	mode := "extract"
	send := func(e Event) bool {
		if parent.Err() != nil {
			return false
		}
		e.RequestID = q.RequestID
		if e.Name == "done" || e.Name == "error" {
			stats.TotalMS = elapsed(start)
			e.Stats = stats
			e.Mode = mode
		}
		if err := emit(e); err != nil {
			cancel()
			return false
		}
		return true
	}
	fail := func(err error) {
		e := Event{Name: "error", Code: "unavailable", Text: "暂时无法核验社区原文，请稍后重试。"}
		if errors.Is(err, errWithdrawn) {
			e.Code = "withdrawn"
			e.Text = "来源权限或版本已变化，已停止解答，请重新检索。"
		}
		if ctx.Err() != nil {
			e.Code = "timeout"
			e.Text = "解答超时，仍可浏览下方帖子。"
		}
		send(e)
	}
	if !send(Event{Name: "status", Text: "正在查找相关帖子"}) {
		return
	}
	if s.options.Mode == "off" {
		send(Event{Name: "error", Code: "disabled", Text: "社区解答已关闭，仍可浏览搜索结果。"})
		return
	}
	question := strings.TrimSpace(q.Question)
	full := question
	if q.FollowUp != "" {
		full += " " + q.FollowUp
	}
	if question == "" || utf8.RuneCountInString(full) > 801 || passage.Unsafe(full) {
		send(Event{Name: "done", Code: "insufficient", Text: "社区暂未找到可靠答案。请提供具体的技术问题。"})
		return
	}
	chat := s.options.Mode == "chat"
	var memory conversation
	if chat && q.Continuation != "" {
		var ok bool
		memory, ok = s.resume(q)
		if !ok {
			send(Event{Name: "error", Code: "expired", Text: "对话已过期或话题已变化，请重新搜索。"})
			return
		}
		// 即使本次检索没有命中，也要及时撤掉失效的上文。
		then := time.Now()
		err := s.checkHistory(ctx, memory, q.Tag)
		stats.VerificationMS += elapsed(then)
		if err != nil {
			fail(err)
			return
		}
		if n := len(memory.Turns); n > 1 && !verification.MatchString(q.FollowUp) {
			full = question + " " + memory.Turns[n-1].Ask + " " + q.FollowUp
		}
	}
	var chosen []evidence
	// 明确追问上一组引用时，沿用经过主库复查的原段，避免新检索结果错换编号。
	for attempt := 0; attempt < 2 && !asksAboutSource(q, memory); attempt++ {
		query, id := full, q.RequestID
		if attempt == 1 {
			query = supplemental(question)
			id = ""
			if query == "" || query == full {
				break
			}
		}
		begin := time.Now()
		selection, err := s.finder.Candidates(ctx, query, q.Tag, id, s.options.Retrieval != "keyword" && attempt == 0)
		stats.Searches++
		stats.Shared = stats.Shared || selection.Shared
		stats.Vector = stats.Vector || selection.Vector
		if err != nil {
			fail(err)
			return
		}
		if attempt == 0 && s.options.Retrieval != "keyword" && !selection.Vector {
			stats.RankingFallback = "vector_unavailable"
		}
		ranked := s.rank(ctx, selection, query, stats)
		var conflict bool
		// 有明确新主题的追问先按本轮意图找原文，指代和验证步骤仍需结合原题。
		if chat && q.FollowUp != "" && !verification.MatchString(q.FollowUp) && slices.ContainsFunc(terms(q.FollowUp), technicalTerm) {
			chosen, conflict = selectSources(ctx, ranked, q.FollowUp, "")
		}
		if len(chosen) == 0 && !conflict {
			chosen, conflict = selectSources(ctx, ranked, question, q.FollowUp)
		}
		if chat && !conflict && len(chosen) == 0 {
			if subject := exampleSubject(q); subject != "" {
				// 宽泛技术名下的相互冲突资料不能作为例子，也不用于推断用户环境。
				chosen, _ = selectSources(ctx, ranked, subject, "")
			}
		}
		stats.RetrievalMS += elapsed(begin)
		if conflict {
			send(Event{Name: "done", Code: "insufficient", Text: "社区暂未找到可靠答案。现有资料对默认设置说法不一致，你使用的是哪个版本？"})
			return
		}
		if len(chosen) > 0 {
			break
		}
	}
	if ctx.Err() != nil {
		fail(ctx.Err())
		return
	}
	if len(chosen) == 0 && (!chat || !canExplain(q, memory)) {
		send(Event{Name: "done", Code: "insufficient", Text: "社区暂未找到可靠答案。当前范围内证据不足。"})
		return
	}
	// 只有原文摘录共用 300 字上限，生成正文预算按问题类型单独分配。
	remaining := 300
	kept := chosen[:0]
	for _, v := range chosen {
		cost := utf8.RuneCountInString(v.Quote) + 4
		if risk.MatchString(v.Quote) {
			cost += utf8.RuneCountInString(warning)
		}
		if cost > remaining {
			continue
		}
		remaining -= cost
		v.Number = len(kept) + 1
		v.URL = fmt.Sprintf("/post/%s?revision=%d#%s", v.PostID, v.Revision, v.Anchor)
		kept = append(kept, v)
	}
	chosen = kept
	if chat {
		s.reply(ctx, q, memory, chosen, stats, start, func(e Event) bool { mode = e.Mode; return send(e) }, fail)
		return
	}
	check := func(original bool) bool {
		then := time.Now()
		err := s.verify(ctx, chosen, q.Tag, original)
		stats.VerificationMS += elapsed(then)
		if err != nil {
			fail(err)
			return false
		}
		if ctx.Err() != nil {
			fail(ctx.Err())
			return false
		}
		return true
	}
	if !check(true) {
		return
	}
	if s.options.Mode == "model" {
		// 数据库检查与调用紧邻，不向模型提供 URL、身份信息、历史回复或正文之外的上下文。
		then := time.Now()
		before := stats.VerificationMS
		ids, reason := s.generate(ctx, full, chosen, stats, func() bool { return check(false) })
		stats.ModelMS = max(0, elapsed(then)-(stats.VerificationMS-before))
		if reason == "failed_check" {
			return
		}
		if ctx.Err() != nil {
			fail(ctx.Err())
			return
		}
		if !check(false) {
			return
		}
		if reason != "" {
			stats.Fallback = reason
			if !send(Event{Name: "status", Code: reason, Text: "模型暂不可用或引用校验未通过，以下为已核验原文。"}) {
				return
			}
		} else {
			mode = "model"
			// 只允许选择已有原句，不将自由生成文本、编号或链接透传给读者。
			if len(ids) == 0 {
				send(Event{Name: "done", Code: "insufficient", Text: "社区暂未找到可靠答案。相关原文不足以支持结论。"})
				return
			}
			// 生成时使用的所有来源在后续发送前仍须一起核查。
			for i := range chosen {
				if !slices.Contains(ids, i+1) {
					chosen[i].Number = 0
				}
			}
		}
	}
	number := 0
	for _, v := range chosen {
		if v.Number == 0 {
			continue
		}
		number++
		v.Number = number
		if !check(false) {
			return
		}
		if !send(Event{Name: "sources", Sources: []Source{v.Source}}) {
			return
		}
		if !check(false) {
			return
		}
		text := v.Quote
		if risk.MatchString(text) {
			text = warning + text
		}
		if !send(Event{Name: "paragraph", Text: text, Citations: []int{v.Number}, Mode: mode}) {
			return
		}
		if stats.FirstMS == 0 {
			stats.FirstMS = elapsed(start)
		}
	}
	if !check(false) {
		return
	}
	send(Event{Name: "done", Code: "ok"})
}

const warning = "有数据丢失风险，请先只读核对目标、差异和备份。"
