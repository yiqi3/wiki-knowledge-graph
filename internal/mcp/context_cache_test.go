package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"repo-wiki/internal/lifecycle"
	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

func TestContextCacheAcrossConnections(t *testing.T) {
	cfg := testConfig(t)
	reg, err := storage.OpenRegistry(cfg.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	p, err := reg.RegisterProject(newGitRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	s, err := storage.OpenProjectStore(cfg.DataDir, p.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	deps := Deps{Config: cfg, cache: &contextCache{}}
	in := contextInput{ProjectID: p.ProjectID, Query: "BillingMode"}
	ask := func() string {
		r, _, err := handleContext(context.Background(), deps, in)
		if err != nil || r.IsError {
			t.Fatalf("%v %+v", err, r)
		}
		return r.Content[0].(*sdk.TextContent).Text
	}
	empty := ask()
	if ask() != empty || deps.cache.hits != 1 {
		t.Fatal("重复查询没有复用")
	}
	if _, err := lifecycle.WriteKnowledge(s, lifecycle.WriteInput{DocKey: "card:rule", Kind: "card", Title: "计费规则", Body: "BillingMode", Status: model.StatusVerified, SourceFiles: []string{"main.go"}, Basis: "测试"}, ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ask(), "计费规则") {
		t.Fatal("未感知另一个连接提交的更新")
	}
	in.IncludeHistory = true
	ask()
	in.TokenBudget = 3500
	ask()
	if deps.cache.hits != 1 {
		t.Fatal("不同参数复用缓存")
	}
	if err := s.SetDocStatus("card:rule", model.StatusDeprecated); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(ask(), "计费规则") {
		t.Fatal("失效知识仍在缓存")
	}
	if err := os.WriteFile(filepath.Join(p.RepoRoot, "main.go"), []byte("package main\nfunc BillingMode() {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := scanInto(context.Background(), deps, p, s); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ask(), "main.go") {
		t.Fatal("源码变更未使缓存失效")
	}
}
