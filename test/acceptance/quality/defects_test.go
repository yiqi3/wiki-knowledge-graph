package qualityaccept

import "testing"

func TestSmallCorpusExactSymbols(t *testing.T) {
	for _, files := range []map[string]string{
		{"a.go": "package main\nfunc Alpha() {}\n"},
		{"a.go": "package main\nfunc Alpha() {}\n", "b.go": "package main\nfunc Beta() {}\n"},
	} {
		env := newProject(t, files)
		resp := ask(t, env.store, "Alpha", false)
		if paths := pathsOf(resp); len(paths) != 1 || paths[0] != "a.go" || resp.Gaps.Status == "blocked" {
			t.Fatalf("%d 篇文档时未命中唯一定义: %v %+v", len(files), paths, resp.Gaps)
		}
	}
}

func TestNaturalLanguageRecall(t *testing.T) {
	env := newProject(t, merge(fillerDocs(8), sampleRepo()))
	resp := ask(t, env.store, "配置在哪里定义", false)
	for _, p := range pathsOf(resp) {
		if p == "config/config.go" {
			return
		}
	}
	t.Fatalf("问句应命中配置文件: %v", pathsOf(resp))
}

func TestUnknownIdentifierIsRequired(t *testing.T) {
	env := newProject(t, sampleRepo())
	for _, query := range []string{"MissingOnly 配置在哪里定义？", "谁调用 MissingOnly 校验密码？", "谁调用 Login？"} {
		if got := ask(t, env.store, query, true); len(got.Knowledge) > 0 || got.Gaps.Status != "blocked" {
			t.Fatalf("缺少符号或调用证据，不应召回只匹配通用词的文件: %q %v", query, pathsOf(got))
		}
	}
}

func TestCallChainExpandsOneHop(t *testing.T) {
	env := newProject(t, map[string]string{
		"one.go":   "package p\n// Start 执行出库操作。\nfunc Start(){ Next() }",
		"two.go":   "package p\nfunc Next(){ Last() }",
		"three.go": "package p\nfunc Last(){}",
	})
	resp := ask(t, env.store, "出库操作的调用链是什么？", false)
	paths := pathsOf(resp)
	if len(paths) != 2 || paths[0] != "one.go" || paths[1] != "two.go" {
		t.Fatalf("应只补充直接调用目标: %v", paths)
	}
}

func TestConfigFieldAliases(t *testing.T) {
	env := newProject(t, map[string]string{
		"server.go": "package app\ntype Settings struct { AuthToken string; CacheTimeout int }",
		"readme.md": "缓存和认证的使用说明",
	})
	paths := pathsOf(ask(t, env.store, "认证令牌和缓存超时在哪里定义？", false))
	if len(paths) != 1 || paths[0] != "server.go" {
		t.Fatalf("技术词应匹配英文配置字段: %v", paths)
	}
}

func TestQualifiedCaller(t *testing.T) {
	env := newProject(t, map[string]string{
		"lib.go":       "package lib\nfunc Update(){}",
		"main.go":      "package main\nfunc main(){lib.Update()}",
		"main_test.go": "package main\nfunc TestUpdate(){lib.Update()}",
	})
	for _, test := range []struct {
		query string
		count int
	}{
		{"谁调用 lib.Update？", 1},
		{"谁调用 other.Update？", 0},
		{"哪些测试调用 lib.Update？", 2},
	} {
		paths := pathsOf(ask(t, env.store, test.query, false))
		if len(paths) != test.count {
			t.Fatalf("%s: %v", test.query, paths)
		}
	}
}
