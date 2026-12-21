package context

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAutoRewriteRejectsNonThreeWordOutput(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"a b c d"}}]}`))
	}))
	defer srv.Close()
	old := aiHTTPClient
	aiHTTPClient = func() *http.Client { return srv.Client() }
	defer func() { aiHTTPClient = old }()
	t.Setenv("RW_AI_URL", srv.URL)
	t.Setenv("RW_AI_MODELS", "m")
	if got := AutoRewrite(context.Background(), "登录页面不好看"); got != "" {
		t.Fatalf("超过三个词应拒收: %q", got)
	}
}

func TestAutoRewriteReturnsShortLine(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"redis key prefix"}}]}`))
	}))
	defer srv.Close()
	old := aiHTTPClient
	aiHTTPClient = func() *http.Client { return srv.Client() }
	defer func() { aiHTTPClient = old }()
	t.Setenv("RW_AI_URL", srv.URL)
	t.Setenv("RW_AI_MODELS", "m")
	if got := AutoRewrite(context.Background(), "redis key 前缀"); got != "redis key prefix" {
		t.Fatalf("应返回改写结果: %q", got)
	}
}

func TestAutoRewriteDisabledWithoutConfig(t *testing.T) {
	t.Setenv("RW_AI_URL", "")
	t.Setenv("RW_AI_MODELS", "")
	if got := AutoRewrite(context.Background(), "redis key 前缀"); got != "" {
		t.Fatalf("未配置不应请求模型: %q", got)
	}
}
