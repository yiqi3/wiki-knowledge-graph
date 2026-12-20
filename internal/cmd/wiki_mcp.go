package cmd

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	wiki "repo-wiki/internal/wikiexport"
)

// 一个内存会话仅持有当前任务的已授权快照。不给模型提供可选路径、项目、资源列表或工具执行通道。
type evidenceScope struct {
	prompt wiki.Prompt
	pairs  [][2]string
	peer   bool
}

const evidenceURI = "repo-wiki://evidence/current"

func (s evidenceScope) resource(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
	if ctx.Err() != nil || req.Params.URI != evidenceURI {
		return nil, errors.New("证据请求无效")
	}
	var value any
	switch {
	case s.pairs != nil && len(s.pairs) > 0 && len(s.pairs) <= 60:
		value = s.pairs
	case s.peer && len(s.prompt.Candidate) > 0:
		input := s.prompt.ReviewInput()
		if len(input.Excerpts) == 0 {
			return nil, errors.New("缺少可复核的证据")
		}
		value = input
	case !s.peer && len(s.prompt.Candidate) == 0 && len(s.prompt.Excerpts)+len(s.prompt.Symbols)+len(s.prompt.Calls) > 0:
		value = s.prompt
	default:
		return nil, errors.New("没有可用的编写证据")
	}
	body, err := json.Marshal(value)
	if err != nil || len(body) > 32768 {
		return nil, errors.New("证据超出单次读取范围")
	}
	return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: evidenceURI, MIMEType: "application/json", Text: string(body)}}}, nil
}

// 编写与审校都经 resources/read。协议失败直接返回，不允许回退到本地序列化或文件读取。
func (d *dispatcher) readEvidence(ctx context.Context, s evidenceScope) ([]byte, bool) {
	if ctx.Err() != nil {
		return nil, false
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "wiki-evidence", Version: "1"}, nil)
	server.AddResource(&mcp.Resource{URI: evidenceURI, Name: "本次授权证据", MIMEType: "application/json"}, s.resource)
	client := mcp.NewClient(&mcp.Implementation{Name: "wiki-dispatch", Version: "1"}, nil)
	a, b := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, a, nil)
	if err != nil {
		return nil, false
	}
	defer ss.Close()
	cs, err := client.Connect(ctx, b, nil)
	if err != nil {
		return nil, false
	}
	defer cs.Close()
	result, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: evidenceURI})
	if err != nil || len(result.Contents) != 1 {
		return nil, false
	}
	item := result.Contents[0]
	if item.URI != evidenceURI || item.MIMEType != "application/json" || !json.Valid([]byte(item.Text)) {
		return nil, false
	}
	d.mu.Lock()
	d.stats.MCPReads++
	d.mu.Unlock()
	return []byte(item.Text), true
}
