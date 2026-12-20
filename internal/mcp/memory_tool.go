// memory_tool 实现 kb_memory：项目级长期记忆读写与冲突清单。
package mcp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"repo-wiki/internal/lifecycle"
	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"

	"repo-wiki/internal/security"
)

func handleMemory(ctx context.Context, deps Deps, in memoryInput) (*mcp.CallToolResult, any, error) {
	if in.Scope == "global" {
		return errResult("用户级全局记忆默认隔离，本项目内不开放写入或读取"), nil, nil
	}
	if in.Scope != "" && in.Scope != "project" {
		return errResult("scope 只能为 project"), nil, nil
	}
	p, store, reg, err := openProject(deps.Config, in.ProjectID)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	defer reg.Close()
	defer store.Close()
	store = store.WithContext(ctx)
	if in.Action == "write" {
		taskCtx, done, err := deps.start(ctx, p.ProjectID, "memory")
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		defer done()
		store = store.WithContext(taskCtx)
	}

	root := filepath.Join(deps.Config.DataDir, "projects", p.ProjectID, "memory")
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return errResult("记忆目录不可用"), nil, nil
	}
	switch in.Action {
	case "read":
		path, err := security.ResolveInside(absRoot, "PROJECT.md")
		if errors.Is(err, os.ErrNotExist) {
			return mustJSON(map[string]any{"project_id": p.ProjectID, "content": ""}), nil, nil
		}
		if err != nil {
			return errResult("记忆路径不可用"), nil, nil
		}
		data, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			return mustJSON(map[string]any{"project_id": p.ProjectID, "content": ""}), nil, nil
		}
		if err != nil {
			return errResult("读取记忆失败"), nil, nil
		}
		return mustJSON(map[string]any{"project_id": p.ProjectID, "content": string(data)}), nil, nil
	case "write":
		if strings.TrimSpace(in.Topic) == "" || strings.TrimSpace(in.Content) == "" {
			return errResult("写入记忆需要 topic 与 content"), nil, nil
		}
		if err := os.MkdirAll(absRoot, 0o700); err != nil {
			return errResult("创建记忆目录失败"), nil, nil
		}
		target, err := security.ResolveForWrite(absRoot, "PROJECT.md")
		if err != nil {
			return errResult("记忆路径不合法"), nil, nil
		}
		content, err := appendMemory(target, in.Topic, in.Content)
		if err != nil {
			return errResult("读取已有记忆失败"), nil, nil
		}
		rel := "memory/PROJECT.md"
		out, err := lifecycle.WriteKnowledgeFile(store, lifecycle.WriteInput{DocKey: "memory:" + in.Topic, Kind: "memory", Path: rel, Title: in.Topic, Body: in.Content, Status: model.StatusPending, Actor: "ai", Basis: "项目会话记忆，待核实"}, target, content)
		if err != nil {
			return errResult("写入记忆失败"), nil, nil
		}
		return mustJSON(map[string]any{"project_id": p.ProjectID, "written": out.Written, "indexed": out.Written, "path": rel, "status": out.Status, "conflict_recorded": out.ConflictRecorded}), nil, nil
	case "conflicts":
		conflicts, err := store.ListConflicts("open")
		if err != nil {
			return errResult("读取冲突失败"), nil, nil
		}
		items := []storage.ConflictRecord{}
		for _, c := range conflicts {
			if strings.HasPrefix(c.DocKey, "memory:") {
				items = append(items, c)
			}
		}
		return mustJSON(map[string]any{"project_id": p.ProjectID, "conflicts": items}), nil, nil
	default:
		return errResult("未知 action: " + in.Action), nil, nil
	}
}

func appendMemory(target, topic, body string) ([]byte, error) {
	var existing []byte
	if b, err := os.ReadFile(target); err == nil {
		existing = b
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	content := strings.TrimSpace(string(existing))
	block := "## " + topic + "\n\n" + body + "\n"
	if content == "" {
		content = "# 项目记忆\n\n" + block
	} else {
		content = content + "\n" + block
	}

	return []byte(content), nil
}
