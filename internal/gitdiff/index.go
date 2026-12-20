package gitdiff

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
)

// Index 以工作区路径为键。只有干净的普通文件才带可复用的 Git 对象标识。
// 未跟踪文件沿用扫描器过滤规则，避免 .gitignore 变化使增量与重建结果不同。
func Index(ctx context.Context, root string) (map[string]string, error) {
	real, err := ensureRootContext(ctx, root)
	if err != nil {
		return nil, err
	}
	out, err := runGitContext(ctx, real, "ls-files", "-z", "-t", "-v", "--stage", "--cached", "--modified", "--others", "--full-name")
	if err != nil {
		return nil, err
	}
	paths := map[string]string{}
	for _, row := range bytes.Split(out, []byte{0}) {
		if len(row) == 0 {
			continue
		}
		if len(row) < 3 || row[1] != ' ' {
			return nil, ErrNotGitRepo
		}
		name := string(row[2:])
		oid := ""
		if row[0] != '?' {
			meta, path, ok := strings.Cut(name, "\t")
			fields := strings.Fields(meta)
			if !ok || len(fields) != 3 || fields[0] == "160000" {
				return nil, ErrNotGitRepo
			}
			name = path
			if row[0] == 'H' && fields[2] == "0" && strings.HasPrefix(fields[0], "100") {
				oid = fields[1]
			}
		}
		if !filepath.IsLocal(name) || strings.HasSuffix(name, "/") {
			return nil, ErrNotGitRepo
		}
		// 同一路径同时有暂存记录与工作区变更时，必须重新读取。
		if _, exists := paths[name]; exists {
			oid = ""
		}
		paths[name] = oid
	}
	return paths, nil
}
