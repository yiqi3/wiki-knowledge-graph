// fixture_test 构造独立验收用的仓库、项目库与 Git 辅助，不引用其他验收包代码。
package identityaccept

import (
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"repo-wiki/internal/incremental"
	"repo-wiki/internal/lifecycle"
	"repo-wiki/internal/model"
	"repo-wiki/internal/scanner"
	"repo-wiki/internal/storage"
)

type projectEnv struct {
	id    string
	repo  string
	store *storage.Store
}

func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取文件失败 %s: %v", path, err)
	}
	return string(data)
}

// fakeRepo 用 .git 目录构造仓库，适合不需要真实 Git 命令的用例。
func fakeRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	for rel, body := range files {
		writeFile(t, dir, rel, body)
	}
	return dir
}

func registerProject(t *testing.T, dataDir, repo string) projectEnv {
	t.Helper()
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	p, err := reg.RegisterProject(repo)
	if err != nil {
		t.Fatalf("注册项目失败: %v", err)
	}
	store, err := storage.OpenProjectStore(dataDir, p.ProjectID)
	if err != nil {
		t.Fatalf("打开项目库失败: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return projectEnv{id: p.ProjectID, repo: p.RepoRoot, store: store}
}

func syncRepo(t *testing.T, p projectEnv) {
	t.Helper()
	entries, err := scanner.New(scanner.Options{}).Scan(p.repo)
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	if _, err := incremental.Sync(p.store, p.repo, entries); err != nil {
		t.Fatalf("同步失败: %v", err)
	}
}

func writeCard(t *testing.T, s *storage.Store, key, path, title, body string) {
	t.Helper()
	out, err := lifecycle.WriteKnowledge(s, lifecycle.WriteInput{
		DocKey: key, Path: path, Kind: "card", Title: title, Body: body, Status: model.StatusPending,
	}, "")
	if err != nil || !out.Written {
		t.Fatalf("写入知识失败: %v %+v", err, out)
	}
}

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

func rawDB(t *testing.T, dbPath string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+dbPath+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	return db
}

func queryRows(t *testing.T, dbPath, query string) [][]string {
	t.Helper()
	rows, err := rawDB(t, dbPath).Query(query)
	if err != nil {
		t.Fatalf("查询失败 %s: %v", query, err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	out := make([][]string, 0)
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		row := make([]string, len(cols))
		for i, v := range vals {
			switch x := v.(type) {
			case nil:
				row[i] = ""
			case []byte:
				row[i] = string(x)
			default:
				row[i] = fmt.Sprint(x)
			}
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

type gitRepo struct {
	t   *testing.T
	dir string
}

// isolateGit 隔离宿主 Git 配置，避免全局设置影响验收结果。
func isolateGit(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
}

func newGitRepo(t *testing.T, files map[string]string) *gitRepo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("环境缺少 git，跳过真实 Git 验收")
	}
	isolateGit(t)
	r := &gitRepo{t: t, dir: t.TempDir()}
	r.git("init", "-q")
	r.git("config", "user.name", "accept")
	r.git("config", "user.email", "accept@example.com")
	for rel, body := range files {
		writeFile(t, r.dir, rel, body)
	}
	r.commit("init")
	return r
}

func (r *gitRepo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v 失败: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *gitRepo) commit(msg string) {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "-q", "-m", msg)
}
