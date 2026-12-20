// rebuild_test 黑盒验收 kb_index 的 full/rebuild 是否真正全量重建。
package acceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFullRebuildModeAndState(t *testing.T) {
	e := newEnv(t)
	e.initRepo(map[string]string{
		"main.go":   "package main\nfunc main() { helper() }\n",
		"helper.go": "package main\nfunc helper() {}\n",
		"old.md":    "# 旧说明\nOLDMARKER\n",
	})
	e.scan()
	e.call("kb_knowledge_write", map[string]any{
		"project_id": e.pid, "kind": "card", "path": "arch/main.md", "title": "入口说明",
		"content": "入口调用 helper PATHMARK", "status": "verified",
		"source_files": []string{"main.go"}, "basis": "读源码",
	}).ok(t, "写入卡片")
	e.call("kb_knowledge_write", map[string]any{
		"project_id": e.pid, "kind": "page", "path": "ops/run.md", "title": "运行",
		"content": "运行方式 RUNMARK", "status": "pending_verification",
		"source_files": []string{"helper.go"}, "basis": "观察",
	}).ok(t, "写入页面")
	// 再更新卡片一次形成版本 1/2，并标记一条知识为可能过期，验证元数据/版本/日志完整保留。
	e.call("kb_knowledge_write", map[string]any{
		"project_id": e.pid, "kind": "card", "path": "arch/main.md", "title": "入口说明",
		"content": "入口调用 helper PATHMARK 更新版", "status": "verified",
		"source_files": []string{"main.go"}, "basis": "复核源码",
	}).ok(t, "更新卡片")
	e.call("kb_maintenance", map[string]any{
		"project_id": e.pid, "action": "mark_stale", "doc_key": "card:card/arch/main.md", "reason": "复核中",
	}).ok(t, "标记可能过期")
	e.call("kb_memory", map[string]any{
		"project_id": e.pid, "action": "write", "topic": "约定", "content": "记忆内容 MEMMARK",
	}).ok(t, "写入记忆")

	userBefore := e.userSnapshot()
	if e.scalar("SELECT count(*) FROM doc_versions WHERE key='card:card/arch/main.md'") < 2 {
		t.Fatal("测试前置应已形成至少 2 个知识卡版本")
	}
	if e.scalar("SELECT count(*) FROM knowledge_log WHERE doc_key='card:card/arch/main.md'") < 2 {
		t.Fatal("测试前置应已形成至少 2 条贡献日志")
	}
	filesBefore := e.scalar("SELECT count(*) FROM files")
	fileDocsBefore := e.scalar("SELECT count(*) FROM docs WHERE kind='file'")
	nodesBefore := e.scalar("SELECT count(*) FROM graph_nodes")
	edgesBefore := e.scalar("SELECT count(*) FROM graph_edges")
	if filesBefore != 3 || fileDocsBefore != 3 {
		t.Fatalf("初始扫描应入库 3 个文件与 3 个源码文档: files=%d docs=%d", filesBefore, fileDocsBefore)
	}

	writeFile(t, e.repo, "main.go", "package main\nfunc main() { helper() }\nfunc added() { helper() }\n")
	writeFile(t, e.repo, "fresh.go", "package main\nfunc fresh() {}\n")
	if err := os.Remove(filepath.Join(e.repo, "helper.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(e.repo, "old.md")); err != nil {
		t.Fatal(err)
	}

	out := e.call("kb_index", map[string]any{"project_id": e.pid, "action": "full"}).ok(t, "kb_index full")
	if out.str("mode") != "full" || out.str("action") != "full" {
		t.Fatalf("full 应返回 mode=full 与 action=full: %s", out.raw)
	}
	if out.num("files") != 2 || out.num("docs") != 5 {
		t.Fatalf("重建后应为 2 文件、5 文档(2 源码 + 3 用户): %s", out.raw)
	}
	if out.num("files_removed") != filesBefore {
		t.Fatalf("files_removed 应等于重建前文件数 %d: %s", filesBefore, out.raw)
	}
	if out.num("docs_removed") != fileDocsBefore {
		t.Fatalf("docs_removed 应等于重建前源码文档数 %d: %s", fileDocsBefore, out.raw)
	}
	if out.num("graph_nodes_removed") != nodesBefore || out.num("graph_edges_removed") != edgesBefore {
		t.Fatalf("图谱清空计数应与重建前一致 nodes=%d edges=%d: %s", nodesBefore, edgesBefore, out.raw)
	}
	if out.data["sync"] == nil {
		t.Fatalf("响应应包含重建同步计数 sync: %s", out.raw)
	}
	if got := e.userSnapshot(); got != userBefore {
		t.Fatalf("全量重建不得改动用户知识/元数据/版本/日志\n=== before ===\n%s\n=== after ===\n%s", userBefore, got)
	}
	if e.markCount("OLDMARKER") != 0 {
		t.Fatal("已删除文件 old.md 的全文记录仍在索引中")
	}
	if got := e.col("SELECT path FROM files ORDER BY path"); strings.Join(got, ",") != "fresh.go,main.go" {
		t.Fatalf("files 表应只剩 fresh.go 与 main.go: %v", got)
	}
	if got := e.col("SELECT path FROM graph_nodes WHERE kind='file' ORDER BY path"); strings.Join(got, ",") != "fresh.go,main.go" {
		t.Fatalf("图谱文件节点应只剩当前源码: %v", got)
	}
	for _, name := range []string{"main", "added", "fresh"} {
		if n := e.scalar("SELECT count(*) FROM graph_nodes WHERE kind='symbol' AND name=?", name); n != 1 {
			t.Fatalf("图谱应含符号 %s 恰好 1 个，实际 %d", name, n)
		}
	}
	e.assertGraphUnique()
	e.assertFTSConsistent()
	derived1 := e.derivedSnapshot()

	out2 := e.call("kb_index", map[string]any{"project_id": e.pid, "action": "rebuild"}).ok(t, "kb_index rebuild")
	if out2.str("mode") != "full" || out2.str("action") != "rebuild" {
		t.Fatalf("rebuild 应返回 mode=full 与 action=rebuild: %s", out2.raw)
	}
	if out2.num("files") != 2 || out2.num("docs") != 5 {
		t.Fatalf("重复 rebuild 后计数应稳定: %s", out2.raw)
	}
	if got := e.userSnapshot(); got != userBefore {
		t.Fatalf("rebuild 不得改动用户知识: %s", got)
	}
	if got := e.derivedSnapshot(); got != derived1 {
		t.Fatalf("重复 rebuild 的源码派生数据应完全一致且无重复\n=== first ===\n%s\n=== second ===\n%s", derived1, got)
	}
	stats := e.call("kb_graph", map[string]any{"project_id": e.pid, "action": "stats"}).ok(t, "kb_graph stats")
	if stats.num("nodes") != e.scalar("SELECT count(*) FROM graph_nodes") || stats.num("edges") != e.scalar("SELECT count(*) FROM graph_edges") {
		t.Fatalf("图谱统计与库内行数不一致: %s", stats.raw)
	}
}

func TestFullRebuildDiscardsStaleDerivedRows(t *testing.T) {
	e := newEnv(t)
	e.initRepo(map[string]string{"main.go": "package main\nfunc main() {}\n"})
	e.scan()
	e.call("kb_knowledge_write", map[string]any{
		"project_id": e.pid, "kind": "card", "path": "arch/keep.md", "title": "保留卡",
		"content": "卡片内容 KEEPMARK", "status": "verified",
		"source_files": []string{"main.go"}, "basis": "读源码",
	}).ok(t, "写入卡片")

	// 注入旧版/脏数据：幽灵文件、幽灵源码文档、无主 FTS 行与幽灵图谱节点/边。
	e.exec("INSERT INTO files(path,hash,size,mod_time,language) VALUES('ghost.go','deadbeef',1,0,'go')")
	e.exec("INSERT INTO docs(key,kind,path,title,body,tokens) VALUES('file:ghost.go','file','ghost.go','ghost.go','GHOSTMARK','ghostmark')")
	e.exec("INSERT INTO docs_fts(title,body,tokens,key) VALUES('ghost.go','GHOSTMARK','ghostmark','file:ghost.go')")
	e.exec("INSERT INTO docs_fts(title,body,tokens,key) VALUES('orphan.md','ORPHANMARK','orphanmark','file:orphan.md')")
	e.exec("INSERT INTO graph_nodes(id,kind,name,path,language,start_line,end_line) VALUES('symbol:ghost.go:ghost','symbol','ghost','ghost.go','go',1,1)")
	e.exec("INSERT INTO graph_edges(src,dst,rel_type,source_path,start_line,end_line,evidence_type,confidence,created_at) " +
		"VALUES('file:main.go','symbol:ghost.go:ghost','calls','ghost.go',1,1,'static_analysis','static','2026-01-01T00:00:00Z')")

	filesBefore := e.scalar("SELECT count(*) FROM files")
	fileDocsBefore := e.scalar("SELECT count(*) FROM docs WHERE kind='file'")
	nodesBefore := e.scalar("SELECT count(*) FROM graph_nodes")
	edgesBefore := e.scalar("SELECT count(*) FROM graph_edges")
	userBefore := e.userSnapshot()

	out := e.call("kb_index", map[string]any{"project_id": e.pid, "action": "full"}).ok(t, "kb_index full")
	if out.num("files_removed") != filesBefore || out.num("docs_removed") != fileDocsBefore ||
		out.num("graph_nodes_removed") != nodesBefore || out.num("graph_edges_removed") != edgesBefore {
		t.Fatalf("清空计数应覆盖全部旧派生行 files=%d docs=%d nodes=%d edges=%d: %s",
			filesBefore, fileDocsBefore, nodesBefore, edgesBefore, out.raw)
	}
	if e.markCount("GHOSTMARK") != 0 || e.markCount("ORPHANMARK") != 0 {
		t.Fatal("全量重建后不应残留幽灵或无主全文索引")
	}
	if got := e.col("SELECT id FROM graph_nodes ORDER BY id"); len(got) != 2 || strings.Join(got, ",") != "file:main.go,symbol:main.go:main:2" {
		t.Fatalf("图谱应只剩当前源码节点: %v", got)
	}
	if got := e.col("SELECT path FROM files"); len(got) != 1 || got[0] != "main.go" {
		t.Fatalf("files 表应只剩 main.go: %v", got)
	}
	if got := e.scalar("SELECT count(*) FROM docs WHERE kind<>'file'"); got != 1 {
		t.Fatalf("用户知识文档应保留 1 条，实际 %d", got)
	}
	if got := e.userSnapshot(); got != userBefore {
		t.Fatalf("用户知识及其 FTS 行不得被重建污染\n=== before ===\n%s\n=== after ===\n%s", userBefore, got)
	}
	if e.markCount("KEEPMARK") != 1 {
		t.Fatal("用户知识卡的全文索引应保留且唯一")
	}
	e.assertGraphUnique()
	e.assertFTSConsistent()
}

func TestFullRebuildReanalyzesUnchangedFiles(t *testing.T) {
	e := newEnv(t)
	e.initRepo(map[string]string{
		"a.go": "package main\nfunc main() { helper() }\n",
		"b.go": "package main\nfunc helper() {}\n",
	})
	e.scan()
	// 新增另一份同名 helper 定义，a.go 未改动。
	writeFile(t, e.repo, "c.go", "package main\nfunc helper() {}\n")
	e.scan()
	edgeTo := func(path string) int {
		return e.scalar(`SELECT count(*) FROM graph_edges e
			JOIN graph_nodes s ON s.id = e.src JOIN graph_nodes d ON d.id = e.dst
			WHERE e.rel_type='calls' AND s.name='main' AND s.path='a.go' AND d.name='helper' AND d.path=?`, path)
	}
	t.Logf("增量扫描后 a.go 指向 c.go helper 的调用边数（已知增量限制）: %d", edgeTo("c.go"))
	if got := edgeTo("b.go"); got != 1 {
		t.Fatalf("a.go 指向 b.go helper 的调用边应恰好 1 条，实际 %d", got)
	}
	out := e.call("kb_index", map[string]any{"project_id": e.pid, "action": "full"}).ok(t, "kb_index full")
	if out.str("mode") != "full" {
		t.Fatalf("应返回 mode=full: %s", out.raw)
	}
	if got := edgeTo("c.go"); got != 1 {
		t.Fatalf("全量重建应重新解析未变的 a.go 并对 c.go helper 建边 1 条，实际 %d", got)
	}
	if got := edgeTo("b.go"); got != 1 {
		t.Fatalf("全量重建后 a.go 指向 b.go helper 仍应恰好 1 条，实际 %d", got)
	}
	e.assertGraphUnique()
	e.assertFTSConsistent()
}
