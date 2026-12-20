// fixture_test 为独立验收构造最小仓库与真实索引环境，不依赖实现者的测试夹具。
package qualityaccept

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	ctxeng "repo-wiki/internal/context"
	"repo-wiki/internal/incremental"
	"repo-wiki/internal/scanner"
	"repo-wiki/internal/storage"
)

type projectEnv struct {
	repo  string
	store *storage.Store
	id    string
}

// newProject 创建带 .git 标记的临时仓库、注册项目并完成首次增量同步。
func newProject(t *testing.T, files map[string]string) projectEnv {
	t.Helper()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	for rel, body := range files {
		writeRepoFile(t, repo, rel, body)
	}
	dataDir := t.TempDir()
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reg.Close() })
	p, err := reg.RegisterProject(repo)
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.OpenProjectStore(dataDir, p.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	if _, err := syncProject(t, store, repo); err != nil {
		t.Fatal(err)
	}
	return projectEnv{repo: repo, store: store, id: p.ProjectID}
}

func writeRepoFile(t *testing.T, repo, rel, body string) {
	t.Helper()
	full := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func syncProject(t *testing.T, store *storage.Store, repo string) (incremental.Result, error) {
	t.Helper()
	entries, err := scanner.New(scanner.Options{}).Scan(repo)
	if err != nil {
		return incremental.Result{}, err
	}
	return incremental.Sync(store, repo, entries)
}

// ask 走生产 kb_context 同款路径：上下文引擎 + 真实项目存储。
func ask(t *testing.T, store *storage.Store, query string, relations bool) ctxeng.Response {
	t.Helper()
	e := ctxeng.New(store, ctxeng.DefaultOptions())
	resp, err := e.Build(context.Background(), ctxeng.Request{Query: query, IncludeRelations: relations})
	if err != nil {
		t.Fatalf("构建上下文失败 %q: %v", query, err)
	}
	return resp
}

func pathsOf(resp ctxeng.Response) []string {
	out := make([]string, 0, len(resp.Knowledge))
	for _, k := range resp.Knowledge {
		out = append(out, k.Path)
	}
	return out
}

