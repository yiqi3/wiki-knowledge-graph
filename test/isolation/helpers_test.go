// helpers_test 提供多仓库隔离测试的临时目录、最小仓库与真实 Git 仓库夹具。
package isolation

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"repo-wiki/internal/incremental"
	"repo-wiki/internal/scanner"
	"repo-wiki/internal/storage"
)

// fixture 持有一组独立临时数据目录与注册表，避免多个测试共享状态。
type fixture struct {
	t       *testing.T
	dataDir string
	reg     *storage.Registry
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dataDir := t.TempDir()
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatalf("打开注册表失败: %v", err)
	}
	t.Cleanup(func() { reg.Close() })
	return &fixture{t: t, dataDir: dataDir, reg: reg}
}

func (f *fixture) register(repo string) storage.Project {
	f.t.Helper()
	p, err := f.reg.RegisterProject(repo)
	if err != nil {
		f.t.Fatalf("注册项目失败: %v", err)
	}
	return p
}

func (f *fixture) openStore(projectID string) *storage.Store {
	f.t.Helper()
	s, err := storage.OpenProjectStore(f.dataDir, projectID)
	if err != nil {
		f.t.Fatalf("打开项目库失败: %v", err)
	}
	f.t.Cleanup(func() { s.Close() })
	return s
}

// newRepoDir 创建带 .git 目录的最小仓库夹具，不依赖 git 命令。
func newRepoDir(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func writeFile(t *testing.T, repo, rel, content string) {
	t.Helper()
	full := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// syncProject 扫描并增量同步一个仓库；返回错误供并发场景收集。
func syncProject(store *storage.Store, repo string) (incremental.Result, error) {
	entries, err := scanner.New(scanner.Options{}).Scan(repo)
	if err != nil {
		return incremental.Result{}, err
	}
	return incremental.Sync(store, repo, entries)
}

func scanProject(t *testing.T, store *storage.Store, repo string) incremental.Result {
	t.Helper()
	res, err := syncProject(store, repo)
	if err != nil {
		t.Fatalf("同步失败: %v", err)
	}
	return res
}

// statFile 只检查普通文件是否存在，便于断言项目库与元数据文件。
func statFile(path string) (os.FileInfo, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, os.ErrNotExist
	}
	return info, nil
}

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("环境缺少 git，跳过")
	}
}

// isolateGitEnv 隔离宿主 Git 配置，避免全局设置影响测试结果。
func isolateGitEnv(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
}

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v 失败: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func gitCommitAll(t *testing.T, dir, msg string) {
	t.Helper()
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", msg)
}

// newGitRepo 创建带一次初始提交的真实 Git 仓库，供变更检测与 Worktree 测试使用。
func newGitRepo(t *testing.T, name string) string {
	t.Helper()
	requireGit(t)
	isolateGitEnv(t)
	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "init", "-q")
	gitRun(t, dir, "config", "user.name", "iso-test")
	gitRun(t, dir, "config", "user.email", "iso@example.com")
	writeFile(t, dir, "main.go", "package main\n\nfunc Main() {}\n")
	gitCommitAll(t, dir, "init")
	return dir
}

// runConcurrently 在统一发令后并发执行任务，全部结束后再统一报告错误。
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
