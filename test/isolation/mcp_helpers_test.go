// mcp_helpers_test 通过内存传输连接真实 MCP 服务器并封装工具调用辅助。
package isolation

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	gomcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"repo-wiki/internal/config"
	"repo-wiki/internal/mcp"
)

type mcpEnv struct {
	t  *testing.T
	cs *gomcp.ClientSession
}

// newMCPClient 启动与真实工具调用共用同一数据目录的内存 MCP 客户端。
func newMCPClient(t *testing.T, dataDir string) *mcpEnv {
	t.Helper()
	cfg := config.Default()
	cfg.DataDir = dataDir
	cfg.AuthToken = "isolation-test-token"
	srv, err := mcp.NewServer(mcp.Deps{Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	client := gomcp.NewClient(&gomcp.Implementation{Name: "isolation-test", Version: "0.1.0"}, nil)
	t1, t2 := gomcp.NewInMemoryTransports()
	ss, err := srv.Connect(context.Background(), t1, nil)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := client.Connect(context.Background(), t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close(); ss.Close() })
	return &mcpEnv{t: t, cs: cs}
}

// callRaw 不调用 t.Fatal，便于并发场景安全调用。
func (c *mcpEnv) callRaw(name string, args map[string]any) (string, bool, error) {
	res, err := c.cs.CallTool(context.Background(), &gomcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return "", false, err
	}
	var sb strings.Builder
	for _, content := range res.Content {
		if tc, ok := content.(*gomcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	return sb.String(), res.IsError, nil
}

func (c *mcpEnv) call(name string, args map[string]any) (string, bool) {
	c.t.Helper()
	text, isErr, err := c.callRaw(name, args)
	if err != nil {
		c.t.Fatalf("调用 %s 协议失败: %v", name, err)
	}
	return text, isErr
}

func (c *mcpEnv) mustCall(name string, args map[string]any) string {
	c.t.Helper()
	text, isErr := c.call(name, args)
	if isErr {
		c.t.Fatalf("调用 %s 返回错误: %s", name, text)
	}
	return text
}

func parseMap(t *testing.T, text string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("解析 JSON 对象失败: %v\n%s", err, text)
	}
	return out
}

func (c *mcpEnv) initProject(repo string) string {
	c.t.Helper()
	out := c.mustCall("kb_project", map[string]any{"action": "init", "repo_root": repo})
	id, _ := parseMap(c.t, out)["project_id"].(string)
	if id == "" {
		c.t.Fatalf("init 未返回 project_id: %s", out)
	}
	return id
}

func (c *mcpEnv) contextKnowledge(projectID, query string) []map[string]any {
	c.t.Helper()
	out := c.mustCall("kb_context", map[string]any{"project_id": projectID, "query": query, "max_items": 10})
	raw, _ := parseMap(c.t, out)["knowledge"].([]any)
	list := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if m, ok := item.(map[string]any); ok {
			list = append(list, m)
		}
	}
	return list
}

func (c *mcpEnv) graphNodes(projectID, node string) []any {
	c.t.Helper()
	out := c.mustCall("kb_graph", map[string]any{"project_id": projectID, "action": "neighbors", "node": node})
	nodes, _ := parseMap(c.t, out)["nodes"].([]any)
	return nodes
}
