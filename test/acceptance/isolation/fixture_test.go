// fixture_test 为独立验收构造最小仓库、项目库与同步夹具，不依赖实现者 test/isolation 的代码。
package isolationaccept

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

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

// fakeRepo 用 .git 目录满足仓库根校验，适合不执行真实 Git 命令的隔离测试。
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

func syncProject(p projectEnv) (incremental.Result, error) {
	entries, err := scanner.New(scanner.Options{}).Scan(p.repo)
	if err != nil {
		return incremental.Result{}, err
	}
	return incremental.Sync(p.store, p.repo, entries)
}

func syncRepo(t *testing.T, p projectEnv) incremental.Result {
	t.Helper()
	res, err := syncProject(p)
	if err != nil {
		t.Fatalf("同步失败: %v", err)
	}
	return res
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

func nodeNames(nodes []model.GraphNode) map[string]bool {
	out := make(map[string]bool, len(nodes))
	for _, n := range nodes {
		out[n.Name] = true
	}
	return out
}

// runConcurrently 在统一发令后并发执行多个任务，收集错误避免在子协程里调用 t.Fatal。
func runConcurrently(t *testing.T, tasks ...func() error) {
	t.Helper()
	var wg sync.WaitGroup
	errs := make(chan error, len(tasks))
	start := make(chan struct{})
	for _, task := range tasks {
		wg.Add(1)
		go func(fn func() error) {
			defer wg.Done()
			<-start
			errs <- fn()
		}(task)
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("并发任务失败: %v", err)
		}
	}
}

type gitRepo struct {
	t   *testing.T
	dir string
}

// isolateGit 隔离宿主 Git 配置，避免用户全局设置影响测试结果。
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
		t.Skip("环境缺少 git，跳过真实 Git 测试")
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
