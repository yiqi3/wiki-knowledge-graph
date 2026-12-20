// questions 加载 test/retrieval/questions/*.json 的题目集。
package quality

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// LoadQuestionSets 按文件名排序加载目录下的全部题目集，要求题号非空且不重复。
func LoadQuestionSets(dir string) ([]QuestionSet, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		return nil, fmt.Errorf("题目集目录 %s 下没有 JSON", dir)
	}
	sets := make([]QuestionSet, 0, len(paths))
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		var qs QuestionSet
		if err := json.Unmarshal(data, &qs); err != nil {
			return nil, fmt.Errorf("解析 %s 失败: %w", filepath.Base(p), err)
		}
		if err := validateSet(qs); err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(p), err)
		}
		sets = append(sets, qs)
	}
	return sets, nil
}

func validateSet(qs QuestionSet) error {
	if qs.Project == "" {
		return fmt.Errorf("缺少 project")
	}
	if len(qs.Questions) == 0 {
		return fmt.Errorf("项目 %s 没有题目", qs.Project)
	}
	seen := make(map[string]bool, len(qs.Questions))
	for _, q := range qs.Questions {
		if q.ID == "" || q.Query == "" {
			return fmt.Errorf("题目缺少 id 或 query")
		}
		if seen[q.ID] {
			return fmt.Errorf("题号重复: %s", q.ID)
		}
		seen[q.ID] = true
		if len(q.ExpectedPaths) == 0 || len(toSet(q.ExpectedPaths)) != len(q.ExpectedPaths) || containsPath(q.ExpectedPaths, "") {
			return fmt.Errorf("题目 %s 的答案路径为空或重复", q.ID)
		}
		if q.Annotation == "" {
			return fmt.Errorf("题目 %s 缺少 annotation 标注依据", q.ID)
		}
	}
	return nil
}
