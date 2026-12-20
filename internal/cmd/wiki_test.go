package cmd

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDraftFallback(t *testing.T) {
	t.Setenv("RW_AI_KEY", "fixture")
	n := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		b, _ := io.ReadAll(r.Body)
		if r.Header.Get("Authorization") != "Bearer fixture" || !strings.Contains(string(b), "Caller") || strings.Contains(string(b), ".go") {
			t.Error("请求范围错误")
		}
		if n == 1 {
			w.WriteHeader(503)
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"E1 调用"}}]}`)
	}))
	defer srv.Close()
	pairs := [][2]string{{"Caller", "Callee"}}
	got, ok := requestDraft(context.Background(), srv.Client(), srv.URL, []string{"one", "two"}, pairs)
	if !ok || got != "E1 调用" || n != 2 {
		t.Fatal(got, n)
	}
	t.Setenv("RW_AI_URL", "http://example.invalid")
	if _, ok := dispatchDraft(context.Background(), pairs); ok {
		t.Fatal("不应允许明文传输")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := requestDraft(ctx, srv.Client(), srv.URL, []string{"one"}, pairs); ok || n != 2 {
		t.Fatal("取消后仍调度")
	}
}
