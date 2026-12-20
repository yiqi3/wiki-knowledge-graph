package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// 只记录固定工具名、服务器生成的追踪号与合法标识。正文、令牌、路径和异常内容均不得写入日志。
func traceLogger(d Deps, name string, raw json.RawMessage, id string) *slog.Logger {
	var ids struct {
		Project   string `json:"project_id"`
		Workspace string `json:"workspace_id"`
	}
	_ = json.Unmarshal(raw, &ids)
	log := d.logger.With("trace_id", id, "tool", name, "http", d.HTTPMode)
	if project, err := uuid.Parse(ids.Project); err == nil {
		log = log.With("project_id", project.String())
	}
	if workspace, err := uuid.Parse(ids.Workspace); err == nil {
		log = log.With("workspace_id", workspace.String())
	}
	return log
}

// 注册边界负责隔离单次请求的异常。工具内的事务、锁和连接由各自的 defer 先释放。
func invoke[I any](ctx context.Context, d Deps, name string, raw json.RawMessage, in I, fn toolHandler[I]) (res *mcp.CallToolResult, data any, err error) {
	seconds := d.Config.TaskTimeoutSeconds
	if seconds <= 0 {
		seconds = 300
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(seconds)*time.Second)
	defer cancel()
	id := uuid.NewString()
	log := traceLogger(d, name, raw, id)
	started := time.Now()
	log.Debug("请求开始")
	defer func() {
		level, status := slog.LevelInfo, "ok"
		switch {
		case recover() != nil:
			level, status = slog.LevelError, "panic"
			res, data, err = errResult("请求执行异常，追踪号 "+id), nil, nil
		case err != nil || res == nil:
			level, status = slog.LevelError, "error"
			res, data, err = errResult("请求失败，追踪号 "+id), nil, nil
		case res.IsError:
			level, status = slog.LevelWarn, "rejected"
		}
		if status != "ok" && status != "panic" && ctx.Err() != nil {
			status = "canceled"
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				status = "timeout"
			}
			res, data, err = errResult("任务已取消或超时，追踪号 "+id), nil, nil
		}
		log.Log(context.Background(), level, "请求完成", "status", status, "elapsed_ms", time.Since(started).Milliseconds())
	}()
	if ctx.Err() != nil {
		return errResult("任务已取消"), nil, nil
	}
	return fn(ctx, d, in)
}
