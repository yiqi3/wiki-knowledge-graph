// snapshot_test 提供验收测试对项目库的直查、快照与一致性断言工具。
package acceptance

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

func (e *env) db() *sql.DB {
	if e.dbconn != nil {
		return e.dbconn
	}
	path := filepath.Join(e.cfg.DataDir, "projects", e.pid, "project.db")
	conn, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		e.t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	e.dbconn = conn
	e.t.Cleanup(func() { conn.Close() })
	return conn
}

func (e *env) scalar(query string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.db().QueryRow(query, args...).Scan(&n); err != nil {
		e.t.Fatalf("计数查询失败 %s: %v", query, err)
	}
	return n
}

func (e *env) exec(query string, args ...any) {
	e.t.Helper()
	if _, err := e.db().Exec(query, args...); err != nil {
		e.t.Fatalf("写入测试数据失败 %s: %v", query, err)
	}
}

func (e *env) col(query string, args ...any) []string {
	e.t.Helper()
	rows, err := e.db().Query(query, args...)
	if err != nil {
		e.t.Fatalf("列表查询失败 %s: %v", query, err)
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func cellString(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case []byte:
		return string(x)
	default:
		return fmt.Sprint(x)
	}
}

func (e *env) dump(query string, args ...any) string {
	e.t.Helper()
	rows, err := e.db().Query(query, args...)
	if err != nil {
		e.t.Fatalf("快照查询失败 %s: %v", query, err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		e.t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString(strings.Join(cols, "|") + "\n")
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			e.t.Fatal(err)
		}
		parts := make([]string, len(vals))
		for i, v := range vals {
			parts[i] = cellString(v)
		}
		b.WriteString(strings.Join(parts, "|") + "\n")
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return b.String()
}

func (e *env) userSnapshot() string {
	return strings.Join([]string{
		e.dump("SELECT key,kind,path,title,body FROM docs WHERE kind <> 'file' ORDER BY key"),
		e.dump("SELECT title,body,tokens,key FROM docs_fts WHERE key IN (SELECT key FROM docs WHERE kind <> 'file') ORDER BY key"),
		e.dump("SELECT key,status,source_files,basis,module,version,created_at,updated_at,name,kind,symbols,summary,source_version,last_verified_at FROM doc_meta ORDER BY key"),
		e.dump("SELECT key,version,title,body,path,kind,status,created_at FROM doc_versions ORDER BY key,version"),
		e.dump("SELECT id,doc_key,action,old_version,new_version,source,commit_hash,reason,status,actor,created_at FROM knowledge_log ORDER BY id"),
		e.dump("SELECT id,doc_key,kind,reason,old_evidence,new_evidence,status,created_at FROM knowledge_conflicts ORDER BY id"),
	}, "\n--\n")
}

func (e *env) derivedSnapshot() string {
	return strings.Join([]string{
		e.dump("SELECT path,hash,size,mod_time,language FROM files ORDER BY path"),
		e.dump("SELECT key,kind,path,title,body,tokens FROM docs WHERE kind = 'file' ORDER BY key"),
		e.dump("SELECT title,body,tokens,key FROM docs_fts WHERE key IN (SELECT key FROM docs WHERE kind = 'file') ORDER BY key"),
		e.dump("SELECT id,kind,name,path,language,start_line,end_line FROM graph_nodes ORDER BY id"),
		e.dump("SELECT src,dst,rel_type,source_path,start_line,end_line,evidence_type,confidence FROM graph_edges ORDER BY src,dst,rel_type,source_path,start_line"),
	}, "\n--\n")
}

func (e *env) assertFTSConsistent() {
	e.t.Helper()
	docs := e.scalar("SELECT count(*) FROM docs")
	fts := e.scalar("SELECT count(*) FROM docs_fts")
	if docs != fts {
		e.t.Fatalf("docs 与 docs_fts 行数不一致: docs=%d fts=%d", docs, fts)
	}
	if n := e.scalar("SELECT count(*) FROM (SELECT key FROM docs_fts GROUP BY key HAVING count(*) > 1)"); n != 0 {
		e.t.Fatalf("docs_fts 存在重复 key %d 条", n)
	}
	if n := e.scalar("SELECT count(*) FROM docs_fts WHERE key NOT IN (SELECT key FROM docs)"); n != 0 {
		e.t.Fatalf("docs_fts 存在无主行 %d 条", n)
	}
	if n := e.scalar("SELECT count(*) FROM docs WHERE key NOT IN (SELECT key FROM docs_fts)"); n != 0 {
		e.t.Fatalf("存在缺失全文索引的文档 %d 条", n)
	}
}

func (e *env) assertGraphUnique() {
	e.t.Helper()
	if n := e.scalar("SELECT count(*) FROM (SELECT src,dst,rel_type,source_path,start_line FROM graph_edges GROUP BY src,dst,rel_type,source_path,start_line HAVING count(*) > 1)"); n != 0 {
		e.t.Fatalf("graph_edges 存在重复边 %d 组", n)
	}
	if n := e.scalar("SELECT count(*) FROM graph_edges WHERE NOT EXISTS (SELECT 1 FROM graph_nodes WHERE id = graph_edges.src) OR NOT EXISTS (SELECT 1 FROM graph_nodes WHERE id = graph_edges.dst)"); n != 0 {
		e.t.Fatalf("graph_edges 存在悬挂边 %d 条", n)
	}
}

func (e *env) markCount(token string) int {
	e.t.Helper()
	var n int
	if err := e.db().QueryRow("SELECT count(*) FROM docs_fts WHERE docs_fts MATCH ?", token).Scan(&n); err != nil {
		e.t.Fatalf("全文匹配 %q 失败: %v", token, err)
	}
	return n
}