// hook_template_test 覆盖全局模板钩子的安装、幂等、状态、卸载与新建仓库自动继承。
package cmd

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// isolateGitHome 同时改写 HOME 与 USERPROFILE，避免 Windows 测试写入真实用户模板目录。
func isolateGitHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	return home
}

func writeHookConfig(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "config.yaml")
	writePrivateConfig(t, path, "data_dir: "+filepath.Join(dir, "data")+"\nlog_level: info\n")
	return path
}

func TestHookTemplateInstallAndStatus(t *testing.T) {
	home := isolateGitHome(t)
	cfg := writeHookConfig(t, t.TempDir())
	var out, errOut bytes.Buffer
	if err := runHook([]string{"install", "-template", "-config", cfg}, &out, &errOut); err != nil {
		t.Fatalf("安装模板钩子失败: %v", err)
	}
	tpl := filepath.Join(home, ".git-template", "hooks", "post-commit")
	data, err := os.ReadFile(tpl)
	if err != nil || !strings.Contains(string(data), hookMarkBegin) || !strings.Contains(string(data), ".git/repo-wiki/hook.log") {
		t.Fatalf("模板钩子内容不完整: %v %s", err, data)
	}
	if err := runHook([]string{"install", "-template", "-config", cfg}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	again, _ := os.ReadFile(tpl)
	if strings.Count(string(again), hookMarkBegin) != 1 {
		t.Fatalf("重复安装不应叠加: %s", again)
	}
	out.Reset()
	if err := runHook([]string{"status", "-template"}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "✓ 模板 post-commit") || !strings.Contains(out.String(), "init.templateDir") {
		t.Fatalf("状态应显示模板与全局配置: %s", out.String())
	}
}

func TestHookTemplateNewRepoInherits(t *testing.T) {
	isolateGitHome(t)
	cfg := writeHookConfig(t, t.TempDir())
	var out, errOut bytes.Buffer
	if err := runHook([]string{"install", "-template", "-config", cfg}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(t.TempDir(), "new-repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	if o, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("初始化测试仓库失败: %v %s", err, o)
	}
	hook, err := os.ReadFile(filepath.Join(repo, ".git", "hooks", "post-commit"))
	if err != nil || !strings.Contains(string(hook), hookMarkBegin) {
		t.Fatalf("新建仓库应自动带钩子: %v %s", err, hook)
	}
	info, err := os.Stat(filepath.Join(repo, ".git", "hooks", "post-commit"))
	if err != nil {
		t.Fatalf("继承的钩子应存在: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o100 == 0 {
		t.Fatalf("继承的钩子应可执行: %v", info)
	}
}

func TestHookTemplateUninstallKeepsUserContent(t *testing.T) {
	home := isolateGitHome(t)
	cfg := writeHookConfig(t, t.TempDir())
	var out, errOut bytes.Buffer
	if err := runHook([]string{"install", "-template", "-config", cfg}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	tpl := filepath.Join(home, ".git-template", "hooks", "post-commit")
	data, _ := os.ReadFile(tpl)
	keep := "#!/bin/sh\necho keep\n" + string(data)
	if err := os.WriteFile(tpl, []byte(keep), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := runHook([]string{"uninstall", "-template"}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(tpl)
	if !strings.Contains(string(after), "echo keep") || strings.Contains(string(after), hookMarkBegin) {
		t.Fatalf("卸载应保留用户内容: %s", after)
	}
	if err := exec.Command("git", "config", "--global", "--get", "init.templateDir").Run(); err == nil {
		t.Fatal("卸载后应清除本工具的 init.templateDir")
	}
}
