package quality

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/scanner"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type realSet struct {
	Project   string         `json:"project"`
	Questions []realQuestion `json:"questions"`
	Chains    []chainSpec    `json:"chains"`
}

type realQuestion struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Query    string   `json:"query"`
	Ref      string   `json:"ref,omitempty"`
	Scope    string   `json:"scope,omitempty"`
	Evidence []string `json:"evidence"`
	Basis    string   `json:"basis"`
}

type chainSpec struct {
	ID    string   `json:"id"`
	Nodes []string `json:"nodes"`
	Basis string   `json:"basis"`
}

func loadReal(dir, id string) (realSet, error) {
	b, err := os.ReadFile(filepath.Join(dir, "real", id+".json"))
	if err != nil {
		return realSet{}, fmt.Errorf("读取 %s 题集失败", id)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var set realSet
	if err := dec.Decode(&set); err != nil {
		return set, fmt.Errorf("%s 标注解析失败: %w", id, err)
	}
	if dec.Decode(&struct{}{}) != io.EOF || set.Project != id || len(set.Questions) == 0 || len(set.Chains) == 0 {
		return set, fmt.Errorf("%s 缺少题目、调用链或项目标识不匹配", id)
	}
	return set, nil
}

// 校验器独立于 Tree-sitter、全文索引与排序。注释、字符串及子串不能给源码标注作证。
func sourceTokens(files map[string]string) map[string]map[string]bool {
	byPath := map[string]map[string]bool{}
	for path, body := range files {
		if !strings.HasSuffix(path, ".go") {
			continue
		}
		var sc scanner.Scanner
		file := token.NewFileSet().AddFile(path, -1, len(body))
		sc.Init(file, []byte(body), func(token.Position, string) {}, 0)
		names := map[string]bool{}
		for {
			_, tok, lit := sc.Scan()
			if tok == token.EOF {
				break
			}
			if tok == token.IDENT {
				names[lit] = true
			}
		}
		byPath[path] = names
	}
	return byPath
}

func (s realSet) validate(files map[string]string) error {
	tokens := sourceTokens(files)
	seen, queries := map[string]bool{}, map[string]bool{}
	for _, q := range s.Questions {
		key := q.Scope + "\x00" + strings.TrimSpace(q.Query)
		if seen[q.ID] || queries[key] || strings.TrimSpace(q.ID) == "" || strings.TrimSpace(q.Query) == "" || strings.TrimSpace(q.Basis) == "" {
			return fmt.Errorf("%s 题号、查询或依据缺失或重复", q.ID)
		}
		seen[q.ID], queries[key] = true, true
		if err := q.validate(tokens); err != nil {
			return fmt.Errorf("%s: %w", q.ID, err)
		}
	}
	for _, c := range s.Chains {
		if seen[c.ID] || strings.TrimSpace(c.ID) == "" || strings.TrimSpace(c.Basis) == "" || len(c.Nodes) < 2 {
			return fmt.Errorf("调用链 %s 标注不完整或重复", c.ID)
		}
		seen[c.ID] = true
		for _, node := range c.Nodes {
			path, name, _ := strings.Cut(node, "#")
			if !tokens[path][name] {
				return fmt.Errorf("调用链 %s 缺少符号 %s", c.ID, node)
			}
		}
	}
	return nil
}

func (q realQuestion) validate(tokens map[string]map[string]bool) error {
	count := len(q.Evidence)
	switch q.Kind {
	case "reject":
		if count > 0 || q.Ref != "" {
			return fmt.Errorf("拒答题不能有正例")
		}
		return nil
	case "lookup":
		if count == 0 || count >= 5 {
			return fmt.Errorf("定位题应有一至四处依据")
		}
	case "impact", "workflow":
		if count < 5 {
			return fmt.Errorf("跨文件题至少需要五处依据")
		}
	default:
		return fmt.Errorf("未知题型")
	}
	covered := map[string]bool{}
	for _, e := range q.Evidence {
		path, sym, _ := strings.Cut(e, "#")
		if !tokens[path][sym] || covered[path] || q.Ref != "" && sym != q.Ref {
			return fmt.Errorf("依据 %s 重复或与源码不符", e)
		}
		covered[path] = true
	}
	if q.Ref == "" {
		return nil
	}
	if !strings.Contains(q.Query, q.Ref) || q.Scope != "" {
		return fmt.Errorf("完整引用题必须点名标识符且覆盖整个项目")
	}
	for path, names := range tokens {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		if names[q.Ref] != covered[path] {
			return fmt.Errorf("引用清单需要复核 %s", path)
		}
	}
	return nil
}
