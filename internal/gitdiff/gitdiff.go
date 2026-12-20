// Package gitdiff 用 git CLI 获取仓库的工作区改动、提交间差异与 HEAD 提交号。
package gitdiff

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"repo-wiki/internal/model"
)

// Change.Status 的取值，供调用方避免手写字符串。
const (
	StatusModified = "modified"
	StatusAdded    = "added"
	StatusDeleted  = "deleted"
	StatusRenamed  = "renamed"
)

// 对外可判定的错误；错误信息不携带仓库绝对路径。
var (
	ErrNotGitRepo      = errors.New("不是 Git 仓库")
	ErrNoCommits       = errors.New("仓库还没有任何提交")
	ErrEmptyBase       = errors.New("base 不能为空")
	ErrEmptyTarget     = errors.New("target 不能为空")
	ErrInvalidRevision = errors.New("修订版本格式非法")
	ErrGitUnavailable  = errors.New("无法执行 git 命令")
)

var headHashPattern = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

// WorkingChanges 返回未提交改动，覆盖已暂存、未暂存与未跟踪文件。
// 同一路径同时有暂存和未暂存改动时返回多条，由 Staged 区分；重命名带 OldPath。
func WorkingChanges(repoRoot string) ([]model.Change, error) {
	return WorkingChangesContext(context.Background(), repoRoot)
}

func WorkingChangesContext(ctx context.Context, repoRoot string) ([]model.Change, error) {
	root, err := ensureRootContext(ctx, repoRoot)
	if err != nil {
		return nil, err
	}
	out, err := runGitContext(ctx, root, "status", "--porcelain=v1", "-z", "--find-renames", "--untracked-files=all")
	if err != nil {
		return nil, fmt.Errorf("读取工作区改动失败: %w", err)
	}
	changes, err := parsePorcelainStatus(out)
	if err != nil {
		return nil, err
	}
	sortChanges(changes)
	return changes, nil
}

// Since 返回 base 与 target 两个提交之间的差异；base、target 为空或格式非法时报错。
func Since(repoRoot, base, target string) ([]model.Change, error) {
	return SinceContext(context.Background(), repoRoot, base, target)
}

func SinceContext(ctx context.Context, repoRoot, base, target string) ([]model.Change, error) {
	if strings.TrimSpace(base) == "" {
		return nil, ErrEmptyBase
	}
	if strings.TrimSpace(target) == "" {
		return nil, ErrEmptyTarget
	}
	if err := checkRevision(base); err != nil {
		return nil, err
	}
	if err := checkRevision(target); err != nil {
		return nil, err
	}
	root, err := ensureRootContext(ctx, repoRoot)
	if err != nil {
		return nil, err
	}
	out, err := runGitContext(ctx, root, "diff", "--name-status", "-z", "--find-renames", "--no-ext-diff", base, target, "--")
	if err != nil {
		return nil, fmt.Errorf("读取提交间差异失败: %w", err)
	}
	changes, err := parseNameStatus(out)
	if err != nil {
		return nil, err
	}
	sortChanges(changes)
	return changes, nil
}

// HeadCommit 返回 HEAD 指向的提交哈希；空仓库返回 ErrNoCommits。
func HeadCommit(repoRoot string) (string, error) {
	root, err := ensureRepoRoot(repoRoot)
	if err != nil {
		return "", err
	}
	out, err := runGit(root, "rev-parse", "--verify", "HEAD")
	if err != nil {
		if errors.Is(err, ErrGitUnavailable) {
			return "", err
		}
		return "", ErrNoCommits
	}
	hash := strings.TrimSpace(string(out))
	if !headHashPattern.MatchString(hash) {
		return "", errors.New("解析 HEAD 提交哈希失败")
	}
	return hash, nil
}

// checkRevision 拒绝以 - 开头或含控制字符的修订版本，避免被 git 当成选项。
func checkRevision(rev string) error {
	if strings.HasPrefix(rev, "-") || strings.ContainsAny(rev, "\x00\n\r") {
		return ErrInvalidRevision
	}
	return nil
}
