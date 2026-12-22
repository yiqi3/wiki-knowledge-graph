// hook_test 覆盖 Git 钩子的安装、幂等、卸载与状态。
package cmd

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func makeHookRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitDir := filepath.Join(dir, ".git")
	if err := os.MkdirAll(filepath.Join(gitDir, "objects"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func readHook(t *testing.T, repo, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repo, ".git", "hooks", name))
	if err != nil {
		t.Fatalf("读取钩子失败: %v", err)
	}
	return string(data)
}

func TestHookInstallIdempotentAndStatus(t *testing.T) {
	repo := makeHookRepo(t)
	var out, errOut bytes.Buffer
	if err := runHook([]string{"install", "-repo", repo}, &out, &errOut); err != nil {
		t.Fatalf("安装钩子失败: %v", err)
	}
	first := readHook(t, repo, "post-commit")
	if !strings.Contains(first, hookMarkBegin) || !strings.Contains(first, " sync ") {
		t.Fatalf("钩子内容缺失: %s", first)
	}
	if err := runHook([]string{"install", "-repo", repo}, &out, &errOut); err != nil {
		t.Fatalf("重复安装失败: %v", err)
	}
	second := readHook(t, repo, "post-commit")
	if strings.Count(second, hookMarkBegin) != 1 {
		t.Fatalf("重复安装不应叠加: %s", second)
	}
	out.Reset()
	if err := runHook([]string{"status", "-repo", repo}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "✓ post-commit") || !strings.Contains(out.String(), "✓ post-merge") {
		t.Fatalf("状态应显示已安装: %s", out.String())
	}
}

func TestHookUninstallRestoresOriginal(t *testing.T) {
	repo := makeHookRepo(t)
	hooksDir := filepath.Join(repo, ".git", "hooks")
	if err := os.MkdirAll(hooksDir, 0o755); err != nil {
		t.Fatal(err)
	}
	existing := "#!/bin/sh\necho keep\n"
	if err := os.WriteFile(filepath.Join(hooksDir, "post-commit"), []byte(existing), 0o755); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if err := runHook([]string{"install", "-repo", repo}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if err := runHook([]string{"uninstall", "-repo", repo}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	after := readHook(t, repo, "post-commit")
	if !strings.Contains(after, "echo keep") || strings.Contains(after, hookMarkBegin) {
		t.Fatalf("卸载应保留原有内容: %s", after)
	}
	if _, err := os.Stat(filepath.Join(hooksDir, "post-merge")); !os.IsNotExist(err) {
		t.Fatalf("仅含受管段落的钩子应被删除: %v", err)
	}
}

func TestHookRejectsNonRepo(t *testing.T) {
	var out, errOut bytes.Buffer
	if err := runHook([]string{"status", "-repo", t.TempDir()}, &out, &errOut); err == nil {
		t.Fatal("非 Git 仓库应报错")
	}
	if err := runHook([]string{"bogus"}, &out, &errOut); err == nil {
		t.Fatal("未知动作应报错")
	}
}

func TestHookBlockFailureKeepsCommitAndLogs(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	if o, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("初始化测试仓库失败: %v %s", err, o)
	}
	hooksDir := filepath.Join(repo, ".git", "hooks")
	cfg := filepath.Join(t.TempDir(), "hook-config.yaml")
	logFile := filepath.Join(repo, ".git", "repo-wiki", "hook.log")
	fake := filepath.Join(t.TempDir(), "repo-wiki")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\necho 同步失败详情 >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	block := hookBlock(fake, cfg)
	if !strings.Contains(block, "-debug") || !strings.Contains(block, ".git/repo-wiki/hook.log") {
		t.Fatalf("钩子应记录调试日志: %s", block)
	}
	if err := os.MkdirAll(hooksDir, 0o755); err != nil {
		t.Fatal(err)
	}
	hookPath := filepath.Join(hooksDir, "post-commit")
	script := "#!/bin/sh\ncd " + shellQuote(repo) + "\n" + block + "\n"
	if err := os.WriteFile(hookPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	// 由 Git 调用钩子，避免 Windows 上依赖 PATH 中存在 sh。
	cmd := exec.Command("git", "-C", repo, "hook", "run", "post-commit")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("同步失败不应影响提交退出码: %v", err)
	}
	if lines := strings.Split(strings.TrimSpace(stderr.String()), "\n"); len(lines) != 1 || !strings.Contains(lines[0], "增量同步失败") {
		t.Fatalf("失败只应打印一行提示: %q", stderr.String())
	}
	logged, err := os.ReadFile(logFile)
	if err != nil || !strings.Contains(string(logged), "同步失败详情") {
		t.Fatalf("日志应保存失败详情: %v %s", err, logged)
	}
}
