//go:build lab

package answer

import (
	"encoding/json"
	"os"
	"testing"
)

// 在生成完毕的真实回答上测试展示规则。仅读取实际输入原句和生成正文，不能读取人工标签。
func TestReviewAttribution(t *testing.T) {
	dest := os.Getenv("XNS_CHECK_SOURCES")
	if dest == "" {
		t.Skip("仅供离线诊断")
	}
	const records = "../../docs/tech-community/evidence/rag/phase1/"
	var materials map[string][]struct {
		Source
		Group int    `json:"group"`
		Topic string `json:"topic"`
	}
	read := func(name string, target any) {
		raw, err := os.ReadFile(records + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(raw, target); err != nil {
			t.Fatal(err)
		}
	}
	read("packets", &materials)
	chosen := map[string][]Source{}
	for _, name := range []string{"facts", "chinese"} {
		var data struct {
			Rows []struct {
				Key, Prompt, Text string
				Stats             Stats `json:"timings"`
			}
		}
		read(name, &data)
		for _, row := range data.Rows {
			var docs []evidence
			for _, p := range materials[row.Key] {
				docs = append(docs, evidence{Source: p.Source, archive: true, bundle: p.Group, subject: p.Topic})
			}
			if len(docs) > 0 && archiveDigest(docs) != row.Stats.ArchiveDigest {
				t.Fatal("材料有变", row.Key)
			}
			var refs []Source
			for _, d := range citedArchive(docs, row.Prompt, row.Text) {
				refs = append(refs, d.Source)
			}
			chosen[row.Key] = refs
		}
	}
	if len(chosen) != 90 {
		t.Fatal("题数错误")
	}
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.NewEncoder(out).Encode(chosen); err != nil {
		t.Fatal(err)
	}
	if err = out.Close(); err != nil {
		t.Fatal(err)
	}
}
