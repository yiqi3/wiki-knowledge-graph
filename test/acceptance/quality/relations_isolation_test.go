// relations_isolation_test 独立核对结构关系与跨项目错误命中口径。
package qualityaccept

import (
	"fmt"
	"testing"

	"repo-wiki/internal/graph"
)

func fillerDocs(n int) map[string]string {
	files := make(map[string]string, n)
	for i := 0; i < n; i++ {
		files[fmt.Sprintf("mod/filler%d.go", i)] = fmt.Sprintf("package mod\n// Filler%d 填充模块。\nfunc Filler%d() int { return %d }\n", i, i, i)
	}
	return files
}

// TestStructureRelationAccuracy 核对静态调用关系：真实调用应命中，非静态证据不得标 confirmed。
func TestStructureRelationAccuracy(t *testing.T) {
	files := map[string]string{
		"auth/password.go": "package auth\nfunc verifyPassword() bool { return true }\n",
		"auth/login.go":    "package auth\nfunc Login() bool { return verifyPassword() }\n",
	}
	env := newProject(t, files)
	_, edges, err := graph.QueryNeighbors(env.store, "verifyPassword", 1)
	if err != nil {
		t.Fatal(err)
	}
	foundCall := false
	for _, e := range edges {
		if e.RelType == "calls" && e.EvidenceType == "static_analysis" {
			foundCall = true
		}
	}
	if !foundCall {
		t.Fatalf("应识别 Login -> verifyPassword 的静态调用边: %+v", edges)
	}
	for _, e := range edges {
		if e.Confidence == "confirmed" && e.EvidenceType != "static_analysis" {
			t.Fatalf("非静态证据不得标 confirmed: %+v", e)
		}
	}
}

// TestCharacterize_ContextRelationsMissSymbol 上下文关系段用小写关键词匹配 camelCase 图谱节点名，预期命中失败。
// 当前行为刻画：修复后本测试失败并提示更新报告。
func TestCharacterize_ContextRelationsMissSymbol(t *testing.T) {
	files := map[string]string{
		"auth/password.go": "package auth\nfunc verifyPassword() bool { return true }\n",
		"auth/login.go":    "package auth\nfunc Login() bool { return verifyPassword() }\n",
	}
	env := newProject(t, files)
	resp := ask(t, env.store, "verifyPassword 调用关系", true)
	if len(resp.Relations.Items) > 0 {
		t.Fatalf("缺陷可能已修复：关系段已命中 verifyPassword，请更新 docs/verification/quality.md")
	}
	// 图谱确实存在静态调用边，但关系段未取到。
	_, edges, err := graph.QueryNeighbors(env.store, "verifyPassword", 1)
	if err != nil || len(edges) == 0 {
		t.Fatalf("前置条件不成立：图谱应有 verifyPassword 的边，err=%v edges=%d", err, len(edges))
	}
	t.Logf("缺陷复现：关键词=%v（已小写化），图谱节点名为 verifyPassword，GraphNeighbors 精确匹配失败，关系段为空", resp.Task.Keywords)
}

// TestCrossProjectNoLeak 两个项目使用相同文件与符号名，查询只能命中本项目。
func TestCrossProjectNoLeak(t *testing.T) {
	a := newProject(t, merge(fillerDocs(8), map[string]string{
		"config/config.go": "package config\n// AlphaOnly 仅 A 项目的配置。\nfunc AlphaOnly() int { return 1 }\n",
		"shared.go":        "package main\n// shared 共享函数占位。\nfunc shared() {}\n",
	}))
	b := newProject(t, merge(fillerDocs(8), map[string]string{
		"config/config.go": "package config\n// BetaOnly 仅 B 项目的配置。\nfunc BetaOnly() int { return 2 }\n",
		"shared.go":        "package main\n// shared 共享函数占位。\nfunc shared() {}\n",
	}))
	if a.id == b.id {
		t.Fatal("两个项目必须有不同的 project_id")
	}
	for _, p := range pathsOf(ask(t, a.store, "BetaOnly 配置", false)) {
		t.Fatalf("A 项目不应命中 B 独有内容: %s", p)
	}
	for _, p := range pathsOf(ask(t, b.store, "AlphaOnly 配置", false)) {
		t.Fatalf("B 项目不应命中 A 独有内容: %s", p)
	}
	for _, env := range []projectEnv{a, b} {
		paths := pathsOf(ask(t, env.store, "shared 共享函数", false))
		if len(paths) == 0 {
			t.Fatalf("项目 %s 应命中同名函数文件", env.id)
		}
		for _, p := range paths {
			if p != "shared.go" {
				t.Fatalf("项目 %s 出现非预期路径: %v", env.id, paths)
			}
		}
	}
}

func merge(a, b map[string]string) map[string]string {
	for k, v := range b {
		a[k] = v
	}
	return a
}
