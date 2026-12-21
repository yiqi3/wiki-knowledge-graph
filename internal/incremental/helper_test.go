// helper_test 提供增量同步测试的仓库与存储环境。
package incremental

import (
	"os"
	"path/filepath"
	"testing"

	"repo-wiki/internal/model"
	"repo-wiki/internal/scanner"
	"repo-wiki/internal/storage"
)

func newEnv(t *testing.T) (string, *storage.Store) {
	t.Helper()
	repo, store, _, _, _ := newEnvWithDB(t)
	return repo, store
}

func newEnvWithDB(t *testing.T) (string, *storage.Store, string, string, string) {
	t.Helper()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o700); err != nil {
		t.Fatal(err)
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
	return repo, store, filepath.Join(storage.ProjectDataDir(repo), "project.db"), dataDir, p.ProjectID
}

func writeSource(t *testing.T, repo, rel, body string) {
	t.Helper()
	full := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func scanEntries(t *testing.T, repo string) []model.FileEntry {
	t.Helper()
	entries, err := scanner.New(scanner.Options{}).Scan(repo)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func mustSync(t *testing.T, store *storage.Store, repo string) (Result, []model.FileEntry) {
	t.Helper()
	entries := scanEntries(t, repo)
	res, err := Sync(store, repo, entries)
	if err != nil {
		t.Fatalf("同步失败: %v", err)
	}
	return res, entries
}

func nodeByPath(store *storage.Store, path string) []model.GraphNode {
	nodes, err := store.ListGraphNodes()
	if err != nil {
		return nil
	}
	out := make([]model.GraphNode, 0)
	for _, n := range nodes {
		if n.Path == path {
			out = append(out, n)
		}
	}
	return out
}

func hasSymbol(nodes []model.GraphNode, name string) bool {
	for _, n := range nodes {
		if n.Kind == "symbol" && n.Name == name {
			return true
		}
	}
	return false
}

func hasEdge(edges []model.GraphEdge, src, dst, rel string) bool {
	for _, e := range edges {
		if e.Src == src && e.Dst == dst && e.RelType == rel {
			return true
		}
	}
	return false
}

func symbolID(nodes []model.GraphNode, name string) string {
	for _, n := range nodes {
		if n.Kind == "symbol" && n.Name == name {
			return n.ID
		}
	}
	return ""
}

func docKeys(store *storage.Store) map[string]string {
	docs, err := store.ListDocs()
	if err != nil {
		return nil
	}
	out := make(map[string]string, len(docs))
	for _, d := range docs {
		out[d.Key] = d.Body
	}
	return out
}
