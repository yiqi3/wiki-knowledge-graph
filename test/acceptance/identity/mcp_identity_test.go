// mcp_identity_test 通过真实 MCP 入口验证 Worktree、移动与删除后的身份行为。
package identityaccept

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	gomcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"repo-wiki/internal/config"
	"repo-wiki/internal/mcp"
	"repo-wiki/internal/storage"
)

type mcpClient struct {
	t  *testing.T
	cs *gomcp.ClientSession
}

func newMCPClient(t *testing.T, dataDir string) *mcpClient {
	t.Helper()
	cfg := config.Default()
	cfg.DataDir = dataDir
	cfg.AuthToken = "identity-accept-token-0123456789"
	server, err := mcp.NewServer(mcp.Deps{Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	client := gomcp.NewClient(&gomcp.Implementation{Name: "identity-accept", Version: "0.1.0"}, nil)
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

func (c *mcpClient) call(name string, args map[string]any) (string, bool) {
	c.t.Helper()
	res, err := c.cs.CallTool(context.Background(), &gomcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		c.t.Fatalf("调用 %s 协议失败: %v", name, err)
	}
	var sb strings.Builder
	for _, content := range res.Content {
		if tc, ok := content.(*gomcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	return sb.String(), res.IsError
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
		t.Fatalf("解析 JSON 失败: %v\n%s", err, text)
	}
	return out
}

func initMCP(t *testing.T, c *mcpClient, repo string) string {
	t.Helper()
	out := c.mustCall("kb_project", map[string]any{"action": "init", "repo_root": repo})
	id, _ := parseMap(t, out)["project_id"].(string)
	if id == "" {
		t.Fatalf("init 未返回 project_id: %s", out)
	}
	return id
}

func mcpProjectIDs(t *testing.T, c *mcpClient) []string {
	t.Helper()
	out := c.mustCall("kb_project", map[string]any{"action": "list"})
	var raw []map[string]any
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		t.Fatalf("解析项目列表失败: %v\n%s", err, out)
	}
	ids := make([]string, 0, len(raw))
	for _, item := range raw {
		id, _ := item["project_id"].(string)
		ids = append(ids, id)
	}
	return ids
}

func TestMCPWorktreeAndMoveShareIdentity(t *testing.T) {
	r := newGitRepo(t, map[string]string{"main.go": "package main\nfunc Main() {}\n"})
	wt := filepath.Join(t.TempDir(), "wt")
	r.git("worktree", "add", "-q", "-b", "feature", wt)
	dataDir := t.TempDir()
	c := newMCPClient(t, dataDir)
	mainID := initMCP(t, c, r.dir)
	c.mustCall("kb_knowledge_write", map[string]any{
		"project_id": mainID, "kind": "card", "path": "move.md",
		"title": "移动保留卡", "content": "mcpmovetoken 移动与 Worktree 后仍可检索",
		"source_files": []string{"main.go"},
	})
	wtID := initMCP(t, c, wt)
	if wtID != mainID {
		t.Fatalf("MCP init Worktree 应返回同一 project_id: main=%s wt=%s", mainID, wtID)
	}
	if ids := mcpProjectIDs(t, c); len(ids) != 1 || ids[0] != mainID {
		t.Fatalf("Worktree 注册后项目列表不应增项: %v", ids)
	}
	// 通过 Worktree 路径入口也能检索到共享知识。
	out := c.mustCall("kb_context", map[string]any{"project_id": mainID, "query": "mcpmovetoken", "max_items": 10})
	if !strings.Contains(out, "移动保留卡") {
		t.Fatalf("Worktree 注册后共享知识不可检索: %s", out)
	}
	renamed := filepath.Join(filepath.Dir(r.dir), "renamed-mcp")
	moveDir(t, r.dir, renamed)
	newID := initMCP(t, c, renamed)
	if newID != mainID {
		t.Fatalf("项目移动后 MCP init 应返回原 project_id: old=%s new=%s", mainID, newID)
	}
	if ids := mcpProjectIDs(t, c); len(ids) != 1 || ids[0] != mainID {
		t.Fatalf("移动后项目列表不应增项: %v", ids)
	}
	out = c.mustCall("kb_context", map[string]any{"project_id": mainID, "query": "mcpmovetoken", "max_items": 10})
	if !strings.Contains(out, "移动保留卡") {
		t.Fatalf("移动后旧 project_id 仍应检索到旧知识: %s", out)
	}
}

func TestMCPDeleteThenReinitIsolated(t *testing.T) {
	r := newGitRepo(t, map[string]string{"main.go": "package main\nfunc Main() {}\n"})
	dataDir := t.TempDir()
	c := newMCPClient(t, dataDir)
	oldID := initMCP(t, c, r.dir)
	c.mustCall("kb_knowledge_write", map[string]any{
		"project_id": oldID, "kind": "card", "path": "old.md",
		"title": "旧卡", "content": "mcpoldtoken 删除后不得残留",
	})
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.DeleteProject(oldID); err != nil {
		reg.Close()
		t.Fatal(err)
	}
	if err := reg.Close(); err != nil {
		t.Fatal(err)
	}
	if _, isErr := c.call("kb_project", map[string]any{"action": "status", "project_id": oldID}); !isErr {
		t.Fatal("删除后旧 project_id 不应可访问")
	}
	if _, isErr := c.call("kb_context", map[string]any{"project_id": oldID, "query": "mcpoldtoken"}); !isErr {
		t.Fatal("删除后旧 project_id 的检索必须报错")
	}
	newID := initMCP(t, c, r.dir)
	if newID == oldID {
		t.Fatal("删除后重新初始化必须得到新的 project_id")
	}
	if ids := mcpProjectIDs(t, c); len(ids) != 1 || ids[0] != newID {
		t.Fatalf("重新初始化后项目列表应只有新项目: %v", ids)
	}
	c.mustCall("kb_index", map[string]any{"project_id": newID, "action": "incremental"})
	out := c.mustCall("kb_context", map[string]any{"project_id": newID, "query": "mcpoldtoken", "max_items": 10})
	if strings.Contains(out, "旧卡") {
		t.Fatalf("重新初始化后旧知识不应可检索: %s", out)
	}
}
