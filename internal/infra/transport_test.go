package infra

import (
	"net/http"
	"testing"
)

func TestElasticTransportDoesNotChangeGlobalDefaults(t *testing.T) {
	base := http.DefaultTransport.(*http.Transport)
	before := base.MaxIdleConnsPerHost
	tr, err := elasticTransport()
	if err != nil {
		t.Fatal(err)
	}
	if tr == base || tr.MaxIdleConnsPerHost != 64 || tr.DisableKeepAlives || tr.MaxConnsPerHost != base.MaxConnsPerHost {
		t.Fatal("只调整 ES 空闲连接复用，不修改全局客户端或限制活跃并发")
	}
	if base.MaxIdleConnsPerHost != before || tr.IdleConnTimeout != base.IdleConnTimeout {
		t.Fatal("全局配置或连接超时被意外改动")
	}
}
