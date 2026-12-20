package qualityaccept

import (
	"context"
	"slices"
	"testing"

	ctxeng "repo-wiki/internal/context"
)

func TestQueriesWithDeclaredNames(t *testing.T) {
	env := newProject(t, map[string]string{
		"model.go": `package p
type BatchOptions struct { Size int ` + "`yaml:\"batch_size\"`" + ` }
`,
		"reader.go":   "package p\nfunc ReadBatch(opt BatchOptions){}",
		"job.go":      "package p\nfunc Dispatch(){ReadBatch(BatchOptions{})}",
		"job_test.go": "package p\nfunc TestDispatch(){ReadBatch(BatchOptions{})}",
		"notes.go":    "package p\n// BatchOptions 只是示例注释。\nvar NextBatchOptions = \"ReadBatch\"",
	})
	for _, tc := range []struct {
		query string
		paths []string
	}{
		{"BatchOptions 在哪里定义？", []string{"model.go"}},
		{"batch_size 配置在哪里定义？", []string{"model.go"}},
		{"哪些非测试文件定义或使用 BatchOptions？", []string{"job.go", "model.go", "reader.go"}},
		{"ReadBatch 和 Dispatch 分别在哪里实现？", []string{"job.go", "reader.go"}},
		{"文档里谁调用 ReadBatch？", []string{"job.go"}},
		{"Which files reference BatchOptions?", []string{"job.go", "model.go", "reader.go"}},
		{"Where is ReadBatch defined?", []string{"reader.go"}},
	} {
		got := pathsOf(ask(t, env.store, tc.query, false))
		slices.Sort(got)
		if !slices.Equal(got, tc.paths) {
			t.Errorf("%s 命中 %v，期望 %v", tc.query, got, tc.paths)
		}
	}
	engine := ctxeng.New(env.store, ctxeng.DefaultOptions())
	resp, err := engine.Build(context.Background(), ctxeng.Request{Query: "BatchOptions 定义在哪？", Scope: "path:job.go"})
	if err != nil || len(resp.Knowledge) != 0 {
		t.Fatalf("范围内只有引用 %v %v", pathsOf(resp), err)
	}
}

func TestMultiNameUsesImportEvidence(t *testing.T) {
	env := newProject(t, map[string]string{
		"a/other.go": "package a\ntype Payload struct{}",
		"b/model.go": "package b\ntype Payload struct{}",
		"job.go":     "package job\nimport model \"sample/b\"\nfunc Apply(data model.Payload){}",
	})
	e := ctxeng.New(env.store, ctxeng.DefaultOptions())
	r, err := e.Build(context.Background(), ctxeng.Request{Query: "Apply 和 Payload 的定义各在哪里？", MaxItems: 2})
	if err != nil {
		t.Fatal(err)
	}
	paths := pathsOf(r)
	if len(paths) < 2 || paths[0] != "b/model.go" || paths[1] != "job.go" {
		t.Fatal(paths)
	}
}

func TestConceptTranslationWithScope(t *testing.T) {
	env := newProject(t, map[string]string{
		"api/all.go":           "package api\nfunc CacheRemote(){}\nfunc LogRemote(){}",
		"worker/evict.go":      "package worker\nfunc CacheEvict(){}",
		"worker/trace.go":      "package worker\nfunc LogEvent(){}",
		"worker/debug_test.go": "package worker\nfunc LogDebug(){}",
		"worker/other.go":      "package worker\nfunc Catalog(){}\nfunc News(){}",
	})
	e := ctxeng.New(env.store, ctxeng.DefaultOptions())
	for _, tc := range []struct {
		q    string
		want []string
	}{
		{"缓存、日志分别在哪里实现？", []string{"worker/evict.go", "worker/trace.go"}},
		{"MissingFeature 的缓存、日志分别在哪里实现？", nil},
		{"NO_SUCH_API 的缓存、日志分别在哪里实现？", nil},
	} {
		r, err := e.Build(context.Background(), ctxeng.Request{Query: tc.q, Scope: "path:worker"})
		if err != nil {
			t.Fatal(err)
		}
		got := pathsOf(r)
		slices.Sort(got)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s 命中 %v", tc.q, got)
		}
	}
	if hits, err := env.store.ConceptSymbols("new", 10); err != nil || len(hits) != 0 {
		t.Fatalf("词边界错误 %v %v", hits, err)
	}
	for _, bad := range []string{"", "X", "lo*", "cache?", "[a-z]"} {
		if hits, err := env.store.ConceptSymbols(bad, 5); err != nil || len(hits) > 0 {
			t.Fatal(bad, hits, err)
		}
	}
}

func TestActionAndObjectOnSameLine(t *testing.T) {
	env := newProject(t, map[string]string{
		"catalog.go": "package app\n// 读取商品库存失败。\nfunc Catalog(){}",
		"update.go":  "package app\n// 读取参数。\n// 更新商品库存。\nfunc Update(){}",
	})
	for q, want := range map[string]string{"从哪里读取商品库存？": "catalog.go", "在哪里更新商品库存？": "update.go"} {
		if got := pathsOf(ask(t, env.store, q, false)); !slices.Equal(got, []string{want}) {
			t.Errorf("%s 命中 %v", q, got)
		}
	}
}

func TestPartialNamedSources(t *testing.T) {
	env := newProject(t, map[string]string{
		"api/reader.go":    "package api\nfunc ReadPayload(){}",
		"api/worker.go":    "package api\nfunc RunJob(){}",
		"legacy/worker.go": "package legacy\nfunc RetiredJob(){}",
	})
	e := ctxeng.New(env.store, ctxeng.DefaultOptions())
	r, err := e.Build(context.Background(), ctxeng.Request{Scope: "path:api", Query: "ReadPayload、RetiredJob 和 RunJob 分别在哪里声明？"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.Task.RelatedSymbols, []string{"ReadPayload", "RunJob"}) ||
		!slices.Equal(pathsOf(r), []string{"api/reader.go", "api/worker.go"}) {
		t.Fatalf("%v %v", r.Task, pathsOf(r))
	}
	if r.Gaps.Status != "partial" || r.Gaps.Reason != "symbol_not_matched" || len(r.Gaps.Items) != 1 || r.Gaps.Items[0].Symbol != "RetiredJob" || r.Gaps.Items[0].Path != "" {
		t.Fatal(r.Gaps)
	}
	r, err = e.Build(context.Background(), ctxeng.Request{Scope: "path:api", Query: "Where are RetiredJob and MissingJob defined?"})
	if err != nil || len(r.Knowledge) != 0 || r.Gaps.Status != "blocked" {
		t.Fatal(err, r.Gaps)
	}
	r, err = e.Build(context.Background(), ctxeng.Request{Query: "MissingStore ReadPayload 的定义在哪？"})
	if err != nil || len(r.Knowledge) != 0 {
		t.Fatal(err, r.Gaps)
	}
}
