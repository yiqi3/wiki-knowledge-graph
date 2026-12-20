package storage

import (
	"database/sql"
	"encoding/json"
	"path"
	"strings"

	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
)

// SearchSymbol 只采用精确符号定义或有静态调用证据的文件，避免注释提及的名字被当作定义。
func (s *Store) SearchSymbol(name string, callers bool, limit int) ([]model.DocHit, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	from := `SELECT path,start_line FROM graph_nodes WHERE kind='symbol' AND name=?`
	if callers {
		from = `SELECT e.source_path AS path,e.start_line FROM graph_nodes n JOIN graph_edges e ON n.id=e.dst
   WHERE n.kind='symbol' AND n.name=? AND e.rel_type='calls' AND e.evidence_type='static_analysis'`
	}
	filter, args := s.scopeSQL([]any{name})
	rows, err := s.db.Query(`SELECT d.key,d.kind,d.path,d.title,d.body,m.line FROM docs d JOIN
 (SELECT path,min(start_line) AS line FROM (`+from+`) GROUP BY path) m ON d.key='file:'||m.path
 WHERE d.kind='file'`+filter+` ORDER BY d.path LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	kind := exactName
	if callers {
		kind = callSite
	}
	return symbolHits(rows, kind)
}

func (s *Store) CalleeFiles(paths []string, limit int) ([]model.DocHit, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	args := make([]any, 0, len(paths)+1)
	for _, p := range paths {
		args = append(args, p)
	}
	marks := strings.Repeat("?,", len(paths)-1) + "?"
	filter, args := s.scopeSQL(args)
	rows, err := s.db.Query(`SELECT d.key,d.kind,d.path,d.title,d.body,min(n.start_line)
 FROM graph_edges e JOIN graph_nodes n ON n.id=e.dst
 JOIN docs d ON d.key='file:'||n.path
 WHERE e.source_path IN (`+marks+`) AND e.rel_type='calls' AND e.evidence_type='static_analysis'
 AND n.path<>e.source_path AND d.kind='file'
 `+filter+` GROUP BY d.key ORDER BY count(*) DESC,d.path LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	return symbolHits(rows, callSite)
}

type symbolEvidence uint8

const (
	exactName symbolEvidence = iota
	callSite
	translatedTerm
)

func symbolHits(rows *sql.Rows, evidence symbolEvidence) ([]model.DocHit, error) {
	defer rows.Close()
	var hits []model.DocHit
	for rows.Next() {
		var h model.DocHit
		var body string
		var line int
		if err := rows.Scan(&h.Key, &h.Kind, &h.Path, &h.Title, &body, &line); err != nil {
			return nil, err
		}
		lines := strings.Split(body, "\n")
		if line < 1 || line > len(lines) {
			continue
		}
		h.Snippet = strings.Join(lines[max(0, line-2):min(len(lines), line+1)], "\n")
		h.ExactSymbol = evidence == exactName
		h.StaticCall = evidence == callSite
		hits = append(hits, h)
	}
	return hits, rows.Err()
}

// 来源清单的两端都必须有记录，拒绝把无关项目文件或推测关系当成原因。
func (s *Store) EvidenceCalls(key string, limit int) ([]model.DocHit, error) {
	meta, ok, err := s.Shared().GetDocMeta(key)
	if err != nil || !ok || meta.Status != model.StatusVerified {
		return nil, err
	}
	var allowed []string
	for _, p := range meta.SourceFiles {
		if s.inScope(p) {
			allowed = append(allowed, p)
		}
	}
	data, _ := json.Marshal(allowed)
	rows, err := s.db.Query(`WITH sources AS (SELECT value FROM json_each(?))
        SELECT d.key,d.kind,d.path,d.title,d.body,min(e.start_line)
        FROM graph_edges e JOIN graph_nodes n ON n.id=e.dst
        JOIN docs d ON d.key='file:'||e.source_path
        WHERE e.source_path IN sources AND n.path IN sources AND e.source_path<>n.path
        AND e.rel_type='calls' AND e.evidence_type='static_analysis' AND d.kind='file'
        GROUP BY d.key ORDER BY d.path LIMIT ?`, string(data), limit)
	if err != nil {
		return nil, err
	}
	return symbolHits(rows, callSite)
}

// 多标识符按并集召回，声明和引用分别保留证据行。单个请求限制解析文件数和总字节。
func (s *Store) SearchGoNames(names []string) (map[string][]model.DocHit, error) {
	hits := map[string][]model.DocHit{}
	imports := map[string][]string{}
	budget := goFileBudget()
	// Go 声明里的包名和成员名不相邻，先按末段取候选，再由语法树核对完整限定名。
	terms := make([]string, 0, len(names))
	for _, name := range names {
		terms = append(terms, name[strings.LastIndexByte(name, '.')+1:])
	}
	err := s.eachGoFile(terms, "", true, &budget, func(h model.DocHit, body string) {
		lines := strings.Split(body, "\n")
		matches := retrieval.GoNames(body, names)
		// 多处同名时，共同出现的其他指定符号是消歧证据。
		h.Score = float64(len(matches))
		for _, m := range matches {
			if m.Import != "" && len(matches) > 1 {
				imports[m.Name] = append(imports[m.Name], m.Import)
			}
			h.PackageFunc = m.PackageFunc
			h.ExactSymbol = m.Declaration
			h.IdentifierUse = !m.Declaration
			h.Snippet = strings.Join(lines[max(0, m.Line-2):min(len(lines), m.Line+1)], "\n")
			hits[m.Name] = append(hits[m.Name], h)
		}
	})
	if err != nil {
		return nil, err
	}

	// 当多个定义同名时，其他查询符号所在文件的显式导入能帮助选择正确的包。
	for name, sources := range imports {
		for i, h := range hits[name] {
			if !h.ExactSymbol {
				continue
			}
			for _, pkg := range sources {
				if strings.HasSuffix(pkg, "/"+path.Dir(h.Path)) || pkg == path.Dir(h.Path) {
					hits[name][i].Score += float64(len(names))
				}
			}
		}
	}
	return hits, nil
}
