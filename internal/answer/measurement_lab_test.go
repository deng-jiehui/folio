//go:build lab

package answer

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"folio/internal/config"
	"folio/internal/counter"
	"folio/internal/feed"
	"folio/internal/infra"
	"folio/internal/interaction"
	"folio/internal/post"
	"folio/internal/search"
	"folio/internal/user"
)

// 限定为随包的五套语料，禁止从环境变量拼接任意路径。
var rankCorpus = regexp.MustCompile(`^v[1-5]$`)

func TestRankCorpus(t *testing.T) {
	for _, name := range []string{"v1", "v2", "v3", "v4", "v5"} {
		if !rankCorpus.MatchString(name) {
			t.Errorf("未接受已交付题集 %q", name)
		}
	}
	for _, name := range []string{"v0", "v6", "v51", "../v5", "v2.json", "v5\n"} {
		if rankCorpus.MatchString(name) {
			t.Errorf("未拒绝非法名称 %q", name)
		}
	}
}

// 只读实验。固定端口与 90 篇样本的独立实例一致，不启动建表、回填或后台清理。
func TestReadOnlyRank(t *testing.T) {
	const root = "../../"
	if os.Getenv("XNS_RANK_LAB") != "1" {
		t.Skip("仅独立评测环境")
	}
	project := os.Getenv("XNS_EVAL_PROJECT")
	if project == "" {
		project = "xnseval"
	}
	if !regexp.MustCompile(`^xnseval[0-9]{0,8}$`).MatchString(project) {
		t.Fatal("评测项目名无效")
	}
	path := root + "tmp/" + project + "/local.yaml"
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), "127.0.0.1:18306") || !strings.Contains(string(raw), "127.0.0.1:24200") {
		t.Fatal("未找到指定隔离配置")
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	deps, err := infra.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer deps.Close()
	posts := post.NewService(deps.MySQL, deps.MinIO, deps.MinIOUpload, cfg.MinIO.Bucket, cfg.MinIO.PublicBaseURL)
	users := user.NewService(deps.MySQL, deps.Redis)
	f := feed.NewService(deps.Redis, posts, users, counter.NewService(deps.MySQL), interaction.NewService(deps.MySQL, deps.Redis))
	s := search.NewService(deps.ES, deps.Redis, f, posts)
	var set struct {
		Cases []struct{ ID, Question string }
	}
	corpus := os.Getenv("XNS_CORPUS")
	if corpus == "" {
		corpus = "v1"
	}
	if !rankCorpus.MatchString(corpus) {
		t.Fatal("题集名无效")
	}
	data, err := os.ReadFile(root + "bench/community/corpus-" + corpus + ".json")
	if err != nil || json.Unmarshal(data, &set) != nil || len(set.Cases) != 100 {
		t.Fatal("无法读取完整评测集")
	}
	var file *os.File
	if out := os.Getenv("XNS_RANK_OUT"); out != "" {
		file, err = os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
	}
	for _, q := range set.Cases {
		if ids := os.Getenv("XNS_RANK_IDS"); ids != "" && !strings.Contains(","+ids+",", ","+q.ID+",") {
			continue
		}
		for _, method := range []string{"keyword", "hybrid", "rerank"} {
			start := time.Now()
			ctx := t.Context()
			selection, err := s.Candidates(ctx, q.Question, "", "", method != "keyword")
			if err != nil {
				t.Fatal(err)
			}
			srv := New(s, posts, deps.Redis, Options{Retrieval: method})
			stats := Stats{}
			candidates := srv.rank(ctx, selection, q.Question, &stats)
			var ids, keys []string
			for _, doc := range candidates {
				ids = append(ids, doc.ID.String())
			}
			candidateMS := elapsed(start)
			chosen, _ := selectSources(ctx, candidates, q.Question, "")
			for _, e := range chosen {
				keys = append(keys, e.PostID.String())
			}
			if file != nil {
				err = json.NewEncoder(file).Encode(map[string]any{"id": q.ID, "method": method, "top": ids, "selected": keys, "vector": selection.Vector, "rerankMS": stats.RerankMS, "fallback": stats.RankingFallback, "candidateMS": candidateMS, "totalMS": elapsed(start)})
				if err != nil {
					t.Fatal(err)
				}
			} else {
				t.Log(q.ID, method, terms(q.Question))
				for _, x := range chosen {
					t.Log(x.Title, x.score, x.present, x.technical, x.required)
				}
			}
		}
	}
}
