package answer

import (
	_ "embed"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"folio/internal/semantic"
)

//go:embed chat.txt
var chatPrompt string

//go:embed program.txt
var programPrompt string

//go:embed prompt.txt
var defaultPrompt string

type Options struct {
	Mode             string
	Retrieval        string
	Endpoint         string
	AuthorizedOrigin string
	Model            string
	APIKey           string
	Prompt           string
	Timeout          time.Duration
	ModelTimeout     time.Duration
	RerankTimeout    time.Duration
	Concurrency      int
	Rate             int
	TokenBudget      int
	DailyBudget      int
}

func limit(key string, def, upper int) int {
	n, err := strconv.Atoi(os.Getenv(key))
	if err != nil || n <= 0 || n > upper {
		return def
	}
	return n
}

func FromEnv() Options {
	total, model, budget := 8000, 2200, 3500
	if os.Getenv("XNS_ANSWER_MODE") == "chat" {
		total, model, budget = 28000, 25000, 10000
	}
	o := Options{
		Mode: os.Getenv("XNS_ANSWER_MODE"), Retrieval: os.Getenv("XNS_RETRIEVAL"),
		Endpoint: os.Getenv("XNS_ANSWER_URL"), AuthorizedOrigin: os.Getenv("XNS_AUTHORIZED_ORIGIN"),
		Model: os.Getenv("XNS_MODEL"), APIKey: os.Getenv("XNS_API_KEY"),
		Timeout:       time.Duration(limit("XNS_ANSWER_TIMEOUT_MS", total, 60000)) * time.Millisecond,
		RerankTimeout: time.Duration(limit("XNS_RERANK_TIMEOUT_MS", 60, 1000)) * time.Millisecond,
		ModelTimeout:  time.Duration(limit("XNS_MODEL_TIMEOUT_MS", model, 30000)) * time.Millisecond,
		Concurrency:   limit("XNS_ANSWER_CONCURRENCY", 8, 128), Rate: limit("XNS_ANSWER_RATE", 2, 200),
		TokenBudget: limit("XNS_TOKEN_BUDGET", budget, 32000),
		DailyBudget: limit("XNS_DAILY_BUDGET", 1000000, 100000000),
	}
	if name := os.Getenv("XNS_PROMPT_FILE"); name != "" {
		data, err := os.ReadFile(name)
		if err == nil && len(data) <= 8192 && strings.TrimSpace(string(data)) != "" {
			o.Prompt = string(data)
		} else if o.Mode == "model" || o.Mode == "chat" {
			o.Endpoint = ""
		}
	}
	o.defaults()
	return o
}

func (o *Options) defaults() {
	if o.Mode == "chat" {
		if o.Timeout <= 0 {
			o.Timeout = 28 * time.Second
		}
		if o.ModelTimeout <= 0 {
			o.ModelTimeout = 25 * time.Second
		}
		if o.TokenBudget <= 0 {
			o.TokenBudget = 10000
		}
		if o.Prompt == "" {
			o.Prompt = chatPrompt
		}
	} else if o.Mode != "model" && o.Mode != "off" {
		o.Mode = "extract"
	}
	if o.Retrieval != "hybrid" && o.Retrieval != "rerank" {
		o.Retrieval = "keyword"
	}
	if o.Concurrency <= 0 {
		o.Concurrency = 8
	}
	if o.Rate <= 0 {
		o.Rate = 2
	}
	if o.Timeout <= 0 {
		o.Timeout = 8 * time.Second
	}
	if o.RerankTimeout <= 0 {
		o.RerankTimeout = 60 * time.Millisecond
	}
	if o.ModelTimeout <= 0 {
		o.ModelTimeout = 2200 * time.Millisecond
	}
	if o.TokenBudget <= 0 {
		o.TokenBudget = 3500
	}
	if o.DailyBudget <= 0 {
		o.DailyBudget = 1000000
	}
	if o.Prompt == "" {
		o.Prompt = defaultPrompt
	}
}

// 非回环端点须额外指定获授权的 HTTPS 来源。客户端不能通过请求指定模型、地址或密钥。
func (o Options) authorized() bool {
	if semantic.Local(o.Endpoint) {
		return true
	}
	u, err := url.Parse(o.Endpoint)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" &&
		o.AuthorizedOrigin == "https://"+u.Host
}
