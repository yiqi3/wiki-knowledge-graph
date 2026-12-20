package storage

import (
	"encoding/json"
	"errors"
	"path"
	"strings"

	"repo-wiki/internal/model"
)

type scopeFilter struct {
	dir, ext, kind, module string
	roots, files           []string
}

var ErrScope = errors.New("检索范围无效，请使用相对路径或 path、ext、kind、module 条件")

// 范围只作用于当前查询。路径为仓库内逻辑路径，不解释为服务器文件名。
func (s *Store) ForScope(raw string) (*Store, error) {
	f := &scopeFilter{}
	if len(raw) > 1024 {
		return nil, ErrScope
	}
	for _, part := range strings.Split(raw, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), ":")
		if !ok {
			k, v = "path", k
		}
		v = strings.TrimSpace(v)
		if v == "" || strings.ContainsAny(v, ":\x00") {
			return nil, ErrScope
		}
		switch k {
		case "path":
			if f.dir != "" {
				return nil, ErrScope
			}
			f.dir = logicalPath(v)
			if f.dir == "" {
				return nil, ErrScope
			}
		case "ext":
			if f.ext != "" || strings.ContainsAny(v, "/\\,*?") {
				return nil, ErrScope
			}
			f.ext = "." + strings.TrimPrefix(strings.ToLower(v), ".")
			if f.ext == "." {
				return nil, ErrScope
			}
		case "kind":
			if f.kind != "" || !(v == "file" || v == "card" || v == "page" || v == "memory") {
				return nil, ErrScope
			}
			f.kind = v
		case "module":
			if f.module != "" || logicalPath(v) == "" {
				return nil, ErrScope
			}
			f.module = v
			m, ok, err := s.Shared().GetModuleMeta(v)
			if err != nil {
				return nil, err
			}
			if ok {
				f.addModule(m)
			}
		default:
			return nil, ErrScope
		}
	}
	view := *s
	view.filter = f
	return &view, nil
}

func logicalPath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	if strings.HasPrefix(p, "/") || strings.Contains("/"+p+"/", "/../") || strings.ContainsAny(p, ":*?\x00") {
		return ""
	}
	p = path.Clean(p)
	if p == "." {
		return ""
	}
	return p
}

func (f *scopeFilter) addModule(m model.ModuleMeta) {
	for _, p := range append(m.Scope, m.DirName) {
		if r := logicalPath(strings.TrimSuffix(p, "/**")); r != "" {
			f.roots = append(f.roots, r)
		}
	}
	for _, p := range m.KeyFiles {
		if r := logicalPath(p); r != "" {
			f.files = append(f.files, r)
		}
	}
}

// 在 LIMIT 前过滤，避免其他模块的高分候选耗尽名额。参数全部绑定，百分号等只按字面匹配。
func (s *Store) scopeSQL(args []any) (string, []any) {
	f := s.filter
	if f == nil {
		return "", args
	}
	q := ""
	if f.dir != "" {
		q += " AND (d.path=? OR substr(d.path,1,length(?)+1)=?||'/')"
		args = append(args, f.dir, f.dir, f.dir)
	}
	if f.ext != "" {
		q += " AND lower(substr(d.path,-length(?)))=?"
		args = append(args, f.ext, f.ext)
	}
	if f.kind != "" {
		q += " AND d.kind=?"
		args = append(args, f.kind)
	}
	if f.module != "" {
		roots, _ := json.Marshal(f.roots)
		files, _ := json.Marshal(f.files)
		q += ` AND (d.key IN (SELECT key FROM doc_meta WHERE module=?) OR d.path IN (SELECT value FROM json_each(?))
            OR EXISTS(SELECT 1 FROM json_each(?) r WHERE d.path=r.value OR substr(d.path,1,length(r.value)+1)=r.value||'/'))`
		args = append(args, f.module, string(files), string(roots))
	}
	return q, args
}

func (s *Store) inScope(p string) bool {
	f := s.filter
	if f == nil {
		return true
	}
	if f.kind != "" && f.kind != "file" || f.ext != "" && !strings.HasSuffix(strings.ToLower(p), f.ext) {
		return false
	}
	if f.dir != "" && p != f.dir && !strings.HasPrefix(p, f.dir+"/") {
		return false
	}
	if f.module == "" {
		return true
	}
	for _, root := range f.roots {
		if p == root || strings.HasPrefix(p, root+"/") {
			return true
		}
	}
	for _, file := range f.files {
		if p == file {
			return true
		}
	}
	return false
}
