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
	"time"
)

// ensureRepoRoot 校验 repoRoot 正是 Git 仓库根；只接受根目录，输出路径才相对仓库根。
func ensureRepoRoot(repoRoot string) (string, error) {
	return ensureRootContext(context.Background(), repoRoot)
}

func ensureRootContext(ctx context.Context, repoRoot string) (string, error) {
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
	out, err := runGitContext(ctx, real, "rev-parse", "--show-toplevel")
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
	topInfo, err := os.Stat(top)
	if err != nil || !os.SameFile(info, topInfo) {
		return "", fmt.Errorf("%w: 需要传入仓库根目录", ErrNotGitRepo)
	}
	return real, nil
}

// runGit 只接受参数数组，不经过 shell；stderr 不进入错误信息，避免泄露绝对路径。
func runGit(dir string, args ...string) ([]byte, error) {
	return runGitContext(context.Background(), dir, args...)
}
func runGitContext(ctx context.Context, dir string, args ...string) ([]byte, error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
	}
	// dir 是仓库根；root 服务访问属主为 www 的仓库时，git 的归属校验会拒绝。
	// 显式信任当前仓库根，避免依赖服务进程的 HOME 或全局 safe.directory 配置。
	fullArgs := append([]string{"-c", "safe.directory=" + dir}, args...)
	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	cmd.WaitDelay = 2 * time.Second
	cmd.Dir = dir
	// 从 Git 钩子或 IDE 启动服务时，不能沿用父进程指定的工作树和暂存区。
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(key) {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_PREFIX":
			continue
		}
		cmd.Env = append(cmd.Env, entry)
	}
	cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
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
