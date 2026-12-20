// resources 提供只读项目概况与约定，不承载写操作。
package mcp

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerResources(s *mcp.Server, deps Deps) {
	s.AddResource(&mcp.Resource{
		URI:         "repo-wiki://projects",
		Name:        "项目清单",
		Description: "已注册项目概况（只读）",
		MIMEType:    "application/json",
	}, func(_ context.Context, _ *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		reg, err := openRegistry(deps.Config)
		if err != nil {
			return nil, err
		}
		defer reg.Close()
		projects, err := reg.ListProjects()
		if err != nil {
			return nil, err
		}
		out := make([]map[string]string, 0, len(projects))
		for _, p := range projects {
			item := map[string]string{"project_id": p.ProjectID, "name": p.Name}
			if !deps.HTTPMode {
				item["repo_root"] = p.RepoRoot
			}
			out = append(out, item)
		}
		data, err := jsonBytes(out)
		if err != nil {
			return nil, err
		}
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{
			URI: "repo-wiki://projects", MIMEType: "application/json", Text: string(data),
		}}}, nil
	})
	s.AddResource(&mcp.Resource{
		URI:         "repo-wiki://conventions",
		Name:        "项目约定",
		Description: "Repo Wiki 使用约定（只读）",
		MIMEType:    "text/markdown",
	}, func(_ context.Context, _ *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		text := fmt.Sprintf("# Repo Wiki 约定\n\n- 先查知识库，未命中如实说明，不编造。\n- 写入知识必须带来源与验证状态。\n- 项目之间严格隔离。\n")
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{
			URI: "repo-wiki://conventions", MIMEType: "text/markdown", Text: text,
		}}}, nil
	})
}
