package qualityaccept

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	ctxeng "repo-wiki/internal/context"
)

// 保留原题和原答案，另用当前源码检查事务拆分后的真实调用位置。
func currentSources(t *testing.T) projectEnv {
	t.Helper()
	files := map[string]string{"go.mod": "module repo-wiki\n"}
	for _, file := range strings.Fields(`
        incremental/sync incremental/docs lifecycle/status lifecycle/rollback lifecycle/write lifecycle/cleanup
        storage/docs storage/lifecycle_store storage/transaction storage/files storage/identity storage/store
        migrate/io migrate/modules migrate/docs migrate/import migrate/memory
        mcp/helpers mcp/knowledge_tool mcp/changes_tool mcp/index_tool mcp/other_tools mcp/project_tool mcp/context_tool mcp/memory_tool
        security/path graph/index scanner/git cmd/files
    `) {
		name := "internal/" + file + ".go"
		data, err := os.ReadFile(filepath.Join("..", "..", "..", filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = string(data)
	}
	return newProject(t, files)
}

func TestCurrentDirectEdges(t *testing.T) {
	env := currentSources(t)
	nodes, err := env.store.ListGraphNodes()
	if err != nil {
		t.Fatal(err)
	}
	edges, err := env.store.ListGraphEdges()
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, n := range nodes {
		names[n.ID] = n.Name
	}
	calls := map[string]bool{}
	for _, e := range edges {
		if e.RelType == "calls" && e.EvidenceType == "static_analysis" {
			calls[names[e.Src]+"->"+names[e.Dst]] = true
		}
	}
	for _, pair := range []string{"Sync->syncEntries", "syncEntries->applyFilesAndDocs", "applyFilesAndDocs->UpsertDocs", "MarkPossiblyStale->markStale", "markStale->AppendLog"} {
		if !calls[pair] {
			t.Errorf("缺少直接调用 %s", pair)
		}
	}
	for _, pair := range []string{"Sync->UpsertDocs", "MarkPossiblyStale->AppendLog"} {
		if calls[pair] {
			t.Errorf("把间接调用识别为直接调用 %s", pair)
		}
	}
}

// 这些符号在样本中均有至少五个定义或直接调用文件。缺失位置和重复文件均记为未命中。
func TestPrecisionFiveCurrentSources(t *testing.T) {
	env := currentSources(t)
	engine := ctxeng.New(env.store, ctxeng.DefaultOptions())
	cases := []struct{ query, paths string }{
		{"ResolveInside", "security/path incremental/docs migrate/modules migrate/import migrate/docs migrate/memory lifecycle/cleanup graph/index scanner/git mcp/memory_tool"},
		{"ResolveForWrite", "security/path migrate/import migrate/docs migrate/memory mcp/knowledge_tool mcp/memory_tool"},
		{"UpsertDocs", "storage/docs incremental/sync lifecycle/rollback lifecycle/write migrate/io"},
		{"openProject", "mcp/helpers mcp/knowledge_tool mcp/changes_tool mcp/context_tool mcp/index_tool mcp/project_tool mcp/other_tools mcp/memory_tool"},
		{"WithContext", "storage/transaction cmd/files mcp/knowledge_tool mcp/changes_tool mcp/context_tool mcp/index_tool mcp/project_tool mcp/other_tools mcp/memory_tool"},
	}
	total := 0
	for _, c := range cases {
		want := map[string]bool{}
		for _, path := range strings.Fields(c.paths) {
			want["internal/"+path+".go"] = true
		}
		resp, err := engine.Build(context.Background(), ctxeng.Request{Query: c.query, MaxItems: 5})
		if err != nil {
			t.Fatal(err)
		}
		hits := 0
		for _, path := range pathsOf(resp) {
			if want[path] {
				hits++
				delete(want, path)
			}
		}
		t.Logf("%s %d/5 %v", c.query, hits, pathsOf(resp))
		total += hits
	}
	if total*100 < 85*5*len(cases) {
		t.Errorf("固定分母精度低于 85%%，命中 %d/%d", total, 5*len(cases))
	}
}
