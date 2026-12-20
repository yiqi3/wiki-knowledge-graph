// parse 读取导出 wiki 中的卡片与 front matter，并做基本完整性校验。
package ingest

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"repo-wiki/internal/security"
)

// loadCards 只扫描 knowledge/<lang> 下的 .md 卡片，忽略模块索引与依赖说明。
func loadCards(wikiDir, lang string) ([]card, []Item, error) {
	base := filepath.Join("knowledge", lang)
	abs, err := security.ResolveInside(wikiDir, filepath.FromSlash(base))
	if err != nil {
		return nil, nil, errors.New("导出目录不存在或路径不合法")
	}
	var cards []card
	var skipped []Item
	err = filepath.WalkDir(abs, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != ".md" {
			return nil
		}
		rel, err := filepath.Rel(abs, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(filepath.Join(base, filepath.ToSlash(rel)))
		if rel == base+"/依赖管理.md" || strings.HasSuffix(rel, "/_module.yaml") {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			skipped = append(skipped, Item{Path: rel, Action: ActionSkip, Reason: "读取失败"})
			return nil
		}
		c, reason := parseCard(rel, string(data))
		if reason != "" {
			skipped = append(skipped, Item{Path: rel, Action: ActionSkip, Reason: reason})
			return nil
		}
		cards = append(cards, c)
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	sort.Slice(cards, func(i, j int) bool { return cards[i].Path < cards[j].Path })
	return cards, skipped, nil
}

// parseCard 提取 front matter 与正文；缺少标题或来源的卡片不能入库。
func parseCard(rel, content string) (card, string) {
	meta, body := splitFrontMatter(content)
	if meta == nil {
		return card{}, "缺少 front matter"
	}
	title := stringMeta(meta, "name")
	if title == "" {
		title = stringMeta(meta, "title")
	}
	if title == "" || strings.TrimSpace(body) == "" {
		return card{}, "缺少标题或正文"
	}
	sources := stringSlice(meta, "source_files")
	if len(sources) == 0 {
		return card{}, "缺少来源文件"
	}
	return card{
		Path:    rel,
		Key:     "card:" + rel,
		Title:   title,
		Body:    strings.TrimSpace(body),
		Module:  stringMeta(meta, "module"),
		Basis:   stringMeta(meta, "basis"),
		Sources: sources,
	}, ""
}

func splitFrontMatter(content string) (map[string]any, string) {
	trimmed := strings.TrimPrefix(content, "\ufeff")
	if !strings.HasPrefix(trimmed, "---") {
		return nil, content
	}
	rest := strings.TrimPrefix(trimmed, "---")
	rest = strings.TrimPrefix(rest, "\r")
	if !strings.HasPrefix(rest, "\n") {
		return nil, content
	}
	rest = rest[1:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return nil, content
	}
	meta := map[string]any{}
	if err := yaml.Unmarshal([]byte(rest[:end]), &meta); err != nil {
		return nil, content
	}
	body := rest[end+4:]
	body = strings.TrimPrefix(body, "\r")
	body = strings.TrimPrefix(body, "\n")
	return meta, body
}

func stringMeta(meta map[string]any, key string) string {
	v, ok := meta[key]
	if !ok {
		return ""
	}
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func stringSlice(meta map[string]any, key string) []string {
	v, ok := meta[key]
	if !ok {
		return nil
	}
	switch list := v.(type) {
	case []any:
		out := make([]string, 0, len(list))
		for _, item := range list {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	case string:
		if strings.TrimSpace(list) == "" {
			return nil
		}
		return []string{strings.TrimSpace(list)}
	}
	return nil
}
