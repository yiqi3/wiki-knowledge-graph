package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	gomcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"repo-wiki/internal/config"
)

func testConfig(t *testing.T) config.Config {
	t.Helper()
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	cfg.AuthToken = "test-token-0123456789"
	return cfg
}

func newGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestHTTPRequiresToken(t *testing.T) {
	cfg := testConfig(t)
	cfg.AuthToken = ""
	if _, err := NewHTTPHandler(cfg); err == nil {
		t.Fatal("未配置凭据必须拒绝启动 HTTP")
	}
}

func TestHTTPAuthAndRequestLimit(t *testing.T) {
	cfg := testConfig(t)
	h, err := NewHTTPHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{}`))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("缺凭据应 401，实际 %d", w.Code)
	}
	req = httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer wrong")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("错误凭据应 401，实际 %d", w.Code)
	}
	req = httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer "+cfg.AuthToken)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code == http.StatusUnauthorized {
		t.Fatalf("正确凭据不应被 401 拦截")
	}
}

func connectTestClient(t *testing.T, deps Deps) *gomcp.ClientSession {
	t.Helper()
	s, err := NewServer(deps)
	if err != nil {
		t.Fatal(err)
	}
	c := gomcp.NewClient(&gomcp.Implementation{Name: "test-client", Version: "0.1.0"}, nil)
	t1, t2 := gomcp.NewInMemoryTransports()
	ss, err := s.Connect(context.Background(), t1, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ss.Close() })
	cs, err := c.Connect(context.Background(), t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

func TestToolListNames(t *testing.T) {
	deps := Deps{Config: testConfig(t)}
	cs := connectTestClient(t, deps)
	res, err := cs.ListTools(context.Background(), &gomcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"kb_context": true, "kb_project": true, "kb_changes": true, "kb_knowledge_write": true,
		"kb_memory": true, "kb_graph": true, "kb_index": true, "kb_maintenance": true, "kb_session_close": true}
	if len(res.Tools) != len(want) {
		t.Fatalf("工具数量应为 %d，实际 %d", len(want), len(res.Tools))
	}
	for _, tool := range res.Tools {
		if !want[tool.Name] {
			t.Fatalf("出现未知工具: %s", tool.Name)
		}
	}
}

func callTool(t *testing.T, cs *gomcp.ClientSession, name string, args map[string]any) string {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &gomcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("调用 %s 失败: %v", name, err)
	}
	var sb strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*gomcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	if res.IsError {
		t.Fatalf("工具返回错误: %s", sb.String())
	}
	return sb.String()
}

func TestEndToEndProjectScanAndContext(t *testing.T) {
	cfg := testConfig(t)
	deps := Deps{Config: cfg}
	cs := connectTestClient(t, deps)
	repo := newGitRepo(t)
	initOut := callTool(t, cs, "kb_project", map[string]any{"action": "init", "repo_root": repo})
	var proj struct {
		ProjectID string `json:"project_id"`
	}
	if err := json.Unmarshal([]byte(initOut), &proj); err != nil || proj.ProjectID == "" {
		t.Fatalf("init 返回缺少 project_id: %s", initOut)
	}
	scanOut := callTool(t, cs, "kb_project", map[string]any{"action": "scan", "project_id": proj.ProjectID})
	if !strings.Contains(scanOut, `"files": 1`) && !strings.Contains(scanOut, `"files": 2`) {
		t.Fatalf("扫描应至少识别 main.go: %s", scanOut)
	}
	ctxOut := callTool(t, cs, "kb_context", map[string]any{"project_id": proj.ProjectID, "query": "main.go 做了什么", "task_type": "code_explain"})
	for _, key := range []string{`"task"`, `"knowledge"`, `"files"`, `"relations"`, `"history"`, `"gaps"`, `"suggestions"`, `"budget"`} {
		if !strings.Contains(ctxOut, key) {
			t.Fatalf("上下文结果缺少七段字段 %s: %s", key, ctxOut)
		}
	}
	emptyOut := callTool(t, cs, "kb_context", map[string]any{"project_id": proj.ProjectID, "query": "不存在的业务词"})
	if !strings.Contains(emptyOut, "not_found") {
		t.Fatalf("无命中应返回 not_found 缺口: %s", emptyOut)
	}
	missing := callToolRaw(t, cs, "kb_context", map[string]any{"project_id": proj.ProjectID, "query": ""})
	if !missing.IsError {
		t.Fatal("空查询应返回错误")
	}
}

func TestKnowledgeWriteAndMemory(t *testing.T) {
	cfg := testConfig(t)
	cs := connectTestClient(t, Deps{Config: cfg})
	repo := newGitRepo(t)
	initOut := callTool(t, cs, "kb_project", map[string]any{"action": "init", "repo_root": repo})
	var proj struct {
		ProjectID string `json:"project_id"`
	}
	_ = json.Unmarshal([]byte(initOut), &proj)
	out := callTool(t, cs, "kb_knowledge_write", map[string]any{
		"project_id": proj.ProjectID, "kind": "card", "path": "arch/overview.md",
		"title": "架构概览", "content": "入口只有 main.go", "source_files": []string{"main.go"},
	})
	if !strings.Contains(out, `"status": "pending_verification"`) {
		t.Fatalf("默认状态必须为待验证: %s", out)
	}
	bad := callToolRaw(t, cs, "kb_knowledge_write", map[string]any{
		"project_id": proj.ProjectID, "kind": "card", "path": "../../escape.md",
		"title": "x", "content": "y",
	})
	if !bad.IsError {
		t.Fatal("路径穿越必须被拒绝")
	}
	verified := callToolRaw(t, cs, "kb_knowledge_write", map[string]any{
		"project_id": proj.ProjectID, "kind": "card", "path": "a.md", "title": "t", "content": "c", "status": "verified",
	})
	if !verified.IsError {
		t.Fatal("verified 缺少 source_files 必须被拒绝")
	}
	mem := callTool(t, cs, "kb_memory", map[string]any{
		"project_id": proj.ProjectID, "action": "write", "topic": "约定", "content": "先查知识库",
	})
	if !strings.Contains(mem, `"written": true`) {
		t.Fatalf("写入记忆结果不对: %s", mem)
	}
	read := callTool(t, cs, "kb_memory", map[string]any{"project_id": proj.ProjectID, "action": "read"})
	if !strings.Contains(read, "先查知识库") {
		t.Fatalf("读取记忆应包含刚写入内容: %s", read)
	}
	g := callToolRaw(t, cs, "kb_memory", map[string]any{"project_id": proj.ProjectID, "action": "read", "scope": "global"})
	if !g.IsError {
		t.Fatal("全局记忆默认必须隔离拒绝")
	}
}

func callToolRaw(t *testing.T, cs *gomcp.ClientSession, name string, args map[string]any) *gomcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &gomcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("调用 %s 失败: %v", name, err)
	}
	return res
}

func TestKnowledgeWriteConflictAndSessionClose(t *testing.T) {
	cfg := testConfig(t)
	cs := connectTestClient(t, Deps{Config: cfg})
	repo := newGitRepo(t)
	initOut := callTool(t, cs, "kb_project", map[string]any{"action": "init", "repo_root": repo})
	var proj struct {
		ProjectID string `json:"project_id"`
	}
	_ = json.Unmarshal([]byte(initOut), &proj)
	write := func(args map[string]any) string {
		args["project_id"] = proj.ProjectID
		return callTool(t, cs, "kb_knowledge_write", args)
	}
	out := write(map[string]any{"kind": "card", "path": "arch/main.md", "title": "入口", "content": "入口在 main.go",
		"status": "verified", "source_files": []string{"main.go"}, "basis": "读源码"})
	if !strings.Contains(out, `"written": true`) {
		t.Fatalf("首次写入应成功: %s", out)
	}
	conflict := write(map[string]any{"kind": "card", "path": "arch/main.md", "title": "入口", "content": "AI 推测入口可删",
		"status": "pending_verification"})
	if !strings.Contains(conflict, `"written": false`) || !strings.Contains(conflict, `"conflict_recorded": true`) {
		t.Fatalf("与已验证知识冲突时不得覆盖: %s", conflict)
	}
	conflicts := callTool(t, cs, "kb_maintenance", map[string]any{"project_id": proj.ProjectID, "action": "conflicts"})
	if !strings.Contains(conflicts, "arch/main.md") {
		t.Fatalf("维护工具应列出冲突: %s", conflicts)
	}
	if err := os.WriteFile(filepath.Join(repo, "main.go"), []byte("package main\n// 修改\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	closed := callTool(t, cs, "kb_session_close", map[string]any{"project_id": proj.ProjectID, "changed_files": []string{"main.go"}, "findings": []string{"入口有新逻辑"}})
	if !strings.Contains(closed, `"stale_marked"`) || !strings.Contains(closed, "arch/main.md") {
		t.Fatalf("任务结束维护应标记受影响知识: %s", closed)
	}
	if !strings.Contains(closed, "待验证") {
		t.Fatalf("应给出待验证写入建议: %s", closed)
	}
}

func TestHTTPModeRejectsRepoRootInInit(t *testing.T) {
	cfg := testConfig(t)
	cs := connectTestClient(t, Deps{Config: cfg, HTTPMode: true})
	res := callToolRaw(t, cs, "kb_project", map[string]any{"action": "init", "repo_root": "/etc"})
	if !res.IsError {
		t.Fatal("HTTP 模式不得允许客户端指定服务器路径")
	}
	listOut := callTool(t, cs, "kb_project", map[string]any{"action": "list"})
	if strings.Contains(listOut, "repo_root") {
		t.Fatalf("HTTP 模式列表不应暴露服务器绝对路径: %s", listOut)
	}
}

func TestResourcesAndPromptsAvailable(t *testing.T) {
	cs := connectTestClient(t, Deps{Config: testConfig(t)})
	rr, err := cs.ListResources(context.Background(), &gomcp.ListResourcesParams{})
	if err != nil || len(rr.Resources) == 0 {
		t.Fatalf("应提供只读资源: %v", err)
	}
	pr, err := cs.ListPrompts(context.Background(), &gomcp.ListPromptsParams{})
	if err != nil || len(pr.Prompts) < 3 {
		t.Fatalf("应提供至少 3 个提示词: %v", err)
	}
}
