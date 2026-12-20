// memory 负责把旧项目记忆（PROJECT.md 与 domains/*.md）按主题块导入。
package migrate

import (
	"os"
	"path/filepath"
	"strings"

	"repo-wiki/internal/model"
	"repo-wiki/internal/security"
	"repo-wiki/internal/storage"
)

// importMemory 读取 wiki/memory/PROJECT.md 与 domains 下的记忆块，重复导入按主题去重。
func importMemory(store *storage.Store, opts Options, rep *Report) {
	base := "wiki/memory"
	absBase, err := security.ResolveInside(opts.SourceRoot, base)
	if err != nil {
		return
	}
	files := []string{}
	if p := filepath.Join(absBase, "PROJECT.md"); fileExists(p) {
		files = append(files, p)
	}
	domains := filepath.Join(absBase, "domains")
	if entries, err := os.ReadDir(domains); err == nil {
		for _, e := range entries {
			if !e.IsDir() && filepath.Ext(e.Name()) == ".md" {
				files = append(files, filepath.Join(domains, e.Name()))
			}
		}
	}
	seen := make(map[string]bool)
	for _, abs := range files {
		data, err := readFile(abs)
		if err != nil {
			rep.fail("读取记忆 " + filepath.Base(abs) + " 失败: " + err.Error())
			continue
		}
		for _, block := range parseMemoryBlocks(string(data)) {
			if block.Topic == "" || seen[block.Topic] {
				continue
			}
			seen[block.Topic] = true
			key := "memory:" + block.Topic
			body := strings.TrimSpace(block.Body)
			doc := model.Doc{Key: key, Kind: "memory", Path: "memory" + filepath.ToSlash(abs[len(opts.SourceRoot):]), Title: block.Topic, Body: body, Tokens: buildTokens(block.Topic, body)}
			if err := upsertDocIfChanged(store, doc, rep); err != nil {
				rep.fail("导入记忆 " + block.Topic + " 失败: " + err.Error())
				continue
			}
			metaDoc := model.DocMeta{Key: key, Name: block.Topic, Kind: "memory", Status: model.StatusPending,
				SourceFiles: block.Sources, Basis: "旧版项目记忆迁移", Summary: firstLine(body)}
			if block.Basis != "" {
				metaDoc.Basis += "；" + block.Basis
			}
			if err := upsertMetaIfChanged(store, metaDoc, rep); err != nil {
				rep.fail("写入记忆元数据 " + block.Topic + " 失败: " + err.Error())
				continue
			}
			if opts.KnowledgeDir != "" {
				if err := writeMemoryFile(opts.KnowledgeDir, block); err != nil {
					rep.warn("记忆落盘失败 " + block.Topic + ": " + err.Error())
				}
			}
			rep.Memories++
		}
	}
}

// writeMemoryFile 按主题追加写入新记忆文件；已存在同主题时不重复追加。
func writeMemoryFile(knowledgeDir string, block memoryBlock) error {
	target, err := security.ResolveForWrite(knowledgeDir, "memory/PROJECT.md")
	if err != nil {
		return err
	}
	existing := ""
	if b, err := os.ReadFile(target); err == nil {
		existing = string(b)
	}
	if strings.Contains(existing, "## "+block.Topic+"\n") {
		return nil
	}
	content := strings.TrimRight(existing, "\n")
	if content == "" {
		content = "# 项目记忆"
	}
	content += "\n\n## " + block.Topic + "\n\n" + strings.TrimSpace(block.Body) + "\n"
	return writeFile(target, []byte(content))
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
