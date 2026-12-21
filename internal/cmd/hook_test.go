// hook_test 覆盖 Git 钩子的安装、幂等、卸载与状态。
package cmd

import (
	"bytes"
	"os"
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
