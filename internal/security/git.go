// git 识别仓库根与 Worktree，并定位共享的 git 公共元数据目录。
package security

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const maxGitFileBytes = 4096

var errNotRepoRoot = errors.New("不是 Git 仓库根目录")

// GitLayout 描述仓库根的 Git 元数据位置；Worktree 共享主仓库的公共目录。
type GitLayout struct {
	CommonDir  string
	GitDir     string
	IsWorktree bool
}

// InspectRepoRoot 校验 dir 是 Git 仓库根（含 Worktree），并返回其 Git 布局。
func InspectRepoRoot(dir string) (GitLayout, error) {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return GitLayout{}, errNotRepoRoot
	}
	real, err = filepath.Abs(real)
	if err != nil {
		return GitLayout{}, errNotRepoRoot
	}
	info, err := os.Stat(real)
	if err != nil || !info.IsDir() {
		return GitLayout{}, errNotRepoRoot
	}
	gitPath := filepath.Join(real, ".git")
	// .git 本身是符号链接时无法保证元数据位于仓库内，直接拒绝。
	info, err = os.Lstat(gitPath)
	if err != nil {
		return GitLayout{}, errNotRepoRoot
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return GitLayout{}, errNotRepoRoot
	}
	if info.IsDir() {
		common, err := filepath.EvalSymlinks(gitPath)
		if err != nil {
			return GitLayout{}, errNotRepoRoot
		}
		return GitLayout{CommonDir: common}, nil
	}
	if !info.Mode().IsRegular() {
		return GitLayout{}, errNotRepoRoot
	}
	layout, ok := inspectGitFile(real, gitPath)
	if !ok {
		return GitLayout{}, errNotRepoRoot
	}
	return layout, nil
}

// inspectGitFile 解析 .git 文件并验证目标元数据目录，兼容 Worktree 与子模块。
func inspectGitFile(repoDir, gitPath string) (GitLayout, bool) {
	data, err := os.ReadFile(gitPath)
	if err != nil || len(data) > maxGitFileBytes {
		return GitLayout{}, false
	}
	target, ok := parseGitDirContent(string(data))
	if !ok {
		return GitLayout{}, false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(repoDir, target)
	}
	target, err = filepath.EvalSymlinks(target)
	if err != nil {
		return GitLayout{}, false
	}
	if !hasRegularFile(filepath.Join(target, "HEAD")) {
		return GitLayout{}, false
	}
	if hasRegularFile(filepath.Join(target, "commondir")) {
		// linked worktree 必须回链到本工作区 .git，且公共目录含完整对象元数据。
		if !backlinkMatches(target, gitPath) {
			return GitLayout{}, false
		}
		common, ok := resolveCommonDir(target)
		if !ok || !hasGitObjects(common) {
			return GitLayout{}, false
		}
		return GitLayout{CommonDir: common, GitDir: target, IsWorktree: true}, true
	}
	// 独立 gitdir（子模块或 separate-git-dir）必须有配置与对象目录。
	if !hasRegularFile(filepath.Join(target, "config")) || !isDir(filepath.Join(target, "objects")) {
		return GitLayout{}, false
	}
	// 拒绝子目录用 .git 文件指向父级 .git 的伪装仓库根，以及指向其他仓库 .git 的写法。
	if filepath.Base(target) == ".git" {
		return GitLayout{}, false
	}
	return GitLayout{CommonDir: target}, true
}

func parseGitDirContent(content string) (string, bool) {
	text := strings.TrimSpace(content)
	if !strings.HasPrefix(text, "gitdir:") {
		return "", false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(text, "gitdir:"))
	if rest == "" || strings.ContainsRune(rest, 0) || strings.ContainsAny(rest, "\r\n") {
		return "", false
	}
	return rest, true
}

func resolveCommonDir(gitDir string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(gitDir, "commondir"))
	if err != nil || len(data) > maxGitFileBytes {
		return "", false
	}
	rel := strings.TrimSpace(string(data))
	if rel == "" || strings.ContainsRune(rel, 0) || strings.ContainsAny(rel, "\r\n") {
		return "", false
	}
	if !filepath.IsAbs(rel) {
		rel = filepath.Join(gitDir, rel)
	}
	common, err := filepath.EvalSymlinks(rel)
	if err != nil || !isDir(common) {
		return "", false
	}
	return common, true
}

func backlinkMatches(gitDir, gitFilePath string) bool {
	data, err := os.ReadFile(filepath.Join(gitDir, "gitdir"))
	if err != nil || len(data) > maxGitFileBytes {
		return false
	}
	back := strings.TrimSpace(string(data))
	if back == "" || strings.ContainsRune(back, 0) || strings.ContainsAny(back, "\r\n") {
		return false
	}
	if !filepath.IsAbs(back) {
		back = filepath.Join(gitDir, back)
	}
	want, err := filepath.EvalSymlinks(gitFilePath)
	if err != nil {
		return false
	}
	got, err := filepath.EvalSymlinks(back)
	if err != nil {
		return false
	}
	return got == want
}

func hasGitObjects(gitDir string) bool {
	return hasRegularFile(filepath.Join(gitDir, "HEAD")) && isDir(filepath.Join(gitDir, "objects"))
}

func hasRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
