package answer

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"folio/internal/intent"
	"folio/internal/post"
	"folio/internal/search"
)

type withBodies struct {
	*fixture
	fetches  atomic.Int32
	searches int
	errBody  error
}

func (f *withBodies) Candidates(ctx context.Context, q, tag, rid string, hybrid bool) (search.Selection, error) {
	selection, err := f.fixture.Candidates(ctx, q, tag, rid, hybrid)
	selection.Posts = selection.Posts[:1]
	return selection, err
}
func (f *withBodies) BodyCandidates(ctx context.Context, q intent.EvidenceQuery, tag string) ([]search.Candidate, error) {
	f.searches++
	if _, ok := ctx.Deadline(); !ok || len(q.Groups) < 2 {
		return nil, errors.New("未设置超时或未提供有效正文词组")
	}
	if f.errBody != nil {
		return nil, f.errBody
	}
	return f.docs, nil
}
func (f *withBodies) Content(ctx context.Context, p *post.Post) (string, error) {
	f.fetches.Add(1)
	return f.fixture.Content(ctx, p)
}
func TestChatBodyAndVerification(t *testing.T) {
	fakeScoring(t)
	const support = "Use the reader on each incoming file to count lines without buffering the entire file."
	const code = "count = sum(1 for line in reader)"
	source := "Read a file|" + strings.Replace(archiveBody, "Use highlight Cursor to change the cursor color in GUI Vim.", support+"\n\n```\n"+code+"\n```", 1)
	empty := "Question|" + strings.Replace(archiveBody, "Use highlight Cursor to change the cursor color in GUI Vim.", "Only output?", 1)
	f := &withBodies{fixture: newFixture(empty, source)}
	s, requests := chatFixture(t, f.fixture, "使用 reader 对文件逐行计数，避免完整缓存。可以用 count = sum(1 for line in reader)。")
	s.finder, s.posts = f, f
	ask := Question{Question: "How to count incoming file lines?"}
	events, end, _ := turn(t, s, ask, nil)
	if f.searches != 1 || f.calls != 1 || end.Stats.Searches != 2 || end.Stats.ModelCalls != 1 || len(paragraphs(events)) != 2 || len(requests()) != 1 || !strings.Contains(requests()[0], support) || !strings.Contains(requests()[0], code) {
		t.Fatalf("正文未参与或请求次数错误 %+v %v", end, f.searches)
	}
	if f.fetches.Load() != 1 {
		t.Error("连续的两段原文只需读一次原文件")
	}
	f.bodies[f.docs[1].ID] = strings.Replace(f.bodies[f.docs[1].ID], code, "changed()", 1)
	_, end, _ = turn(t, s, ask, nil)
	if end.Code != "withdrawn" || len(requests()) != 1 {
		t.Fatal("同一回答的第二块也必须核对", end.Code)
	}
}

func TestBodyLossDoesNotInvalidatePrimary(t *testing.T) {
	fakeScoring(t)
	f := &withBodies{fixture: newFixture("Vim|" + archiveBody), errBody: context.DeadlineExceeded}
	s, requests := chatFixture(t, f.fixture, "在 GUI Vim 中使用 highlight Cursor 更换光标颜色。")
	s.finder = f
	events, end, _ := turn(t, s, Question{Question: "How to adjust Vim cursor color?"}, nil)
	if end.Code != "ok" || len(paragraphs(events)) != 1 || len(requests()) != 1 || f.searches != 1 || f.calls != 1 {
		t.Fatal("补检不可用时仍可用主结果", end.Code)
	}
	_, end, _ = turn(t, s, Question{Question: "昨天我的 Vim 日志有多少行？"}, nil)
	if end.Code != "insufficient" || f.searches != 1 || len(requests()) != 1 {
		t.Fatal("现场问题不能走正文补查", end.Code)
	}
}

type overlappedFinder struct {
	*withBodies
	began chan struct{}
}

func (f *overlappedFinder) Candidates(ctx context.Context, q, tag, rid string, hybrid bool) (search.Selection, error) {
	select {
	case <-f.began:
		return f.withBodies.Candidates(ctx, q, tag, rid, hybrid)
	case <-time.After(300 * time.Millisecond):
		return search.Selection{}, errors.New("正文补检未并行")
	}
}

func (f *overlappedFinder) BodyCandidates(ctx context.Context, q intent.EvidenceQuery, tag string) ([]search.Candidate, error) {
	close(f.began)
	return f.withBodies.BodyCandidates(ctx, q, tag)
}

func TestIndependentBodyRetrievalOverlapsKeyword(t *testing.T) {
	fakeScoring(t)
	f := &overlappedFinder{withBodies: &withBodies{fixture: newFixture("Vim|" + archiveBody)}, began: make(chan struct{})}
	s, _ := chatFixture(t, f.fixture, "在 GUI Vim 用 highlight Cursor 改变光标颜色。")
	s.finder = f
	_, end, _ := turn(t, s, Question{Question: "How to adjust Vim cursor color?"}, nil)
	if end.Code != "ok" || end.Stats.Searches != 2 || f.searches != 1 {
		t.Fatal("两路检索没有重合，或超出限额", end.Code)
	}
}
