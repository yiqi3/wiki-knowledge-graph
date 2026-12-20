package qualityaccept

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	ctxeng "repo-wiki/internal/context"
)

// 同时索引真实的命令、工具、存储和文档，避免只有正确源码的极小夹具掩盖误命中。
func operationSources(t *testing.T) map[string]string {
	t.Helper()
	root := filepath.Join("..", "..", "..")
	paths := []string{"go.mod", "README.md", "AGENTS.md", "docs/architecture/REPO-WIKI-2.0.md", "docs/architecture/REPO-WIKI-2.0/README.md"}
	for _, folder := range []string{"internal/mcp", "internal/storage", "internal/cmd", "internal/graph", "internal/security"} {
		files, err := os.ReadDir(filepath.Join(root, folder))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if strings.HasSuffix(file.Name(), ".go") {
				paths = append(paths, folder+"/"+file.Name())
			}
		}
	}
	src := map[string]string{}
	for _, p := range paths {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil {
			t.Fatal(err)
		}
		src[p] = string(b)
	}
	return src
}

func TestRepoOperationEvidence(t *testing.T) {
	env := newProject(t, operationSources(t))
	for _, tc := range []struct {
		q     string
		files []string
	}{
		{"kb_session_close 的工具参数和用法在哪里定义？", []string{"internal/mcp/inputs.go", "internal/mcp/session_close_tool.go", "internal/mcp/tools.go"}},
		{"kb_context 的入参定义和处理函数在哪里？", []string{"internal/mcp/context_tool.go", "internal/mcp/inputs.go", "internal/mcp/tools.go"}},
		{"kb_index 注册时绑定了哪个处理器？", []string{"internal/mcp/index_tool.go", "internal/mcp/tools.go"}},
		{"task_usage 的写入和读取在哪里？", []string{"internal/storage/usage.go"}},
		{"task_usage.gap_found 字段在哪里写入和读取？", []string{"internal/storage/usage.go"}},
		{"Where does SQL read the TASK_USAGE.GAP_FOUND column?", []string{"internal/storage/usage.go"}},
		{"哪些文件定义了 doc_versions 表？", []string{"internal/storage/schema.go"}},
	} {
		r := ask(t, env.store, tc.q, false)
		got := pathsOf(r)
		for _, k := range r.Knowledge {
			if !strings.Contains(k.Why, "行") || len(k.Excerpt) == 0 {
				t.Errorf("%s 缺少证据 %s %s", tc.q, k.Path, k.Why)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, tc.files) {
			t.Errorf("%s 命中 %v，期望 %v", tc.q, got, tc.files)
		}
	}
	r, err := ctxeng.New(env.store, ctxeng.DefaultOptions()).Build(context.Background(), ctxeng.Request{
		Query: "kb_session_close 的工具参数在哪里？", Scope: "path:internal/mcp/tools.go",
	})
	if err != nil || !slices.Equal(pathsOf(r), []string{"internal/mcp/tools.go"}) || !strings.Contains(r.Knowledge[0].Why, "静态注册名") || r.Gaps.Status != "partial" || r.Gaps.Reason != "registration_incomplete" {
		t.Fatal(err, pathsOf(r))
	}
}

func TestBoundNameSurvivesIncrementalChanges(t *testing.T) {
	env := newProject(t, map[string]string{
		"server/start.go":   "package server\nfunc Register(){addTool(&Tool{Name:\"report_rows\"},collectRows)}",
		"server/rows.go":    "package server\nfunc collectRows(opts QueryArgs){}",
		"server/query.go":   "package server\ntype QueryArgs struct{}",
		"unrelated/copy.go": "package unrelated\nfunc collectRows(opts QueryArgs){}\ntype QueryArgs struct{}",
	})
	q := "report_rows 工具的参数和处理函数在哪里？"
	check := func(want []string) {
		t.Helper()
		r := ask(t, env.store, q, false)
		if (r.Gaps.Status == "partial") != (len(want) == 1) {
			t.Fatal(r.Gaps)
		}
		got := pathsOf(r)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Fatal(got, want)
		}
	}
	check([]string{"server/query.go", "server/rows.go", "server/start.go"})
	writeRepoFile(t, env.repo, "server/rows.go", "package server\nfunc renamed(){}")
	if _, err := syncProject(t, env.store, env.repo); err != nil {
		t.Fatal(err)
	}
	check([]string{"server/start.go"})
}

func TestMoveBoundHandlerInRealProject(t *testing.T) {
	src := operationSources(t)
	env := newProject(t, src)
	const old = "internal/mcp/index_tool.go"
	const moved = "internal/mcp/reindex_tool.go"
	src[moved] = src[old]
	delete(src, old)
	if err := os.Rename(filepath.Join(env.repo, old), filepath.Join(env.repo, moved)); err != nil {
		t.Fatal(err)
	}
	if _, err := syncProject(t, env.store, env.repo); err != nil {
		t.Fatal(err)
	}
	rebuilt := newProject(t, src)
	const query = "kb_index 的处理器和入参在哪里声明？"
	for _, e := range []projectEnv{env, rebuilt} {
		r := ask(t, e.store, query, false)
		got := pathsOf(r)
		slices.Sort(got)
		if r.Gaps.Status != "ok" || !slices.Equal(got, []string{"internal/mcp/inputs.go", moved, "internal/mcp/tools.go"}) {
			t.Errorf("移动后引用 %v，缺口 %+v", got, r.Gaps)
		}
	}
}

func TestAmbiguousRegistrationDoesNotGuess(t *testing.T) {
	const binder = "package api\nfunc init(){register(Spec{Name:\"run_action\"},run)}"
	env := newProject(t, map[string]string{
		"first/main.go": binder, "second/main.go": binder,
		"first/run.go":  "package api\nfunc run(in RunInput){}",
		"second/run.go": "package api\nfunc run(in RunInput){}",
	})
	r := ask(t, env.store, "run_action 的处理函数在哪里？", false)
	if !slices.Equal(pathsOf(r), []string{"first/main.go", "second/main.go"}) || r.Gaps.Status != "partial" {
		t.Fatal(pathsOf(r), r.Gaps)
	}
}
