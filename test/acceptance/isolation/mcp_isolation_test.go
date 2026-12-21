// mcp_isolation_test 通过真实 MCP 工具入口验证跨项目检索、图谱、知识与记忆隔离。
package isolationaccept

import (
	"path/filepath"
	"strings"
	"testing"

	"repo-wiki/internal/storage"
)

func TestMCPContextAndGraphNoCrossProjectLeak(t *testing.T) {
	dataDir := t.TempDir()
	client := newMCPClient(t, dataDir)
	repoA := fakeRepo(t, map[string]string{"shared.go": "package main\n// AlphaMarker 仅甲项目。\n// AlphaMarker 负责甲项目的数据汇总、权限校验与审计记录。\n// 调用 AlphaMarker 的入口在 AlphaMarker 流程中。\nfunc AlphaMarker() {}" + "\n"})
	repoB := fakeRepo(t, map[string]string{"shared.go": "package main\n// BetaMarker 仅乙项目。\n// BetaMarker 负责乙项目的数据汇总、权限校验与审计记录。\n// 调用 BetaMarker 的入口在 BetaMarker 流程中。\nfunc BetaMarker() {}" + "\n"})
	idA := initMCPProject(t, client, repoA)
	idB := initMCPProject(t, client, repoB)
	if idA == idB {
		t.Fatal("两个仓库必须得到不同 project_id")
	}
	client.mustCall("kb_project", map[string]any{"action": "scan", "project_id": idA})
	client.mustCall("kb_project", map[string]any{"action": "scan", "project_id": idB})
	client.mustCall("kb_knowledge_write", map[string]any{
		"project_id": idA, "kind": "card", "path": "alpha.md", "title": "甲项目说明",
		"content": "alpha 专属标记内容", "source_files": []string{"shared.go"},
	})
	client.mustCall("kb_knowledge_write", map[string]any{
		"project_id": idB, "kind": "card", "path": "beta.md", "title": "乙项目说明",
		"content": "beta 专属标记内容", "source_files": []string{"shared.go"},
	})
	// 检索隔离：查对方独有词不得命中。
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
	if strings.Contains(toText(gotA), "beta.md") {
		t.Fatalf("A 项目命中结果混入 B 项目知识: %+v", gotA)
	}
	// 图谱隔离：同名节点只能查到本项目节点。
	nodesA := client.graphNodes(idA, "AlphaMarker")
	if len(nodesA) == 0 {
		t.Fatal("A 项目图谱应包含 AlphaMarker")
	}
	for _, raw := range nodesA {
		m, _ := raw.(map[string]any)
		if m["path"] != "shared.go" {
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
	dataDir := t.TempDir()
	client := newMCPClient(t, dataDir)
	repoA := fakeRepo(t, map[string]string{"main.go": "package main\nfunc A() {}\n"})
	repoB := fakeRepo(t, map[string]string{"main.go": "package main\nfunc B() {}\n"})
	idA := initMCPProject(t, client, repoA)
	idB := initMCPProject(t, client, repoB)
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
	if len(gotA) == 0 || !strings.Contains(toText(gotA), "甲卡片") || strings.Contains(toText(gotA), "乙卡片") {
		t.Fatalf("A 项目上下文知识串库: %+v", gotA)
	}
	gotB := client.contextKnowledge(idB, "beta 隔离内容")
	if len(gotB) == 0 || !strings.Contains(toText(gotB), "乙卡片") || strings.Contains(toText(gotB), "甲卡片") {
		t.Fatalf("B 项目上下文知识串库: %+v", gotB)
	}
	// 记忆隔离：各写各的，互不可读；全局记忆默认拒绝。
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
	// 磁盘文件也必须落在各自项目目录，不能共用一份。
	for _, item := range []struct{ repo, want, bad string }{{repoA, "alpha 隔离内容", "beta 隔离内容"}, {repoB, "beta 隔离内容", "alpha 隔离内容"}} {
		path := filepath.Join(storage.ProjectDataDir(item.repo), "knowledge", "card", "same", "card.md")
		body := readFile(t, path)
		if !strings.Contains(body, item.want) || strings.Contains(body, item.bad) {
			t.Fatalf("项目 %s 知识文件被串写: %s", item.repo, body)
		}
	}
}

func TestMCPChangesAndDeleteIsolation(t *testing.T) {
	ra := newGitRepo(t, map[string]string{"main.go": "package main\nfunc A() {}\n"})
	rb := newGitRepo(t, map[string]string{"main.go": "package main\nfunc B() {}\n"})
	dataDir := t.TempDir()
	client := newMCPClient(t, dataDir)
	idA := initMCPProject(t, client, ra.dir)
	idB := initMCPProject(t, client, rb.dir)
	writeFile(t, ra.dir, "a-only.go", "package main\nfunc AOnly() {}\n")
	writeFile(t, rb.dir, "b-only.go", "package main\nfunc BOnly() {}\n")
	outA := client.mustCall("kb_changes", map[string]any{"project_id": idA, "action": "detect"})
	outB := client.mustCall("kb_changes", map[string]any{"project_id": idB, "action": "detect"})
	if !strings.Contains(outA, "a-only.go") || strings.Contains(outA, "b-only.go") {
		t.Fatalf("A 项目变更检测串库: %s", outA)
	}
	if !strings.Contains(outB, "b-only.go") || strings.Contains(outB, "a-only.go") {
		t.Fatalf("B 项目变更检测串库: %s", outB)
	}
	// 删除 A 项目不得影响 B 项目数据。
	client.mustCall("kb_knowledge_write", map[string]any{"project_id": idB, "kind": "card", "path": "b.md", "title": "乙", "content": "beta 保留内容"})
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	if err := reg.DeleteProject(idA); err != nil {
		t.Fatal(err)
	}
	if _, isErr := client.call("kb_project", map[string]any{"action": "status", "project_id": idA}); !isErr {
		t.Fatal("已删除项目应无法访问")
	}
	if got := client.contextKnowledge(idB, "beta 保留内容"); len(got) == 0 {
		t.Fatal("删除 A 项目后 B 项目知识不应丢失")
	}
}
