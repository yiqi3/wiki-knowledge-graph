// cleanup_test 黑盒验收 kb_maintenance cleanup 的真实候选与 dry_run 不删除。
package acceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func candidatesOf(t *testing.T, r result) map[string]string {
	t.Helper()
	raw, ok := r.data["candidates"].([]any)
	if !ok {
		t.Fatalf("candidates 应为数组: %s", r.raw)
	}
	out := make(map[string]string, len(raw))
	for _, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("候选元素应为对象: %s", r.raw)
		}
		key, _ := m["doc_key"].(string)
		if key == "" {
			t.Fatalf("候选缺少 doc_key: %s", r.raw)
		}
		var srcs []string
		list, _ := m["missing_sources"].([]any)
		for _, s := range list {
			srcs = append(srcs, s.(string))
		}
		if _, dup := out[key]; dup {
			t.Fatalf("候选重复列出同一 doc_key %s", key)
		}
		out[key] = strings.Join(srcs, ",")
	}
	return out
}

func TestCleanupFindsMissingSourceDocs(t *testing.T) {
	e := newEnv(t)
	e.initRepo(map[string]string{
		"main.go":   "package main\nfunc main() { helper() }\n",
		"helper.go": "package main\nfunc helper() {}\n",
	})
	e.scan()
	writeCard := func(path, title, src string) string {
		out := e.call("kb_knowledge_write", map[string]any{
			"project_id": e.pid, "kind": "card", "path": path, "title": title,
			"content": title + " 内容", "status": "verified",
			"source_files": []string{src}, "basis": "读源码",
		}).ok(t, "写入卡片 "+path)
		if !strings.Contains(out.raw, "\"written\": true") {
			t.Fatalf("卡片 %s 写入失败: %s", path, out.raw)
		}
		return out.str("path")
	}
	gonePath := writeCard("arch/gone.md", "已删文件", "missing.go")
	livePath := writeCard("arch/live.md", "现有文件", "main.go")
	halfPath := writeCard("arch/half.md", "部分失效", "helper.go")
	multi := e.call("kb_knowledge_write", map[string]any{
		"project_id": e.pid, "kind": "page", "path": "ops/multi.md", "title": "多来源",
		"content": "多来源内容", "status": "verified",
		"source_files": []string{"main.go", "a/gone.go", "helper.go", "b/gone.go"}, "basis": "读源码",
	}).ok(t, "写入多来源页面")
	multiPath := multi.str("path")
	mem := e.call("kb_knowledge_write", map[string]any{
		"project_id": e.pid, "kind": "memory", "path": "mem/rule.md", "title": "约定",
		"content": "记忆内容", "status": "pending_verification",
	}).ok(t, "写入记忆文档")
	memPath := mem.str("path")

	if err := os.Remove(filepath.Join(e.repo, "helper.go")); err != nil {
		t.Fatal(err)
	}

	userBefore := e.userSnapshot()
	docsBefore := e.scalar("SELECT count(*) FROM docs")
	filesBefore := e.scalar("SELECT count(*) FROM files")

	out := e.call("kb_maintenance", map[string]any{"project_id": e.pid, "action": "cleanup"}).ok(t, "cleanup")
	if b, _ := out.data["dry_run"].(bool); !b {
		t.Fatalf("cleanup 必须声明 dry_run=true: %s", out.raw)
	}
	cands := candidatesOf(t, out)
	if len(cands) != 3 {
		t.Fatalf("应恰好列出 3 个引用失效候选，实际 %d: %s", len(cands), out.raw)
	}
	if !strings.Contains(gonePath, "arch/gone.md") || cands["card:"+gonePath] != "missing.go" {
		t.Fatalf("应检出引用 never-existed 的 missing.go 的卡片: %s", out.raw)
	}
	if cands["card:"+halfPath] != "helper.go" {
		t.Fatalf("helper.go 被删后应进入候选: %s", out.raw)
	}
	if cands["page:"+multiPath] != "a/gone.go,helper.go,b/gone.go" {
		t.Fatalf("多来源页面应只报告失效的来源且保持顺序: %q raw=%s", cands["page:"+multiPath], out.raw)
	}
	if _, hit := cands["card:"+livePath]; hit {
		t.Fatalf("来源仍存在的卡片不得进入候选: %s", out.raw)
	}
	if _, hit := cands["memory:"+memPath]; hit {
		t.Fatalf("无来源文件的知识不得进入候选: %s", out.raw)
	}
	for key := range cands {
		if strings.HasPrefix(key, "file:") {
			t.Fatalf("源码文档不得进入清理候选: %s", key)
		}
	}

	// dry_run 不得删除或改动任何文档、元数据、版本或日志。
	if got := e.scalar("SELECT count(*) FROM docs"); got != docsBefore {
		t.Fatalf("dry_run 后 docs 数应保持 %d，实际 %d", docsBefore, got)
	}
	if got := e.scalar("SELECT count(*) FROM files"); got != filesBefore {
		t.Fatalf("dry_run 后 files 数应保持 %d，实际 %d", filesBefore, got)
	}
	if got := e.userSnapshot(); got != userBefore {
		t.Fatalf("dry_run 不得修改用户知识、元数据、版本或日志\n=== before ===\n%s\n=== after ===\n%s", userBefore, got)
	}
	// 物理知识文件仍在。
	abs := filepath.Join(e.cfg.DataDir, "projects", e.pid, "knowledge", filepath.FromSlash(gonePath))
	if _, err := os.Stat(abs); err != nil {
		t.Fatalf("dry_run 不得删除知识文件 %s: %v", abs, err)
	}
	// 再次调用结果稳定。
	again := candidatesOf(t, e.call("kb_maintenance", map[string]any{"project_id": e.pid, "action": "cleanup"}).ok(t, "cleanup again"))
	if len(again) != len(cands) {
		t.Fatalf("重复 cleanup 候选数应稳定: %d vs %d", len(again), len(cands))
	}
	for k, v := range cands {
		if again[k] != v {
			t.Fatalf("重复 cleanup 候选 %s 应一致: %q vs %q", k, v, again[k])
		}
	}
}

func TestCleanupAfterRebuildAndPathEscape(t *testing.T) {
	e := newEnv(t)
	e.initRepo(map[string]string{"main.go": "package main\nfunc main() {}\n"})
	e.scan()
	// 含路径逃逸来源的卡片：应记为失效来源，且 cleanup 不得访问仓库外。
	e.call("kb_knowledge_write", map[string]any{
		"project_id": e.pid, "kind": "card", "path": "arch/escape.md", "title": "逃逸来源",
		"content": "逃逸内容", "status": "pending_verification",
		"source_files": []string{"../outside.go"}, "basis": "测试",
	}).ok(t, "写入逃逸来源卡片")
	card := e.call("kb_knowledge_write", map[string]any{
		"project_id": e.pid, "kind": "card", "path": "arch/main.md", "title": "入口卡",
		"content": "入口在 main.go", "status": "verified",
		"source_files": []string{"main.go"}, "basis": "读源码",
	}).ok(t, "写入入口卡片")
	docKey := "card:" + card.str("path")

	out := e.call("kb_maintenance", map[string]any{"project_id": e.pid, "action": "cleanup"}).ok(t, "cleanup")
	if cands := candidatesOf(t, out); cands["card:card/arch/escape.md"] != "../outside.go" {
		t.Fatalf("路径逃逸来源应被判为失效来源: %s", out.raw)
	}
	// 入口卡片当前有效；删除 main.go 后执行 full 重建，主源码文档被清掉但卡片仍在，
	// 此时 cleanup 应把卡片列为候选且不删除它。
	if err := os.Remove(filepath.Join(e.repo, "main.go")); err != nil {
		t.Fatal(err)
	}
	reb := e.call("kb_index", map[string]any{"project_id": e.pid, "action": "full"}).ok(t, "kb_index full")
	if reb.str("mode") != "full" {
		t.Fatalf("应返回 mode=full: %s", reb.raw)
	}
	if n := e.scalar("SELECT count(*) FROM docs WHERE key='file:main.go'"); n != 0 {
		t.Fatal("重建后已删源码文档应不存在")
	}
	if n := e.scalar("SELECT count(*) FROM docs WHERE key=?", docKey); n != 1 {
		t.Fatal("重建后用户知识卡必须保留")
	}
	after := candidatesOf(t, e.call("kb_maintenance", map[string]any{"project_id": e.pid, "action": "cleanup"}).ok(t, "cleanup after rebuild"))
	if after[docKey] != "main.go" {
		t.Fatalf("重建后引用已删源码的卡片应成为清理候选: %s", after)
	}
}
