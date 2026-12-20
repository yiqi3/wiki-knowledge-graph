// retrieval_test 黑盒验收重建后的检索不重复、不遗漏、不残留旧内容。
package acceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRebuildRetrievalFreshUniqueComplete(t *testing.T) {
	e := newEnv(t)
	e.initRepo(map[string]string{
		"main.go":  "package main\nfunc main() { zebraToken() }\nfunc zebraToken() {}\n",
		"gone.go":  "package main\nfunc vanishedToken() {}\n",
		"other.go": "package main\nfunc otherToken() {}\n",
	})
	e.scan()
	e.call("kb_knowledge_write", map[string]any{
		"project_id": e.pid, "kind": "card", "path": "arch/flow.md", "title": "流程卡",
		"content": "流程依赖 flowMarker 入口", "status": "verified",
		"source_files": []string{"main.go"}, "basis": "读源码",
	}).ok(t, "写入流程卡")

	// 删除 gone.go，改写 main.go，新增 new.go，然后全量重建。
	if err := os.Remove(filepath.Join(e.repo, "gone.go")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, e.repo, "main.go", "package main\nfunc main() { zebraToken() }\nfunc zebraToken() { freshMarker() }\n")
	writeFile(t, e.repo, "new.go", "package main\nfunc freshMarker() {}\nfunc newFileToken() {}\n")
	reb := e.call("kb_index", map[string]any{"project_id": e.pid, "action": "full"}).ok(t, "kb_index full")
	if reb.str("mode") != "full" {
		t.Fatalf("应返回 mode=full: %s", reb.raw)
	}
	if reb.num("files_removed") != 3 || reb.num("docs_removed") != 3 {
		t.Fatalf("清空计数应覆盖重建前的 3 个文件与 3 个源码文档: %s", reb.raw)
	}

	// 每份源码与用户知识在全文索引中恰好一条，且 FTS 与 docs 一一对应。
	e.assertFTSConsistent()
	for _, path := range []string{"main.go", "new.go", "other.go"} {
		if got := e.scalar("SELECT count(*) FROM docs WHERE kind='file' AND path=?", path); got != 1 {
			t.Fatalf("源码 %s 应恰好 1 条文档，实际 %d", path, got)
		}
		if got := e.scalar("SELECT count(*) FROM docs_fts WHERE key=?", "file:"+path); got != 1 {
			t.Fatalf("源码 %s 应恰好 1 条全文索引，实际 %d", path, got)
		}
	}
	if got := e.scalar("SELECT count(*) FROM docs WHERE path='gone.go' OR key='file:gone.go'"); got != 0 {
		t.Fatalf("已删源码 gone.go 不得留在文档索引: %d", got)
	}
	if got := e.scalar("SELECT count(*) FROM docs WHERE kind='card' AND key='card:card/arch/flow.md'"); got != 1 {
		t.Fatalf("用户知识卡应保留 1 条，实际 %d", got)
	}

	// 不能凭旧内容检索到已删文件；新内容可被检索。
	if n := e.scalar("SELECT count(*) FROM docs WHERE body LIKE '%zebraToken%'"); n != 1 {
		t.Fatalf("zebraToken 应只在 main.go 源码文档出现 1 处，实际 %d", n)
	}
	if n := e.scalar("SELECT count(*) FROM docs WHERE body LIKE '%vanishedToken%'"); n != 0 {
		t.Fatalf("已删 gone.go 的旧内容 vanishedToken 不得残留: %d", n)
	}
	query := func(q string) result {
		return e.call("kb_context", map[string]any{"project_id": e.pid, "query": q, "max_items": 10}).ok(t, "kb_context "+q)
	}
	hasPath := func(r result, want string) int {
		n := 0
		items, _ := r.data["knowledge"].([]any)
		for _, it := range items {
			m, _ := it.(map[string]any)
			if m["path"] == want {
				n++
			}
		}
		return n
	}
	rGone := query("vanishedToken")
	if len(rGone.data["knowledge"].([]any)) != 0 || !strings.Contains(rGone.raw, "not_found") {
		t.Fatalf("旧标识 vanishedToken 重建后不应命中任何对象: %s", rGone.raw)
	}
	rFresh := query("zebraToken")
	if hasPath(rFresh, "main.go") != 1 {
		t.Fatalf("main.go 应在结果中出现且只出现一次: %s", rFresh.raw)
	}
	if !strings.Contains(rFresh.raw, "freshMarker") {
		t.Fatalf("重建后应检索到修改后的 main.go 新内容 freshMarker: %s", rFresh.raw)
	}
	if len(rFresh.data["knowledge"].([]any)) > 10 {
		t.Fatalf("结果数不应超过 max_items: %d", len(rFresh.data["knowledge"].([]any)))
	}
	seen := map[string]int{}
	for _, it := range rFresh.data["knowledge"].([]any) {
		key := it.(map[string]any)["path"].(string)
		seen[key]++
		if seen[key] > 1 {
			t.Fatalf("结果路径重复: %s -> %s", key, rFresh.raw)
		}
	}
	rCard := query("flowMarker 流程")
	if hasPath(rCard, "card/arch/flow.md") != 1 {
		t.Fatalf("保留的知识卡应能被检索到且只出现一次: %s", rCard.raw)
	}
	rNew := query("newFileToken")
	if hasPath(rNew, "new.go") != 1 {
		t.Fatalf("新增文件 new.go 重建后应可检索且只出现一次: %s", rNew.raw)
	}

	// 检索结果在重复重建前后保持一致。
	second := e.call("kb_index", map[string]any{"project_id": e.pid, "action": "rebuild"}).ok(t, "第二次 rebuild")
	if second.str("mode") != "full" || second.num("files") != 3 || second.num("docs") != 4 {
		t.Fatalf("重复 rebuild 后应为 3 文件、4 文档(3 源码 + 1 卡片): %s", second.raw)
	}
	rFresh2 := query("zebraToken")
	if rFresh2.raw != rFresh.raw {
		t.Fatalf("重复重建后同一查询结果应稳定\n=== first ===\n%s\n=== second ===\n%s", rFresh.raw, rFresh2.raw)
	}
	if rCard2 := query("flowMarker 流程"); rCard2.raw != rCard.raw {
		t.Fatalf("重复重建后知识卡检索结果应稳定\n=== first ===\n%s\n=== second ===\n%s", rCard.raw, rCard2.raw)
	}
	e.assertFTSConsistent()
	e.assertGraphUnique()
}

func TestRebuildEmptyRepoClearsOnlyDerivedData(t *testing.T) {
	e := newEnv(t)
	e.initRepo(map[string]string{"main.go": "package main\nfunc main() {}\n"})
	e.scan()
	e.call("kb_knowledge_write", map[string]any{
		"project_id": e.pid, "kind": "card", "path": "arch/keep.md", "title": "保留卡",
		"content": "空仓库也应保留 keepCardMarker", "status": "verified",
		"source_files": []string{"main.go"}, "basis": "读源码",
	}).ok(t, "写入卡片")
	if err := os.Remove(filepath.Join(e.repo, "main.go")); err != nil {
		t.Fatal(err)
	}
	userBefore := e.userSnapshot()
	out := e.call("kb_index", map[string]any{"project_id": e.pid, "action": "full"}).ok(t, "kb_index full")
	if out.str("mode") != "full" || out.num("files") != 0 || out.num("docs") != 1 {
		t.Fatalf("空仓库重建后应为 0 文件、1 用户文档: %s", out.raw)
	}
	if n := e.scalar("SELECT count(*) FROM graph_nodes"); n != 0 {
		t.Fatalf("空仓库重建后图谱节点应为 0，实际 %d", n)
	}
	if n := e.scalar("SELECT count(*) FROM graph_edges"); n != 0 {
		t.Fatalf("空仓库重建后图谱边应为 0，实际 %d", n)
	}
	if n := e.scalar("SELECT count(*) FROM files"); n != 0 {
		t.Fatalf("空仓库重建后 files 应为 0，实际 %d", n)
	}
	if got := e.userSnapshot(); got != userBefore {
		t.Fatalf("空仓库重建不得影响用户知识\n=== before ===\n%s\n=== after ===\n%s", userBefore, got)
	}
	r := e.call("kb_context", map[string]any{"project_id": e.pid, "query": "keepCardMarker"}).ok(t, "kb_context")
	if !strings.Contains(r.raw, "card/arch/keep.md") {
		t.Fatalf("空仓库重建后保留卡片仍应可检索: %s", r.raw)
	}
	e.assertFTSConsistent()
}
