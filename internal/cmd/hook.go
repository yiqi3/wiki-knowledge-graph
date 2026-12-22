// hook 实现 hook 子命令：把提交/合并后的增量同步挂到 Git 钩子上。
package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"repo-wiki/internal/config"
	"repo-wiki/internal/security"
)

const (
	hookMarkBegin = "# >>> repo-wiki auto-sync (由 repo-wiki hook install 管理，勿手改) >>>"
	hookMarkEnd   = "# <<< repo-wiki auto-sync <<<"
)

var managedHooks = []string{"post-commit", "post-merge"}

// runHook 安装/卸载/查看 Git 钩子；钩子只做增量 sync，失败不影响 git。
func runHook(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("用法: repo-wiki hook install|uninstall|status [-repo 仓库根] [-config 配置] [-template]")
	}
	action := args[0]
	fs := newFlagSet("hook", stderr)
	var c commonFlags
	addCommonFlags(fs, &c)
	template := fs.Bool("template", false, "管理全局 Git 模板目录，新建仓库自动带钩子")
	if err := parseFlags(fs, args[1:]); err != nil {
		return err
	}
	if *template {
		return runHookTemplate(action, c, stdout)
	}
	repo := c.repo
	if repo == "" {
		repo = "."
	}
	layout, err := security.InspectRepoRoot(repo)
	if err != nil {
		return errors.New("不是 Git 仓库根目录")
	}
	hooksDir := filepath.Join(layout.CommonDir, "hooks")
	switch action {
	case "install":
		bin, hookCfg, err := prepareHookTarget(c)
		if err != nil {
			return err
		}
		installed, err := installHooks(hooksDir, bin, hookCfg)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "已安装 Git 钩子：%s\n", strings.Join(installed, "、"))
		return nil
	case "uninstall":
		removed, err := uninstallHooks(hooksDir)
		if err != nil {
			return err
		}
		if len(removed) == 0 {
			fmt.Fprintln(stdout, "没有本工具安装的钩子")
		} else {
			fmt.Fprintf(stdout, "已移除：%s\n", strings.Join(removed, "、"))
		}
		return nil
	case "status":
		states, err := hookStatus(hooksDir)
		if err != nil {
			return err
		}
		for _, s := range states {
			mark := "✗"
			if s.installed {
				mark = "✓"
			}
			fmt.Fprintf(stdout, "%s %s\n", mark, s.name)
		}
		return nil
	default:
		return errors.New("未知 hook 动作，只支持 install / uninstall / status")
	}
}

// prepareHookTarget 生成钩子配置并把程序路径固定为绝对路径，换目录运行也能找到数据目录。
func prepareHookTarget(c commonFlags) (bin, hookCfg string, err error) {
	cfg, err := c.load()
	if err != nil {
		return "", "", err
	}
	dataDir, err := filepath.Abs(cfg.DataDir)
	if err != nil {
		return "", "", errors.New("数据目录不可用")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return "", "", errors.New("创建数据目录失败")
	}
	hookCfg = filepath.Join(dataDir, "hook-config.yaml")
	body, err := hookConfigYAML(cfg, dataDir)
	if err != nil {
		return "", "", errors.New("生成钩子配置失败")
	}
	if err := os.WriteFile(hookCfg, body, 0o600); err != nil {
		return "", "", errors.New("写入钩子配置失败")
	}
	bin, err = os.Executable()
	if err != nil {
		return "", "", errors.New("无法定位程序路径")
	}
	bin, err = filepath.Abs(bin)
	if err != nil {
		return "", "", errors.New("无法定位程序路径")
	}
	debugf("钩子目标：程序=%s 配置=%s 数据目录=%s", bin, hookCfg, dataDir)
	return bin, hookCfg, nil
}

// hookConfigYAML 用默认值补全必填项，数据目录固定为绝对路径，且不含令牌。
func hookConfigYAML(cfg config.Config, dataDir string) ([]byte, error) {
	out := config.Default()
	out.DataDir = dataDir
	out.Scan = cfg.Scan
	return yaml.Marshal(out)
}

// hookBlock 生成受管钩子片段：完整输出追加到仓库 .git/repo-wiki/hook.log，失败只打印一行。
func hookBlock(bin, cfg string) string {
	lines := []string{
		hookMarkBegin,
		"# 提交/合并后按 Git 变更增量同步知识库，失败不影响 git 操作",
		"REPO_ROOT=$(git rev-parse --show-toplevel 2>/dev/null) || exit 0",
		"GIT_COMMON_DIR=$(git rev-parse --git-common-dir 2>/dev/null) || exit 0",
		"if [ ! -d \"$GIT_COMMON_DIR\" ]; then GIT_COMMON_DIR=\"$REPO_ROOT/$GIT_COMMON_DIR\"; fi",
		"LOG_FILE=\"$GIT_COMMON_DIR/repo-wiki/hook.log\"",
		"if [ -x " + shellQuote(bin) + " ]; then",
		"  mkdir -p \"$GIT_COMMON_DIR/repo-wiki\" 2>/dev/null",
		"  { echo \"=== $(date '+%Y-%m-%d %H:%M:%S' 2>/dev/null) repo-wiki sync: $REPO_ROOT\"; " +
			"" + shellQuote(bin) + " sync -repo \"$REPO_ROOT\" -config " + shellQuote(cfg) + " -debug; } >> \"$LOG_FILE\" 2>&1 || echo \"[repo-wiki] 增量同步失败（不影响提交，详情见仓库 .git/repo-wiki/hook.log）\" >&2",
		"fi",
		"exit 0",
		hookMarkEnd,
	}
	return strings.Join(lines, "\n")
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func stripHookBlock(content string) string {
	i := strings.Index(content, hookMarkBegin)
	if i < 0 {
		return content
	}
	j := strings.Index(content[i:], hookMarkEnd)
	if j < 0 {
		return content
	}
	return content[:i] + content[i+j+len(hookMarkEnd):]
}

func installHooks(hooksDir, bin, cfg string) ([]string, error) {
	if err := os.MkdirAll(hooksDir, 0o755); err != nil {
		return nil, errors.New("创建钩子目录失败")
	}
	block := hookBlock(bin, cfg)
	installed := make([]string, 0, len(managedHooks))
	for _, name := range managedHooks {
		path := filepath.Join(hooksDir, name)
		existing, err := os.ReadFile(path)
		base := string(existing)
		if err != nil {
			base = "#!/bin/sh\n"
		}
		base = strings.TrimRight(stripHookBlock(base), " \t\r\n")
		if !strings.HasPrefix(base, "#!") {
			base = "#!/bin/sh\n" + strings.TrimLeft(base, " \t\r\n")
		}
		next := base + "\n" + block + "\n"
		if err := os.WriteFile(path, []byte(next), 0o755); err != nil {
			return nil, errors.New("写入 Git 钩子失败")
		}
		if err := os.Chmod(path, 0o755); err != nil {
			return nil, errors.New("设置钩子权限失败")
		}
		installed = append(installed, name)
	}
	return installed, nil
}

func uninstallHooks(hooksDir string) ([]string, error) {
	removed := make([]string, 0, len(managedHooks))
	for _, name := range managedHooks {
		path := filepath.Join(hooksDir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		content := string(data)
		if !strings.Contains(content, hookMarkBegin) {
			continue
		}
		next := strings.TrimRight(stripHookBlock(content), " \t\r\n")
		if next == "" || next == "#!/bin/sh" || next == "#!/bin/sh\n" {
			if err := os.Remove(path); err != nil {
				return removed, errors.New("删除 Git 钩子失败")
			}
		} else {
			if err := os.WriteFile(path, []byte(next+"\n"), 0o755); err != nil {
				return removed, errors.New("更新 Git 钩子失败")
			}
			if err := os.Chmod(path, 0o755); err != nil {
				return removed, errors.New("设置钩子权限失败")
			}
		}
		removed = append(removed, name)
	}
	return removed, nil
}

type hookState struct {
	name      string
	installed bool
}

func hookStatus(hooksDir string) ([]hookState, error) {
	states := make([]hookState, 0, len(managedHooks))
	for _, name := range managedHooks {
		data, err := os.ReadFile(filepath.Join(hooksDir, name))
		on := err == nil && strings.Contains(string(data), hookMarkBegin)
		states = append(states, hookState{name: name, installed: on})
	}
	return states, nil
}
