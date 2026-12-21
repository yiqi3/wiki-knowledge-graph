// store_helpers_test 提供知识写入、检索、图谱与项目库内部记录查询辅助。
package isolation

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"repo-wiki/internal/lifecycle"
	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

func writeCard(t *testing.T, s *storage.Store, key, path, title, body string) {
	t.Helper()
	if err := writeCardErr(s, key, path, title, body); err != nil {
		t.Fatalf("写入知识失败: %v", err)
	}
}

// writeCardErr 供并发协程收集错误，不在子协程内调用 t.Fatal。
func writeCardErr(s *storage.Store, key, path, title, body string) error {
	out, err := lifecycle.WriteKnowledge(s, lifecycle.WriteInput{
		DocKey: key, Path: path, Kind: "card", Title: title, Body: body, Status: model.StatusPending,
	}, "")
	if err != nil {
		return err
	}
	if !out.Written {
		return errNotWritten
	}
	return nil
}

type staticErr string

func (e staticErr) Error() string { return string(e) }

const errNotWritten = staticErr("知识未写入")

func docKeys(t *testing.T, s *storage.Store) []string {
	t.Helper()
	docs, err := s.ListDocs()
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.Key)
	}
	return out
}

func docBodies(t *testing.T, s *storage.Store) map[string]string {
	t.Helper()
	docs, err := s.ListDocs()
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[string]string, len(docs))
	for _, d := range docs {
		out[d.Key] = d.Body
	}
	return out
}

func hitKeys(t *testing.T, s *storage.Store, tokens []string) []string {
	t.Helper()
	hits, err := s.SearchDocs(tokens, 20)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.Key)
	}
	return out
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func nodeNames(nodes []model.GraphNode) map[string]bool {
	out := make(map[string]bool, len(nodes))
	for _, n := range nodes {
		out[n.Name] = true
	}
	return out
}

func graphNames(t *testing.T, s *storage.Store) map[string]bool {
	t.Helper()
	nodes, err := s.ListGraphNodes()
	if err != nil {
		t.Fatal(err)
	}
	return nodeNames(nodes)
}

// openProjectDB 只读核对项目独立库内部记录，不替代被测接口。
func openProjectDB(t *testing.T, dataDir, projectID string) *sql.DB {
	t.Helper()
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatalf("打开注册表失败: %v", err)
	}
	p, err := reg.ResolveProject(projectID)
	reg.Close()
	if err != nil {
		t.Fatalf("解析项目失败: %v", err)
	}
	path := filepath.Join(storage.ProjectDataDir(p.RepoRoot), "project.db")
	if _, err := statFile(path); err != nil {
		t.Fatalf("项目独立库不存在: %v", err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("打开项目库失败: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func queryColumn(t *testing.T, db *sql.DB, query string, args ...any) []string {
	t.Helper()
	rows, err := db.Query(query, args...)
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}
