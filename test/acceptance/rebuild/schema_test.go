// schema_test 黑盒验收：9 个公开工具的入参 schema 与基线一致（不得改名或增删字段）。
package acceptance

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	gomcp "github.com/modelcontextprotocol/go-sdk/mcp"

	wikimcp "repo-wiki/internal/mcp"
)

func canonicalSchema(t *testing.T) string {
	t.Helper()
	e := newEnv(t)
	list, err := e.cs.ListTools(context.Background(), &gomcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]any, len(list.Tools))
	names := make([]string, 0, len(list.Tools))
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
		byName[tool.Name] = map[string]any{
			"description": tool.Description,
			"inputSchema": tool.InputSchema,
		}
	}
	sort.Strings(names)
	doc := map[string]any{"tools": byName, "names": names}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw) + "\n"
}

func TestToolSchemaStable(t *testing.T) {
	got := canonicalSchema(t)
	goldenPath := filepath.Join("testdata", "tool_schema.golden.json")
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.MkdirAll("testdata", 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(goldenPath, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("读取工具 schema 基线失败: %v", err)
	}
	if got != strings.ReplaceAll(string(want), "\r\n", "\n") {
		t.Fatalf("工具名或参数 schema 发生变化，违反验收要求。\n=== 当前 ===\n%s\n=== 基线 ===\n%s", got, string(want))
	}
	wantNames := []string{"kb_changes", "kb_context", "kb_graph", "kb_index", "kb_knowledge_write",
		"kb_maintenance", "kb_memory", "kb_project", "kb_session_close"}
	var parsed struct {
		Names []string `json:"names"`
	}
	if err := json.Unmarshal(want, &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Names) != len(wantNames) {
		t.Fatalf("公开工具数应为 %d，实际 %d", len(wantNames), len(parsed.Names))
	}
	for i, name := range wantNames {
		if parsed.Names[i] != name {
			t.Fatalf("工具名基线不对: 期望 %v，实际 %v", wantNames, parsed.Names)
		}
	}
	_ = wikimcp.Deps{}
}
