// modules 负责把旧模块树与模块元数据写入新存储，并关联卡片与页面。
package migrate

import (
	"fmt"
	"path/filepath"
	"strings"

	"repo-wiki/internal/model"
	"repo-wiki/internal/security"
	"repo-wiki/internal/storage"
)

// importModules 读取 wiki/knowledge/<lang>/_index.yaml 与各 _module.yaml。
func importModules(store *storage.Store, sourceRoot, lang string, rep *Report) (map[string]string, error) {
	base := "wiki/knowledge/" + lang
	indexPath, err := security.ResolveInside(sourceRoot, base+"/_index.yaml")
	if err != nil {
		return nil, fmt.Errorf("模块索引路径不合法: %w", err)
	}
	data, err := readFile(indexPath)
	if err != nil {
		return nil, fmt.Errorf("读取模块索引失败: %w", err)
	}
	idx, err := parseIndex(data)
	if err != nil {
		return nil, fmt.Errorf("解析模块索引失败: %w", err)
	}
	titles := make(map[string]string, len(idx.Modules))
	for id, m := range idx.Modules {
		meta := model.ModuleMeta{
			ModuleID: id, Title: m.Title, Scope: m.Scope, DirName: m.DirName,
			KeyFiles: []string{}, Symbols: []string{},
			DependsOn:  append(append([]string{}, m.DependsOn...), m.RelatedTo...),
			DependedBy: []string{}, Cards: []string{}, Pages: []string{},
		}
		if meta.Title == "" {
			meta.Title = id
		}
		if err := store.UpsertModuleMeta(meta); err != nil {
			rep.fail("写入模块 " + id + " 失败: " + err.Error())
			continue
		}
		titles[id] = meta.Title
		rep.Modules++
	}
	// 各模块目录下若存在 _module.yaml，补充源文件与依赖信息
	for id := range titles {
		rel := base + "/" + id + "/_module.yaml"
		p, err := security.ResolveInside(sourceRoot, rel)
		if err != nil {
			continue
		}
		b, err := readFile(p)
		if err != nil {
			continue
		}
		mf, err := parseModule(b)
		if err != nil {
			rep.warn("模块元数据解析失败 " + rel)
			continue
		}
		m, ok, err := store.GetModuleMeta(id)
		if err != nil || !ok {
			continue
		}
		if mf.Title != "" {
			m.Title = mf.Title
		}
		if len(mf.Scope) > 0 {
			m.Scope = mf.Scope
		}
		if mf.ModulePath != "" {
			m.DirName = mf.ModulePath
		}
		if len(mf.SourceFiles) > 0 {
			m.KeyFiles = mf.SourceFiles
		}
		if len(mf.DependsOn) > 0 {
			m.DependsOn = mf.DependsOn
		}
		if err := store.UpsertModuleMeta(m); err != nil {
			rep.fail("更新模块 " + id + " 失败: " + err.Error())
		}
	}
	return titles, nil
}

// linkDocToModule 把卡片/页面登记到模块的关联清单；按模块目录名匹配。
func linkDocToModule(store *storage.Store, titles map[string]string, moduleID, docKey string, isPage bool) {
	if moduleID == "" {
		return
	}
	if _, ok := titles[moduleID]; !ok {
		return
	}
	m, ok, err := store.GetModuleMeta(moduleID)
	if err != nil || !ok {
		return
	}
	if isPage {
		if !contains(m.Pages, docKey) {
			m.Pages = append(m.Pages, docKey)
		}
	} else if !contains(m.Cards, docKey) {
		m.Cards = append(m.Cards, docKey)
	}
	_ = store.UpsertModuleMeta(m)
}

// findFiles 在相对目录下按扩展名收集普通文件（跳过目录），返回排序后的相对路径。
func findFiles(root, relDir, ext string) ([]string, error) {
	absDir, err := security.ResolveInside(root, relDir)
	if err != nil {
		return nil, err
	}
	entries, err := readDir(absDir)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0)
	for _, name := range entries {
		if !strings.EqualFold(filepath.Ext(name), ext) {
			continue
		}
		out = append(out, relDir+"/"+name)
	}
	return out, nil
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
