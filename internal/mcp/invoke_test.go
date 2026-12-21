package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"repo-wiki/internal/storage"
)

func TestGuardRecoversAndSanitizesLogs(t *testing.T) {
	var buf bytes.Buffer
	d := Deps{Config: testConfig(t), logger: slog.New(slog.NewJSONHandler(&buf, nil)), tasks: newScheduler(1)}
	const project = "ca9402b7-b5e1-4096-9fb9-af7f3518a175"
	const sensitive = "SECRET_/private/file"
	raw := json.RawMessage(`{"project_id":"` + project + `","query":"` + sensitive + `"}`)
	handler := func(ctx context.Context, d Deps, key string) (*mcp.CallToolResult, any, error) {
		_, done, err := d.start(ctx, key, "writing")
		if err != nil {
			return nil, nil, err
		}
		defer done()
		if key == project {
			panic(sensitive)
		}
		return mustJSON("ok"), nil, nil
	}
	res, _, err := invoke(context.Background(), d, "kb_context", raw, project, handler)
	if err != nil || !res.IsError || d.tasks.status(project).Phase != "idle" {
		t.Fatal("故障未隔离")
	}
	var line struct {
		Trace  string `json:"trace_id"`
		Status string `json:"status"`
	}
	if json.Unmarshal(buf.Bytes(), &line) != nil || line.Trace == "" || line.Status != "panic" || !strings.Contains(buf.String(), project) || strings.Contains(buf.String(), sensitive) {
		t.Fatal(buf.String())
	}
	msg := res.Content[0].(*mcp.TextContent).Text
	if strings.Contains(msg, sensitive) || !strings.Contains(msg, line.Trace) {
		t.Fatal(msg)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if r, _, err := invoke(ctx, d, "kb_context", nil, "other", handler); err != nil || r.IsError {
		t.Fatal("异常阻塞其他项目")
	}
	cancel()
	if r, _, _ := invoke(ctx, d, "kb_context", nil, "other", handler); !r.IsError || !strings.Contains(buf.String(), "canceled") {
		t.Fatal("未记录取消")
	}
}

func TestToolLogDoesNotIncludeRawArguments(t *testing.T) {
	var buf bytes.Buffer
	cs := connectTestClient(t, Deps{Config: testConfig(t), logger: slog.New(slog.NewJSONHandler(&buf, nil))})
	callToolRaw(t, cs, "kb_context", map[string]any{"query": "secrettext", "project_id": "d:/hidden"})
	if !strings.Contains(buf.String(), "kb_context") || strings.Contains(buf.String(), "secrettext") || strings.Contains(buf.String(), "hidden") {
		t.Fatal(buf.String())
	}
}

func TestBrokenProjectAndCanceledView(t *testing.T) {
	cfg := testConfig(t)
	cfg.MaxConcurrency = 1
	cs := connectTestClient(t, Deps{Config: cfg})
	register := func() (string, string) {
		t.Helper()
		var p storage.Project
		repo := newGitRepo(t)
		out := callTool(t, cs, "kb_project", map[string]any{"action": "init", "repo_root": repo})
		if err := json.Unmarshal([]byte(out), &p); err != nil || p.ProjectID == "" {
			t.Fatal(out)
		}
		return p.ProjectID, repo
	}
	bad, badRepo := register()
	good, _ := register()
	// 目录占用数据库文件名，模拟只有一个项目无法打开的情况。
	if err := os.MkdirAll(filepath.Join(storage.ProjectDataDir(badRepo), "project.db"), 0700); err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"action": "scan", "project_id": bad}
	r := callToolRaw(t, cs, "kb_project", args)
	if !r.IsError || strings.Contains(r.Content[0].(*mcp.TextContent).Text, cfg.DataDir) {
		t.Fatal(r.Content)
	}
	args["project_id"] = good
	callTool(t, cs, "kb_project", args)
	s, err := storage.OpenProjectStore(cfg.DataDir, good)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := s.WithContext(ctx).IndexCounts(); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if count, _, err := s.IndexCounts(); err != nil || count == 0 {
		t.Fatal(count, err)
	}
}

func TestToolDeadlineReleasesSlot(t *testing.T) {
	var buf bytes.Buffer
	d := Deps{Config: testConfig(t), logger: slog.New(slog.NewJSONHandler(&buf, nil)), tasks: newScheduler(1)}
	d.Config.TaskTimeoutSeconds = 1
	handler := func(ctx context.Context, d Deps, key string) (*mcp.CallToolResult, any, error) {
		ctx, done, err := d.start(ctx, key, "indexing")
		if err != nil {
			return nil, nil, err
		}
		defer done()
		<-ctx.Done()
		return nil, nil, ctx.Err()
	}
	outer, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res, _, _ := invoke(outer, d, "kb_index", nil, "blocked", handler)
	if !res.IsError || outer.Err() != nil || !strings.Contains(buf.String(), "timeout") || d.tasks.status("blocked").Phase != "idle" || len(d.tasks.slots) != 0 {
		t.Fatal(buf.String())
	}
	d.Config.LogLevel = "verbose"
	if d.Config.Validate() == nil {
		t.Fatal("允许未知日志级别")
	}
}
