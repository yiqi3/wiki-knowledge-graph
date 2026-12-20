// mcp_isolation_test 通过真实 MCP 工具入口验证跨项目检索、图谱、知识、记忆与删除隔离。
package isolation

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"repo-wiki/internal/storage"
)

func TestMCPContextAndGraphIsolated(t *testing.T) {
	f := newFixture(t)
	client := newMCPClient(t, f.dataDir)
	repoA := newRepoDir(t, "repo-a")
	repoB := newRepoDir(t, "repo-b")
	writeFile(t, repoA, "src/shared.go", "package main\n// alphaonly 仅甲项目。\nfunc AlphaMarker() {}\n")
	writeFile(t, repoB, "src/shared.go", "package main\n// betaonly 仅乙项目。\nfunc BetaMarker() {}\n")
	idA := client.initProject(repoA)
	idB := client.initProject(repoB)
	if idA == idB {
		t.Fatal("两个仓库必须得到不同 project_id")
	}
	client.mustCall("kb_project", map[string]any{"action": "scan", "project_id": idA})
	client.mustCall("kb_project", map[string]any{"action": "scan", "project_id": idB})
	client.mustCall("kb_knowledge_write", map[string]any{
		"project_id": idA, "kind": "card", "path": "alpha.md", "title": "甲项目说明",
		"content": "alpha 专属标记内容", "source_files": []string{"src/shared.go"},
	})
	client.mustCall("kb_knowledge_write", map[string]any{
		"project_id": idB, "kind": "card", "path": "beta.md", "title": "乙项目说明",
		"content": "beta 专属标记内容", "source_files": []string{"src/shared.go"},
	})
	if got := client.contextKnowledge(idA, "beta 专属标记内容"); len(got) != 0 {
		t.Fatalf("A 项目上下文不应命中 B 项目独有内容: %+v", got)
	}
	if got := client.contextKnowledge(idB, "alpha 专属标记内容"); len(got) != 0 {
		t.Fatalf("B 项目上下文不应命中 A 项目独有内容: %+v", got)
	}
	gotA := client.contextKnowledge(idA, "alpha 专属标记内容")
	if len(gotA) == 0 {
		t.Fatal("A 项目应命中自己的内容")
	}
	if text := toJSONText(gotA); strings.Contains(text, "beta.md") || strings.Contains(text, "乙项目说明") {
		t.Fatalf("A 项目命中结果混入 B 项目知识: %s", text)
	}
	nodesA := client.graphNodes(idA, "AlphaMarker")
	if len(nodesA) == 0 {
		t.Fatal("A 项目图谱应包含 AlphaMarker")
	}
	for _, raw := range nodesA {
		m, _ := raw.(map[string]any)
		if m["path"] != "src/shared.go" {
			t.Fatalf("A 项目图谱出现非本项目路径: %+v", m)
		}
	}
	if nodes := client.graphNodes(idB, "AlphaMarker"); len(nodes) != 0 {
		t.Fatalf("B 项目图谱不得看到 A 项目节点: %+v", nodes)
	}
	if nodes := client.graphNodes(idA, "BetaMarker"); len(nodes) != 0 {
		t.Fatalf("A 项目图谱不得看到 B 项目节点: %+v", nodes)
	}
}

func TestMCPKnowledgeAndMemoryIsolated(t *testing.T) {
	f := newFixture(t)
	client := newMCPClient(t, f.dataDir)
	repoA := newRepoDir(t, "repo-a")
	repoB := newRepoDir(t, "repo-b")
	idA := client.initProject(repoA)
	idB := client.initProject(repoB)
	// 两个项目写入相同相对路径的卡片，内容互不相同。
	for _, item := range []struct{ id, title, content string }{
		{idA, "甲卡片", "alpha 隔离内容"},
		{idB, "乙卡片", "beta 隔离内容"},
	} {
		client.mustCall("kb_knowledge_write", map[string]any{
			"project_id": item.id, "kind": "card", "path": "same/card.md",
			"title": item.title, "content": item.content, "source_files": []string{"main.go"},
		})
	}
	gotA := client.contextKnowledge(idA, "alpha 隔离内容")
	if len(gotA) == 0 || !strings.Contains(toJSONText(gotA), "甲卡片") || strings.Contains(toJSONText(gotA), "乙卡片") {
		t.Fatalf("A 项目上下文知识串库: %s", toJSONText(gotA))
	}
	gotB := client.contextKnowledge(idB, "beta 隔离内容")
	if len(gotB) == 0 || !strings.Contains(toJSONText(gotB), "乙卡片") || strings.Contains(toJSONText(gotB), "甲卡片") {
		t.Fatalf("B 项目上下文知识串库: %s", toJSONText(gotB))
	}
	// 磁盘上的知识文件必须落在各自项目目录。
	for _, item := range []struct{ id, want, bad string }{
		{idA, "alpha 隔离内容", "beta 隔离内容"},
		{idB, "beta 隔离内容", "alpha 隔离内容"},
	} {
		path := filepath.Join(f.dataDir, "projects", item.id, "knowledge", "card", "same", "card.md")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("项目 %s 知识文件不存在: %v", item.id, err)
		}
		body := string(data)
		if !strings.Contains(body, item.want) || strings.Contains(body, item.bad) {
			t.Fatalf("项目 %s 知识文件被串写: %s", item.id, body)
		}
	}
	// 记忆隔离：各写各的、互不可读；全局记忆默认拒绝。
	client.mustCall("kb_memory", map[string]any{"project_id": idA, "action": "write", "topic": "约定", "content": "甲项目记忆"})
	client.mustCall("kb_memory", map[string]any{"project_id": idB, "action": "write", "topic": "约定", "content": "乙项目记忆"})
	memA := client.mustCall("kb_memory", map[string]any{"project_id": idA, "action": "read"})
	memB := client.mustCall("kb_memory", map[string]any{"project_id": idB, "action": "read"})
	if !strings.Contains(memA, "甲项目记忆") || strings.Contains(memA, "乙项目记忆") {
		t.Fatalf("A 项目记忆串库: %s", memA)
	}
	if !strings.Contains(memB, "乙项目记忆") || strings.Contains(memB, "甲项目记忆") {
		t.Fatalf("B 项目记忆串库: %s", memB)
	}
	for _, id := range []string{idA, idB} {
		for _, action := range []string{"read", "write"} {
			args := map[string]any{"project_id": id, "action": action, "scope": "global", "topic": "t", "content": "c"}
			if _, isErr := client.call("kb_memory", args); !isErr {
				t.Fatalf("项目 %s 的全局记忆 %s 必须被拒绝", id, action)
			}
		}
	}
}

func TestMCPChangesAndDeleteIsolated(t *testing.T) {
	repoA := newGitRepo(t, "repo-a")
	repoB := newGitRepo(t, "repo-b")
	f := newFixture(t)
	client := newMCPClient(t, f.dataDir)
	idA := client.initProject(repoA)
	idB := client.initProject(repoB)
	writeFile(t, repoA, "a-only.go", "package main\nfunc AOnly() {}\n")
	writeFile(t, repoB, "b-only.go", "package main\nfunc BOnly() {}\n")
	outA := client.mustCall("kb_changes", map[string]any{"project_id": idA, "action": "detect"})
	outB := client.mustCall("kb_changes", map[string]any{"project_id": idB, "action": "detect"})
	if !strings.Contains(outA, "a-only.go") || strings.Contains(outA, "b-only.go") {
		t.Fatalf("A 项目变更检测串库: %s", outA)
	}
	if !strings.Contains(outB, "b-only.go") || strings.Contains(outB, "a-only.go") {
		t.Fatalf("B 项目变更检测串库: %s", outB)
	}
	// 删除 A 项目不得影响 B 项目数据，且 A 不得再被访问。
	client.mustCall("kb_knowledge_write", map[string]any{"project_id": idB, "kind": "card", "path": "b.md", "title": "乙", "content": "beta 保留内容"})
	if err := f.reg.DeleteProject(idA); err != nil {
		t.Fatal(err)
	}
	if _, isErr := client.call("kb_project", map[string]any{"action": "status", "project_id": idA}); !isErr {
		t.Fatal("已删除项目应无法访问")
	}
	if _, isErr := client.call("kb_context", map[string]any{"project_id": idA, "query": "beta 保留内容"}); !isErr {
		t.Fatal("已删除项目上下文应返回错误")
	}
	if got := client.contextKnowledge(idB, "beta 保留内容"); len(got) == 0 {
		t.Fatal("删除 A 项目后 B 项目知识不应丢失")
	}
	// A 重新初始化得到新 project_id，且看不到旧项目数据。
	newA := client.initProject(repoA)
	if newA == idA {
		t.Fatal("重新初始化应生成新 project_id")
	}
	if _, isErr := client.call("kb_project", map[string]any{"action": "status", "project_id": idA}); !isErr {
		t.Fatal("旧 project_id 删除后仍可访问")
	}
	if _, err := storage.OpenProjectStore(f.dataDir, newA); err != nil {
		t.Fatalf("新项目库应可打开: %v", err)
	}
}

// toJSONText 把上下文知识条目压成文本做串库关键字检查。
func toJSONText(items []map[string]any) string {
	var sb strings.Builder
	for _, item := range items {
		for _, v := range item {
			sb.WriteString(strings.TrimSpace(toString(v)))
			sb.WriteString(" ")
		}
	}
	return sb.String()
}

func toString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	default:
		return ""
	}
}
