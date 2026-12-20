// env 用生产公开接口准备隔离项目：复制夹具、注册、扫描同步并写测试知识卡。
package quality

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"repo-wiki/internal/incremental"
	"repo-wiki/internal/scanner"
	"repo-wiki/internal/security"
	"repo-wiki/internal/storage"
)

// OpenEnv 按题目集准备项目：仓库先复制到临时目录再补 .git 标记，避免改动原数据。
func OpenEnv(root, retrievalDir string, qs QuestionSet) (*Env, error) {
	repo, err := prepareRepo(root, retrievalDir, qs)
	if err != nil {
		return nil, err
	}
	dataDir, err := os.MkdirTemp("", "rw-eval-data-*")
	if err != nil {
		_ = os.RemoveAll(repo)
		return nil, err
	}
	env, err := openProject(dataDir, repo, qs.Project, qs.Cards)
	if err != nil {
		_ = os.RemoveAll(repo)
		_ = os.RemoveAll(dataDir)
		return nil, err
	}
	// Windows 要求先关闭数据库句柄才能删除临时目录，清理栈按逆序执行。
	env.cleanups = append([]func(){func() { _ = os.RemoveAll(repo) }, func() { _ = os.RemoveAll(dataDir) }}, env.cleanups...)
	return env, nil
}

// openProject 在 dataDir 下注册并索引 repo，写知识卡后返回环境；调用方负责清理目录。
func openProject(dataDir, repo, key string, cards []CardSpec) (*Env, error) {
	env := &Env{Key: key, RepoRoot: repo, DataDir: dataDir}
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		return nil, err
	}
	env.Registry = reg
	env.cleanups = append(env.cleanups, func() { _ = reg.Close() })
	p, err := reg.RegisterProject(repo)
	if err != nil {
		env.Close()
		return nil, err
	}
	env.Project = p
	store, err := storage.OpenProjectStore(dataDir, p.ProjectID)
	if err != nil {
		env.Close()
		return nil, err
	}
	env.Store = store
	env.cleanups = append(env.cleanups, func() { _ = store.Close() })
	entries, err := scanner.New(scanner.Options{}).Scan(repo)
	if err != nil {
		env.Close()
		return nil, err
	}
	env.Files = len(entries)
	if _, err := incremental.Sync(store, repo, entries); err != nil {
		env.Close()
		return nil, err
	}
	for _, c := range cards {
		if err := writeCard(store, c); err != nil {
			env.Close()
			return nil, fmt.Errorf("项目 %s 写知识卡 %s 失败: %w", key, c.DocKey, err)
		}
		env.Cards++
	}
	docs, err := store.ListDocs()
	if err != nil {
		env.Close()
		return nil, err
	}
	env.Docs = len(docs)
	return env, nil
}

// prepareRepo 复制夹具或本仓库到临时目录并补 .git 标记，返回临时仓库路径。
func prepareRepo(root, retrievalDir string, qs QuestionSet) (string, error) {
	src := root
	skip := map[string]bool{}
	if qs.Source == "repo" {
		abs, err := filepath.Abs(root)
		if err != nil {
			return "", err
		}
		src = abs
		// 题目与评估报告本身含查询原文，排除以免自命中；其余源码与测试保留。
		skip = map[string]bool{
			".git": true, "bin": true, ".qoder": true, "test/retrieval": true,
			"docs/quality": true, "docs/verification": true,
		}
	} else {
		if qs.FixtureDir == "" {
			return "", fmt.Errorf("项目 %s 缺少 fixture_dir", qs.Project)
		}
		src = filepath.Join(retrievalDir, filepath.FromSlash(qs.FixtureDir))
	}
	dst, err := os.MkdirTemp("", "rw-eval-repo-*")
	if err != nil {
		return "", err
	}
	if err := copyTree(src, dst, skip); err != nil {
		_ = os.RemoveAll(dst)
		return "", err
	}
	if err := os.MkdirAll(filepath.Join(dst, ".git"), 0o700); err != nil {
		_ = os.RemoveAll(dst)
		return "", err
	}
	return dst, nil
}

// copyTree 只复制普通文件与目录，跳过 skip 中的相对路径及符号链接。
func copyTree(src, dst string, skip map[string]bool) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if skip[filepath.ToSlash(rel)] || strings.HasPrefix(d.Name(), ".tmp-") || d.Name() == ".repo-wiki-data" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o600)
	})
}

// NewRepoFromFiles 按相对路径写入临时仓库并补 .git 标记，供缺陷与增量探针使用。
func NewRepoFromFiles(files map[string]string) (string, error) {
	repo, err := os.MkdirTemp("", "rw-eval-probe-*")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o700); err != nil {
		_ = os.RemoveAll(repo)
		return "", err
	}
	for rel, body := range files {
		full, err := security.ResolveForWrite(repo, filepath.FromSlash(rel))
		if err != nil {
			_ = os.RemoveAll(repo)
			return "", fmt.Errorf("非法评测文件路径")
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			_ = os.RemoveAll(repo)
			return "", err
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			_ = os.RemoveAll(repo)
			return "", err
		}
	}
	return repo, nil
}

// OpenProbeEnv 用给定文件内容建立独立数据目录的探针项目。
func OpenProbeEnv(files map[string]string) (*Env, error) {
	repo, err := NewRepoFromFiles(files)
	if err != nil {
		return nil, err
	}
	dataDir, err := os.MkdirTemp("", "rw-eval-data-*")
	if err != nil {
		_ = os.RemoveAll(repo)
		return nil, err
	}
	env, err := openProject(dataDir, repo, "probe", nil)
	if err != nil {
		_ = os.RemoveAll(repo)
		_ = os.RemoveAll(dataDir)
		return nil, err
	}
	// Windows 要求先关闭数据库句柄才能删除临时目录，清理栈按逆序执行。
	env.cleanups = append([]func(){func() { _ = os.RemoveAll(repo) }, func() { _ = os.RemoveAll(dataDir) }}, env.cleanups...)
	return env, nil
}

// OpenProjectFiles 在指定数据目录中注册一个由 files 生成的新项目，数据目录由调用方清理。
func OpenProjectFiles(dataDir, key string, files map[string]string) (*Env, error) {
	repo, err := NewRepoFromFiles(files)
	if err != nil {
		return nil, err
	}
	env, err := openProject(dataDir, repo, key, nil)
	if err != nil {
		_ = os.RemoveAll(repo)
		return nil, err
	}
	env.cleanups = append(env.cleanups, func() { _ = os.RemoveAll(repo) })
	return env, nil
}
