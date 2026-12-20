package storage

import (
	"database/sql"
	"fmt"
	"go/token"
	"path"
	"strings"

	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
)

// 注册名、处理函数、输入类型共享一次查询预算。每轮都先限定可见范围和包目录。
type sourceBudget struct{ files, bytes int }

func goFileBudget() sourceBudget { return sourceBudget{files: 96, bytes: 8 << 20} }

func (s *Store) goRows(names []string, dir string, sensitive bool, limit int) (*sql.Rows, error) {
	var terms, exact []string
	for _, name := range names {
		if len(name) > 128 || !token.IsIdentifier(name) && (sensitive || !token.Lookup(name).IsKeyword()) || strings.Trim(name, "_") == "" {
			return nil, nil
		}
		terms = append(terms, `"`+name+`"`)
		if sensitive {
			exact = append(exact, "instr(d.body,?)>0")
		}
	}
	if len(terms) == 0 || len(terms) > 12 {
		return nil, nil
	}
	// FTS 忽略大小写，必须在截断前排除仅大小写相异的文件，语法解析再剔除注释与字符串。
	params := []any{"body : (" + strings.Join(terms, " OR ") + ")"}
	if sensitive {
		for _, name := range names {
			params = append(params, name)
		}
	}
	filter, args := s.scopeSQL(params)
	if sensitive {
		filter = " AND (" + strings.Join(exact, " OR ") + ")" + filter
	}
	if dir != "" {
		prefix := ""
		if dir != "." {
			prefix = dir + "/"
		}
		filter += " AND substr(d.path,1,length(?))=? AND instr(substr(d.path,length(?)+1),'/')=0"
		args = append(args, prefix, prefix, prefix)
	}
	rows, err := s.db.Query(`SELECT d.key,d.kind,d.path,d.title,d.body FROM docs_fts JOIN docs d ON d.key=docs_fts.key
        WHERE docs_fts MATCH ? AND d.kind='file' AND d.path GLOB '*.go'`+filter+
		` ORDER BY d.path GLOB '*_test.go',bm25(docs_fts),d.path LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *Store) eachGoFile(names []string, dir string, sensitive bool, budget *sourceBudget, visit func(model.DocHit, string)) error {
	if budget.files <= 0 || budget.bytes <= 0 {
		return nil
	}
	rows, err := s.goRows(names, dir, sensitive, budget.files)
	if err != nil || rows == nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := s.Context().Err(); err != nil {
			return err
		}
		var h model.DocHit
		var body string
		if err := rows.Scan(&h.Key, &h.Kind, &h.Path, &h.Title, &body); err != nil {
			return err
		}
		budget.files--
		budget.bytes -= len(body)
		if budget.bytes < 0 {
			break
		}
		visit(h, body)
	}
	return rows.Err()
}

type siteTarget struct{ dir, pkg, name string }

// 只沿同一包内唯一的显式绑定查找下一段。同名、跨包和动态处理器不猜测。
func (s *Store) SearchGoSites(q retrieval.SiteQuery) ([]model.DocHit, bool, error) {
	steps := []retrieval.SiteKind{q.Kind}
	if q.Kind == retrieval.Registration {
		steps = append(steps, retrieval.Handler)
		if q.WithInput {
			steps = append(steps, retrieval.Parameter)
		}
	}
	budget := goFileBudget()
	next := siteTarget{name: q.Name}
	var out []model.DocHit
	for i, kind := range steps {
		var matches []siteTarget
		q.Kind, q.Name = kind, next.name
		err := s.eachGoFile([]string{next.name}, next.dir, !q.IsSQL(), &budget, func(h model.DocHit, body string) {
			site, ok := retrieval.FindGoSite(body, q)
			if !ok || next.pkg != "" && site.Package != next.pkg {
				return
			}
			lines := strings.Split(body, "\n")
			if site.Line < 1 || site.Line > len(lines) {
				return
			}
			h.Snippet = strings.Join(lines[max(0, site.Line-2):min(len(lines), site.Line+1)], "\n")
			h.SourceHint = fmt.Sprintf("%s，第 %d 行", kind, site.Line)
			h.Score = float64(10 - i)
			out = append(out, h)
			matches = append(matches, siteTarget{path.Dir(h.Path), site.Package, site.Next})
		})
		if err != nil {
			return nil, false, err
		}
		if i == len(steps)-1 {
			return out, len(matches) == 1, nil
		}
		if len(matches) != 1 || matches[0].name == "" || budget.files <= 0 || budget.bytes <= 0 {
			break
		}
		next = matches[0]
	}
	return out, false, nil
}
