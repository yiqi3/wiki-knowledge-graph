// helpers 提供各工具共用的存储打开、项目解析与 JSON 编码。
package mcp

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"repo-wiki/internal/config"
	"repo-wiki/internal/storage"
)

func openRegistry(cfg config.Config) (*storage.Registry, error) {
	if strings.TrimSpace(cfg.DataDir) == "" {
		return nil, errors.New("数据目录未配置")
	}
	dataDir, err := filepath.Abs(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	return storage.OpenRegistry(dataDir)
}

func resolveProject(reg *storage.Registry, projectID string) (storage.Project, error) {
	if projectID != "" {
		return reg.ResolveProject(projectID)
	}
	list, err := reg.ListProjects()
	if err != nil {
		return storage.Project{}, err
	}
	if len(list) != 1 {
		return storage.Project{}, errors.New("请通过 project_id 指定项目（当前已注册项目数不为 1）")
	}
	return list[0], nil
}

func openProject(cfg config.Config, projectID string) (storage.Project, *storage.Store, *storage.Registry, error) {
	reg, err := openRegistry(cfg)
	if err != nil {
		return storage.Project{}, nil, nil, err
	}
	p, err := resolveProject(reg, projectID)
	if err != nil {
		reg.Close()
		return storage.Project{}, nil, nil, err
	}
	dataDir, err := filepath.Abs(cfg.DataDir)
	if err != nil {
		reg.Close()
		return storage.Project{}, nil, nil, err
	}
	store, err := storage.OpenProjectStore(dataDir, p.ProjectID)
	if err != nil {
		reg.Close()
		return storage.Project{}, nil, nil, errors.New("打开项目库失败")
	}
	return p, store, reg, nil
}

func jsonBytes(v any) ([]byte, error) {
	return json.MarshalIndent(v, "", "  ")
}
