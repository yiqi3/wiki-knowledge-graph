// helpers_test 提供验收测试的 MCP 客户端、临时仓库与项目启动工具。
package acceptance

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	gomcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"repo-wiki/internal/config"
	wikimcp "repo-wiki/internal/mcp"
)

type env struct {
	t      *testing.T
	cfg    config.Config
	cs     *gomcp.ClientSession
	pid    string
	repo   string
	dbconn *sql.DB
}

type result struct {
	raw   string
	data  map[string]any
	isErr bool
}

func (r result) str(k string) string {
	s, _ := r.data[k].(string)
	return s
}

func (r result) num(k string) int {
	f, _ := r.data[k].(float64)
	return int(f)
}

func (r result) ok(t *testing.T, what string) result {
	t.Helper()
	if r.isErr {
		t.Fatalf("%s 返回错误: %s", what, r.raw)
	}
	return r
}

func newEnv(t *testing.T) *env {
	t.Helper()
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	cfg.AuthToken = "acceptance-token-0123456789"
	s, err := wikimcp.NewServer(wikimcp.Deps{Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	c := gomcp.NewClient(&gomcp.Implementation{Name: "acceptance-client", Version: "1.0.0"}, nil)
	t1, t2 := gomcp.NewInMemoryTransports()
	ss, err := s.Connect(context.Background(), t1, nil)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := c.Connect(context.Background(), t2, nil)
	if err != nil {
		ss.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cs.Close()
		ss.Close()
	})
	return &env{t: t, cfg: cfg, cs: cs}
}

func (e *env) call(name string, args map[string]any) result {
	e.t.Helper()
	res, err := e.cs.CallTool(context.Background(), &gomcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		e.t.Fatalf("调用 %s 失败: %v", name, err)
	}
	var sb strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*gomcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	r := result{raw: sb.String(), isErr: res.IsError}
	if !res.IsError {
		var data map[string]any
		if err := json.Unmarshal([]byte(r.raw), &data); err != nil {
			e.t.Fatalf("%s 返回非 JSON 对象: %s", name, r.raw)
		}
		r.data = data
	}
	return r
}

func (e *env) initRepo(files map[string]string) {
	e.t.Helper()
	e.repo = e.t.TempDir()
	if err := os.MkdirAll(filepath.Join(e.repo, ".git"), 0o700); err != nil {
		e.t.Fatal(err)
	}
	for rel, body := range files {
		writeFile(e.t, e.repo, rel, body)
	}
	out := e.call("kb_project", map[string]any{"action": "init", "repo_root": e.repo}).ok(e.t, "kb_project init")
	e.pid = out.str("project_id")
	if e.pid == "" {
		e.t.Fatalf("init 未返回 project_id: %s", out.raw)
	}
}

func (e *env) scan() {
	e.t.Helper()
	e.call("kb_project", map[string]any{"action": "scan", "project_id": e.pid}).ok(e.t, "kb_project scan")
}

func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}
