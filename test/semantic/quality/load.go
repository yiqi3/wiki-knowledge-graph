package quality

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// LoadDir 读取目录下全部 JSON 用例并做标注完整性检查；文件按名称排序以固定顺序。
func LoadDir(dir string) ([]Case, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("读取语义基准目录失败")
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	var cases []Case
	seen := map[string]bool{}
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("读取语义基准文件失败: %s", name)
		}
		var list []Case
		if err := json.Unmarshal(data, &list); err != nil {
			return nil, fmt.Errorf("解析语义基准文件失败: %s", name)
		}
		for _, c := range list {
			if err := Validate(c, seen); err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			seen[c.ID] = true
			cases = append(cases, c)
		}
	}
	if len(cases) == 0 {
		return nil, fmt.Errorf("语义基准目录没有用例")
	}
	return cases, nil
}

// Validate 只检查评测数据本身，不依赖知识库或网络。
func Validate(c Case, seen map[string]bool) error {
	switch {
	case strings.TrimSpace(c.ID) == "":
		return fmt.Errorf("用例缺少编号")
	case seen[c.ID]:
		return fmt.Errorf("用例编号重复: %s", c.ID)
	case !contains(Categories, c.Category):
		return fmt.Errorf("%s: 未知分类 %q", c.ID, c.Category)
	case strings.TrimSpace(c.Claim) == "":
		return fmt.Errorf("%s: 声明为空", c.ID)
	case c.Section < 1 || c.Section > 7:
		return fmt.Errorf("%s: 章节编号越界 %d", c.ID, c.Section)
	case len(c.Evidence) == 0:
		return fmt.Errorf("%s: 缺少证据", c.ID)
	case c.Expected != Supported && c.Expected != Unsupported:
		return fmt.Errorf("%s: 期望值非法 %q", c.ID, c.Expected)
	case strings.TrimSpace(c.Rationale) == "":
		return fmt.Errorf("%s: 缺少判定依据", c.ID)
	}
	for i, e := range c.Evidence {
		if strings.TrimSpace(e.Code) == "" && strings.TrimSpace(e.Summary) == "" && strings.TrimSpace(e.Effect) == "" {
			return fmt.Errorf("%s: 证据 %d 为空", c.ID, i+1)
		}
		if e.ID == 0 && len(c.Evidence) > 1 {
			return fmt.Errorf("%s: 多证据时必须给出编号", c.ID)
		}
	}
	for _, s := range c.Context {
		if s.Index < 1 || s.Index > 7 || strings.TrimSpace(s.Text) == "" {
			return fmt.Errorf("%s: 上下文章节非法 %d", c.ID, s.Index)
		}
		if s.Index == c.Section {
			return fmt.Errorf("%s: 上下文不能与当前章节相同", c.ID)
		}
	}
	return nil
}

// HashCases 对固定顺序的语义内容计算摘要，用于识别历史结果对应的题库版本。
func HashCases(cases []Case) (string, error) {
	data, err := json.Marshal(cases)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
