// project 辅助函数：打开数据目录、解析项目、输出 JSON 结果。
package cmd

import (
	"encoding/json"
	"errors"
	"io"
	"path/filepath"

	"repo-wiki/internal/config"
	"repo-wiki/internal/storage"
)

func openRegistry(cfg config.Config) (*storage.Registry, error) {
	dataDir, err := filepath.Abs(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	return storage.OpenRegistry(dataDir)
}

func resolveProject(reg *storage.Registry, projectID, repo string) (storage.Project, error) {
	if projectID != "" && repo != "" {
		return storage.Project{}, errors.New("-project 与 -repo 不能同时使用")
	}
	if projectID != "" {
		return reg.ResolveProject(projectID)
	}
	if repo != "" {
		return reg.RegisterWorkspace(repo)
	}
	list, err := reg.ListProjects()
	if err != nil {
		return storage.Project{}, err
	}
	if len(list) != 1 {
		return storage.Project{}, errors.New("请用 -project 或 -repo 指定项目（当前已注册项目数不为 1）")
	}
	return list[0], nil
}

func printJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
