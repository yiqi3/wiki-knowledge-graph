package gitdiff

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ensureRepoRoot 校验 repoRoot 正是 Git 仓库根；只接受根目录，输出路径才相对仓库根。
func ensureRepoRoot(repoRoot string) (string, error) {
	if strings.TrimSpace(repoRoot) == "" {
		return "", errors.New("仓库根目录不能为空")
	}
	abs, err := filepath.Abs(repoRoot)
	if err != nil {
		return "", errors.New("仓库根目录无效")
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return "", errors.New("仓库根目录不存在或不可访问")
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", errors.New("仓库根目录不可解析")
	}
	out, err := runGit(real, "rev-parse", "--show-toplevel")
	if err != nil {
		if errors.Is(err, ErrGitUnavailable) {
			return "", err
		}
		return "", ErrNotGitRepo
	}
	top, err := filepath.EvalSymlinks(strings.TrimRight(string(out), "\r\n"))
	if err != nil {
		return "", ErrNotGitRepo
	}
	if filepath.Clean(top) != filepath.Clean(real) {
		return "", fmt.Errorf("%w: 需要传入仓库根目录", ErrNotGitRepo)
	}
	return real, nil
}

// runGit 只接受参数数组，不经过 shell；stderr 不进入错误信息，避免泄露绝对路径。
func runGit(dir string, args ...string) ([]byte, error) {
	return runGitContext(context.Background(), dir, args...)
}
func runGitContext(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, ErrGitUnavailable
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			name := ""
			if len(args) > 0 {
				name = args[0]
			}
			return nil, fmt.Errorf("git %s 失败（退出码 %d）", name, exitErr.ExitCode())
		}
		return nil, ErrGitUnavailable
	}
	return stdout.Bytes(), nil
}
