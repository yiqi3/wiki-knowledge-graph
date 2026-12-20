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
