// parse 解析旧版 markdown 与 YAML 文件：front matter、模块索引与记忆块。
package migrate

import (
	"strings"

	"go.yaml.in/yaml/v3"
)

type indexModule struct {
	DirName   string   `yaml:"dir_name"`
	Title     string   `yaml:"title"`
	Scope     []string `yaml:"scope"`
	Children  []string `yaml:"children"`
	DependsOn []string `yaml:"depends_on"`
	RelatedTo []string `yaml:"related_to"`
}

type indexFile struct {
	Modules map[string]indexModule `yaml:"modules"`
}

type moduleFile struct {
	ModulePath  string   `yaml:"module_path"`
	Title       string   `yaml:"title"`
	Scope       []string `yaml:"scope"`
	SourceFiles []string `yaml:"source_files"`
	DependsOn   []string `yaml:"depends_on"`
	RelatedTo   []string `yaml:"related_to"`
}

// parseIndex 解析知识模块树索引。
func parseIndex(data []byte) (indexFile, error) {
	var idx indexFile
	err := yaml.Unmarshal(data, &idx)
	return idx, err
}

// parseModule 解析单个模块元数据。
func parseModule(data []byte) (moduleFile, error) {
	var mf moduleFile
	err := yaml.Unmarshal(data, &mf)
	return mf, err
}

// splitFrontMatter 拆出 markdown 的 YAML 头；没有头时返回空元数据与原文。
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
	fm := rest[:end]
	body := rest[end+4:]
	body = strings.TrimPrefix(body, "\r")
	body = strings.TrimPrefix(body, "\n")
	meta := map[string]any{}
	if err := yaml.Unmarshal([]byte(fm), &meta); err != nil {
		return nil, content
	}
	return meta, body
}

// firstHeading 取第一个一级标题作为标题。
func firstHeading(content string) string {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "# "))
		}
	}
	return ""
}

// memoryBlock 是一段「## 主题」记忆。
type memoryBlock struct {
	Topic   string
	Body    string
	Basis   string
	Sources []string
}

// parseMemoryBlocks 把「## 主题」分块，并提取依据与来源文件。
func parseMemoryBlocks(content string) []memoryBlock {
	blocks := make([]memoryBlock, 0)
	lines := strings.Split(content, "\n")
	cur := memoryBlock{}
	flush := func() {
		if strings.TrimSpace(cur.Topic) != "" {
			cur.Body = strings.TrimSpace(cur.Body)
			blocks = append(blocks, cur)
		}
		cur = memoryBlock{}
	}
	for _, line := range lines {
		if strings.HasPrefix(line, "## ") {
			flush()
			cur.Topic = strings.TrimSpace(strings.TrimPrefix(line, "## "))
			continue
		}
		if strings.TrimSpace(cur.Topic) == "" {
			continue
		}
		cur.Body += line + "\n"
		if v := fieldValue(line, "依据"); v != "" && cur.Basis == "" {
			cur.Basis = v
		}
		if v := fieldValue(line, "文件"); v != "" {
			cur.Sources = append(cur.Sources, v)
		}
	}
	flush()
	return blocks
}

// fieldValue 从「- **字段**：值」行取出值。
func fieldValue(line, field string) string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "-")
	line = strings.TrimSpace(line)
	line = strings.ReplaceAll(line, "**", "")
	for _, sep := range []string{"：", ":"} {
		prefix := field + sep
		if strings.HasPrefix(line, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(line, prefix))
		}
	}
	return ""
}

// metaStrings 把 front matter 中的字符串或字符串列表统一成切片。
func metaStrings(meta map[string]any, keys ...string) []string {
	for _, k := range keys {
		v, ok := meta[k]
		if !ok {
			continue
		}
		switch t := v.(type) {
		case string:
			if strings.TrimSpace(t) != "" {
				return []string{strings.TrimSpace(t)}
			}
		case []any:
			out := make([]string, 0, len(t))
			for _, x := range t {
				if s, ok := x.(string); ok && strings.TrimSpace(s) != "" {
					out = append(out, strings.TrimSpace(s))
				}
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	return nil
}
