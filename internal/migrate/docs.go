// docs 负责导入旧知识卡片与 Wiki 页面，保留 front matter 中的来源文件。
package migrate

import (
	"fmt"
	"path/filepath"
	"strings"

	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
	"repo-wiki/internal/security"
	"repo-wiki/internal/storage"
)

// importDocs 导入知识卡片与页面；isPage 区分布局目录与 key 前缀。
func importDocs(store *storage.Store, opts Options, modules map[string]string, rep *Report, isPage bool) {
	lang := langOrDefault(opts.Lang)
	base := "wiki/knowledge/" + lang
	if isPage {
		base = "wiki/" + lang + "/content"
	}
	absBase, err := security.ResolveInside(opts.SourceRoot, base)
	if err != nil {
		return
	}
	files, err := walkMarkdown(absBase)
	if err != nil {
		rep.warn("遍历旧知识目录失败: " + err.Error())
		return
	}
	for _, abs := range files {
		rel, err := filepath.Rel(opts.SourceRoot, abs)
		if err != nil {
			continue
		}
		rel = filepath.ToSlash(rel)
		if isPage {
			if strings.HasSuffix(rel, "/_index.yaml") {
				continue
			}
		} else if strings.HasSuffix(rel, "CONTENT.md") || strings.Contains(rel, "/_module.yaml") {
			// 知识目录下的 _module.yaml 不是文档；仍保留普通 .md
		}
		data, err := readFile(abs)
		if err != nil {
			rep.fail("读取 " + rel + " 失败: " + err.Error())
			rep.Skipped++
			continue
		}
		meta, body := splitFrontMatter(string(data))
		title := stringMeta(meta, "title")
		if title == "" {
			title = firstHeading(body)
		}
		if title == "" {
			title = strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
		}
		kind := "card"
		if isPage {
			kind = "page"
		}
		key := kind + ":" + rel
		sources := metaStrings(meta, "source_files", "sources", "files")
		moduleID := moduleFromRel(rel, isPage)
		doc := model.Doc{Key: key, Kind: kind, Path: rel, Title: title, Body: body, Tokens: buildTokens(title, body)}
		if err := upsertDocIfChanged(store, doc, rep); err != nil {
			rep.fail("导入 " + rel + " 失败: " + err.Error())
			continue
		}
		metaDoc := model.DocMeta{Key: key, Name: title, Kind: kind, Status: model.StatusPending,
			SourceFiles: sources, Basis: "旧版知识库迁移", Module: moduleID, Summary: firstLine(body)}
		if err := upsertMetaIfChanged(store, metaDoc, rep); err != nil {
			rep.fail("写入元数据 " + rel + " 失败: " + err.Error())
			continue
		}
		if opts.KnowledgeDir != "" {
			if err := writeKnowledgeFile(opts.KnowledgeDir, kind+"/"+rel, body); err != nil {
				rep.warn("落盘失败 " + rel + ": " + err.Error())
			}
		}
		linkDocToModule(store, modules, moduleID, key, isPage)
		if isPage {
			rep.Pages++
		} else {
			rep.Cards++
		}
	}
}

func langOrDefault(lang string) string {
	if strings.TrimSpace(lang) == "" {
		return "zh"
	}
	return strings.TrimSpace(lang)
}

// moduleFromRel 从路径中推断所属模块：卡片取 knowledge/<lang>/<module>/...，页面取 content/<module>/...。
func moduleFromRel(rel string, isPage bool) string {
	parts := strings.Split(rel, "/")
	if isPage {
		// wiki/<lang>/content/<module>/...
		if len(parts) >= 5 {
			return parts[3]
		}
		return ""
	}
	// wiki/knowledge/<lang>/<module>/...
	if len(parts) >= 5 {
		return parts[3]
	}
	return ""
}

// stringMeta 读取 front matter 中的单个字符串字段。
func stringMeta(meta map[string]any, key string) string {
	if meta == nil {
		return ""
	}
	if v, ok := meta[key]; ok {
		if s, ok := v.(string); ok {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// firstLine 取正文首行非空内容作为摘要。
func firstLine(body string) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if len([]rune(line)) > 80 {
			return string([]rune(line)[:80])
		}
		return line
	}
	return ""
}

func buildTokens(title, body string) []string {
	tokens := append(retrieval.NormalizeText(title), retrieval.NormalizeText(body)...)
	if len(tokens) > 256 {
		tokens = tokens[:256]
	}
	return tokens
}

// writeKnowledgeFile 把导入内容落到新知识目录，防越界与符号链接逃逸。
func writeKnowledgeFile(root, rel, body string) error {
	target, err := security.ResolveForWrite(root, rel)
	if err != nil {
		return fmt.Errorf("路径不合法: %w", err)
	}
	if err := writeFile(target, []byte(body)); err != nil {
		return err
	}
	return nil
}
