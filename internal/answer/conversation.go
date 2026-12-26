package answer

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"folio/internal/idgen"
	"folio/internal/passage"
)

// 上下文由服务端签发，保存在当前页面内存。浏览器不能自行追加模型角色或伪造引用。
// 进程重启自动失效。密钥、对话和模型输出均不写入数据库、日志或持久化缓存。
func newContextBox() cipher.AEAD {
	var key [32]byte
	rand.Read(key[:])
	block, err := aes.NewCipher(key[:])
	if err != nil {
		panic(err)
	}
	box, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		panic(err)
	}
	return box
}

type exchange struct {
	Ask   string `json:"q"`
	Reply string `json:"a"`
}

type conversation struct {
	Until int64      `json:"expires"`
	Turns []exchange `json:"turns"`
	// 当前回答可能间接依赖较早的一轮，所以即使文本滑出窗口也保留权限依赖。
	Revisions map[idgen.ID]uint64 `json:"posts"`
	// 只在用户明确追问引用时才将最近一组已复核的摘录交给模型。
	Quotes []string `json:"quotes,omitempty"`
}

func scopeOf(q Question) []byte {
	return []byte(fmt.Sprintf("xns-v1:%d:%d:%s%s", q.viewer, len(q.Tag), q.Tag, q.Question))
}

func (s *Service) resume(q Question) (conversation, bool) {
	var c conversation
	if q.FollowUp == "" || len(q.Continuation) > 24<<10 {
		return c, false
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(q.Continuation)
	if err != nil || len(raw) < s.contextBox.Overhead() {
		return c, false
	}
	data, err := s.contextBox.Open(nil, nil, raw, scopeOf(q))
	if err != nil || json.Unmarshal(data, &c) != nil || time.Now().Unix() >= c.Until || len(c.Turns) == 0 {
		return conversation{}, false
	}
	return c, true
}

// 只保留本轮模型需要的短上下文，长答保留开头与结尾，过长对话保留首轮和最近五轮。
func concise(text string, maxRunes int) string {
	text = strings.TrimSpace(passage.Redact(text))
	r := []rune(text)
	if len(r) <= maxRunes {
		return text
	}
	tail := maxRunes / 4
	return string(r[:maxRunes-tail-1]) + "…" + string(r[len(r)-tail:])
}

func (s *Service) remember(c conversation, q Question, answer string, docs []evidence) string {
	if c.Revisions == nil {
		c.Revisions = map[idgen.ID]uint64{}
	}
	if len(docs) > 0 {
		c.Quotes = nil
	}
	for _, doc := range docs {
		c.Revisions[doc.PostID] = doc.Revision
		c.Quotes = append(c.Quotes, passage.Redact(doc.Quote))
	}
	if len(c.Revisions) > 64 {
		return ""
	}
	c.Until = time.Now().Add(30 * time.Minute).Unix()
	ask := q.Question
	if q.FollowUp != "" {
		ask = q.FollowUp
	}
	// 短程序优先整体保留，避免截断函数体导致“改上面的代码”时缺失关键逻辑。
	reply := concise(answer, 800)
	if strings.Contains(answer, "\x60\x60\x60") || strings.Contains(answer, "~~~") {
		if code := concise(answer, 1500); len(code) <= 3650 {
			reply = code
		}
	}
	c.Turns = append(c.Turns, exchange{concise(ask, 300), reply})
	for len(c.Turns) > 6 {
		c.Turns = append(c.Turns[:1], c.Turns[2:]...)
	}
	// 单位是字节。用量限制在请求发出前还要按实际提示词再次核算。
	remaining := 5500
	for i := len(c.Turns) - 1; i >= 0; i-- {
		e := &c.Turns[i]
		if i != len(c.Turns)-1 {
			e.Reply = concise(e.Reply, 320)
		}
		remaining -= len(e.Ask) + len(e.Reply)
		if remaining < 0 {
			c.Turns = c.Turns[i+1:]
			break
		}
	}
	return s.seal(c, q)
}

func (s *Service) seal(c conversation, q Question) string {
	data, err := json.Marshal(c)
	if err != nil || len(data) > 16000 {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(s.contextBox.Seal(nil, nil, data, scopeOf(q)))
}
