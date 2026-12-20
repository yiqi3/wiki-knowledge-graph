// mcp_fixture_test 提供独立验收用的内存 MCP 客户端与 JSON 解析辅助。
package isolationaccept

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	gomcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"repo-wiki/internal/config"
	"repo-wiki/internal/mcp"
)

type mcpClient struct {
	t  *testing.T
	cs *gomcp.ClientSession
}

func newMCPClient(t *testing.T, dataDir string) *mcpClient {
	t.Helper()
	cfg := config.Default()
	cfg.DataDir = dataDir
	cfg.AuthToken = "accept-token-0123456789"
	server, err := mcp.NewServer(mcp.Deps{Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	client := gomcp.NewClient(&gomcp.Implementation{Name: "accept-client", Version: "0.1.0"}, nil)
	t1, t2 := gomcp.NewInMemoryTransports()
	ss, err := server.Connect(context.Background(), t1, nil)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := client.Connect(context.Background(), t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cs.Close()
		ss.Close()
	})
	return &mcpClient{t: t, cs: cs}
}

// callRaw 不调用 t.Fatal，便于在并发协程里安全调用。
func (c *mcpClient) callRaw(name string, args map[string]any) (string, bool, error) {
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

func (c *mcpClient) call(name string, args map[string]any) (string, bool) {
	c.t.Helper()
	text, isErr, err := c.callRaw(name, args)
	if err != nil {
		c.t.Fatalf("调用 %s 协议失败: %v", name, err)
	}
	return text, isErr
}

func (c *mcpClient) mustCall(name string, args map[string]any) string {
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

// initMCPProject 通过生产 kb_project init 入口注册仓库并返回项目标识。
func initMCPProject(t *testing.T, c *mcpClient, repo string) string {
	t.Helper()
	out := c.mustCall("kb_project", map[string]any{"action": "init", "repo_root": repo})
	id, _ := parseMap(t, out)["project_id"].(string)
	if id == "" {
		t.Fatalf("init 未返回 project_id: %s", out)
	}
	return id
}

func (c *mcpClient) contextKnowledge(projectID, query string) []map[string]any {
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

func (c *mcpClient) graphNodes(projectID, node string) []any {
	c.t.Helper()
	out := c.mustCall("kb_graph", map[string]any{"project_id": projectID, "action": "neighbors", "node": node})
	nodes, _ := parseMap(c.t, out)["nodes"].([]any)
	return nodes
}
