// hook_template 实现 hook -template：借助 Git 全局模板目录让之后新建的仓库自动带钩子。
package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// templateDir 返回默认模板目录；测试可通过 HOME（Unix）或 USERPROFILE（Windows）改写。
func templateDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", errors.New("无法定位用户主目录")
	}
	return filepath.Join(home, ".git-template"), nil
}

func runHookTemplate(action string, c commonFlags, stdout io.Writer) error {
	dir, err := templateDir()
	if err != nil {
		return err
	}
	hooksDir := filepath.Join(dir, "hooks")
	switch action {
	case "install":
		bin, hookCfg, err := prepareHookTarget(c)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(hooksDir, 0o755); err != nil {
			return errors.New("创建模板钩子目录失败")
		}
		installed, err := installHooks(hooksDir, bin, hookCfg)
		if err != nil {
			return err
		}
		if err := setTemplateConfig(dir); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "已安装模板钩子：%s\n模板目录：%s\n已设置 git config --global init.templateDir；新建或克隆的仓库会自动带钩子，已有仓库仍需在仓库内执行 hook install。\n", strings.Join(installed, "、"), dir)
		return nil
	case "uninstall":
		removed, err := uninstallHooks(hooksDir)
		if err != nil {
			return err
		}
		if err := clearTemplateConfig(dir, stdout); err != nil {
			return err
		}
		if len(removed) == 0 {
			fmt.Fprintln(stdout, "模板目录没有本工具安装的钩子")
		} else {
			fmt.Fprintf(stdout, "已移除模板钩子：%s\n", strings.Join(removed, "、"))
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
			fmt.Fprintf(stdout, "%s 模板 %s\n", mark, s.name)
		}
		current, err := templateConfig()
		if err != nil {
			return err
		}
		if current == "" {
			fmt.Fprintln(stdout, "未设置 init.templateDir")
		} else if samePath(current, dir) {
			fmt.Fprintf(stdout, "init.templateDir = %s\n", current)
		} else {
			fmt.Fprintf(stdout, "init.templateDir = %s（不是本工具模板目录 %s）\n", current, dir)
		}
		return nil
	default:
		return errors.New("未知 hook 动作，只支持 install / uninstall / status")
	}
}

func setTemplateConfig(dir string) error {
	if err := exec.Command("git", "config", "--global", "init.templateDir", dir).Run(); err != nil {
		return errors.New("设置 git 全局模板目录失败，请确认已安装 Git")
	}
	return nil
}

// clearTemplateConfig 只撤销指向本工具模板目录的配置，不覆盖用户自己的模板。
func clearTemplateConfig(dir string, stdout io.Writer) error {
	current, err := templateConfig()
	if err != nil {
		return err
	}
	if current == "" || !samePath(current, dir) {
		return nil
	}
	if err := exec.Command("git", "config", "--global", "--unset", "init.templateDir").Run(); err != nil {
		return errors.New("清除 git 全局模板目录失败")
	}
	fmt.Fprintln(stdout, "已清除 git config --global init.templateDir")
	return nil
}

func templateConfig() (string, error) {
	out, err := exec.Command("git", "config", "--global", "--get", "init.templateDir").Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 {
			return "", nil
		}
		return "", errors.New("读取 git 全局配置失败")
	}
	return strings.TrimSpace(string(out)), nil
}

// samePath 按绝对路径比较，兼容末尾斜杠和 ~ 展开后的写法。
func samePath(a, b string) bool {
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	if errA == nil && errB == nil {
		return aa == bb
	}
	return a == b
}
