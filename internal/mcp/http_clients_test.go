package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"repo-wiki/internal/storage"
)

type tokenTransport struct {
	header, value string
	base          http.RoundTripper
}

func (t tokenTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Set(t.header, t.value)
	return t.base.RoundTrip(r)
}

func TestConcurrentHTTPClients(t *testing.T) {
	cfg := testConfig(t)
	reg, err := storage.OpenRegistry(cfg.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	p, err := reg.RegisterProject(newGitRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHTTPHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	connect := func(header, value string) *sdk.ClientSession {
		c := sdk.NewClient(&sdk.Implementation{Name: "client-" + header, Version: "1"}, nil)
		client := &http.Client{Transport: tokenTransport{header, value, srv.Client().Transport}}
		cs, err := c.Connect(ctx, &sdk.StreamableClientTransport{Endpoint: srv.URL, HTTPClient: client}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return cs
	}
	a := connect("Authorization", "Bearer "+cfg.AuthToken)
	defer a.Close()
	b := connect("X-API-Token", cfg.AuthToken)
	defer b.Close()
	checkHTTPClients(t, ctx, a, b, p.ProjectID)
	if out := callTool(t, b, "kb_memory", map[string]any{"project_id": p.ProjectID, "action": "read"}); !strings.Contains(out, "会话甲") || !strings.Contains(out, "会话乙") {
		t.Fatal(out)
	}
	if r := callToolRaw(t, a, "kb_project", map[string]any{"action": "init", "repo_root": p.RepoRoot}); !r.IsError {
		t.Fatal("HTTP 允许指定服务器路径")
	}
	if got := callTool(t, b, "kb_project", map[string]any{"action": "list"}); strings.Contains(got, "repo_root") {
		t.Fatal("泄露项目根目录")
	}
}

func checkHTTPClients(t *testing.T, ctx context.Context, a, b *sdk.ClientSession, id string) {
	t.Helper()
	result := make(chan bool, 2)
	start := make(chan struct{})
	for topic, client := range map[string]*sdk.ClientSession{"会话甲": a, "会话乙": b} {
		tools, err := client.ListTools(ctx, &sdk.ListToolsParams{})
		if err != nil || len(tools.Tools) != 9 {
			t.Fatalf("工具发现失败 %v", err)
		}
		go func() {
			<-start
			r, err := client.CallTool(ctx, &sdk.CallToolParams{Name: "kb_memory", Arguments: map[string]any{"action": "write", "project_id": id, "topic": topic, "content": topic + "的记录"}})
			if err != nil {
				t.Errorf("请求失败 %v", err)
			} else if r.IsError {
				t.Errorf("工具失败 %v", r.Content[0].(*sdk.TextContent).Text)
			}
			result <- err == nil && !r.IsError
		}()
	}
	close(start)
	first, second := <-result, <-result
	if !first || !second {
		t.Fatal("并发写入失败")
	}
}
