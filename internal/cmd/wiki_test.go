package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"repo-wiki/internal/wikiexport"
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
	data, _ := json.Marshal(pairs)
	got, ok := (&dispatcher{timeout: time.Second}).chat(context.Background(), srv.Client(), srv.URL, []string{"one", "two"}, data, pairPrompt, nil)
	if !ok || got != "E1 调用" || n != 2 {
		t.Fatal(got, n)
	}
	t.Setenv("RW_AI_URL", "http://example.invalid")
	if _, ok := dispatchDraft(context.Background(), pairs); ok {
		t.Fatal("不应允许明文传输")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := (&dispatcher{timeout: time.Second}).chat(ctx, srv.Client(), srv.URL, []string{"one"}, data, pairPrompt, nil); ok || n != 2 {
		t.Fatal("取消后仍调度")
	}
}

func TestBookRejectsInventedReferencesBeforeFallback(t *testing.T) {
	t.Setenv("RW_AI_KEY", "")
	p := wikiexport.Prompt{Symbols: []string{"Process"}}
	data, _ := json.Marshal(p)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model    string
			Messages []struct{ Content string }
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Messages) != 2 || req.Messages[0].Content != bookPrompt || req.Messages[1].Content != string(data) {
			t.Error("请求与本地符号范围不一致")
			w.WriteHeader(400)
			return
		}
		ref := "S99"
		if req.Model == "backup" {
			ref = "S1"
		}
		fmt.Fprintf(w, `{"choices":[{"message":{"content":"%s 入口"}}]}`, ref)
	}))
	defer srv.Close()
	got, ok := (&dispatcher{timeout: time.Second}).chat(context.Background(), srv.Client(), srv.URL, []string{"first", "backup"}, data, bookPrompt, p.Valid)
	if !ok || got != "S1 入口" {
		t.Fatal(got)
	}
}
