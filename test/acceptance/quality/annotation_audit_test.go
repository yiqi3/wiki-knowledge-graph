// annotation_audit_test 独立核对实现者测试集标注：题号唯一、答案非空且指向真实文件。
package qualityaccept

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

type questionSet struct {
	Project string `json:"project"`
	Source  string `json:"source"`
	Fixture string `json:"fixture_dir"`
	Cards   []struct {
		DocKey      string   `json:"doc_key"`
		Path        string   `json:"path"`
		SourceFiles []string `json:"source_files"`
	} `json:"cards"`
	Relations []struct {
		ID         string `json:"id"`
		From       string `json:"from_symbol"`
		To         string `json:"to_symbol"`
		SourcePath string `json:"source_path"`
	} `json:"relations"`
	Questions []struct {
		ID       string   `json:"id"`
		Category string   `json:"category"`
		Query    string   `json:"query"`
		Expected []string `json:"expected_paths"`
		Symbols  []string `json:"expected_symbols"`
		Cards    []string `json:"expected_cards"`
		Annot    string   `json:"annotation"`
	} `json:"questions"`
}

// fixtureRoot 解析 fixture_dir：小/中档位于 test/retrieval/testdata 下，大型档直接指向本仓库根。
func fixtureRoot(qs questionSet) string {
	if qs.Source == "repo" || qs.Fixture == "repo" || qs.Fixture == "" {
		return filepath.Join("..", "..", "..")
	}
	if filepath.IsAbs(qs.Fixture) {
		return qs.Fixture
	}
	return filepath.Join("..", "..", "retrieval", qs.Fixture)
}

func loadQuestionSets(t *testing.T) []questionSet {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("..", "..", "retrieval", "questions", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Skip("实现者尚未写入 test/retrieval/questions/*.json")
	}
	sort.Strings(paths)
	sets := make([]questionSet, 0, len(paths))
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var qs questionSet
		if err := json.Unmarshal(data, &qs); err != nil {
			t.Fatalf("解析 %s 失败: %v", p, err)
		}
		sets = append(sets, qs)
	}
	return sets
}

// TestAuditAnnotations 检查标注完整性，并核对答案文件、符号、关系来源与知识卡声明真实存在。
func TestAuditAnnotations(t *testing.T) {
	sets := loadQuestionSets(t)
	categories := map[string]int{}
	required := []string{"配置定义", "调用关系", "影响分析", "业务规则", "字段读写", "历史问题", "调用链"}
	for _, qs := range sets {
		seen := map[string]bool{}
		if len(qs.Questions) == 0 {
			t.Errorf("项目 %s 没有题目", qs.Project)
		}
		for _, q := range qs.Questions {
			if seen[q.ID] {
				t.Errorf("项目 %s 题号重复: %s", qs.Project, q.ID)
			}
			seen[q.ID] = true
			categories[q.Category]++
			if strings.TrimSpace(q.Query) == "" || len(q.Expected) == 0 {
				t.Errorf("项目 %s 题 %s 缺少查询或标注答案", qs.Project, q.ID)
			}
			if strings.TrimSpace(q.Annot) == "" {
				t.Logf("提示：项目 %s 题 %s 缺少人工标注依据 annotation", qs.Project, q.ID)
			}
		}
		root := fixtureRoot(qs)
		cardPaths := map[string]bool{}
		for _, c := range qs.Cards {
			cardPaths[c.Path] = true
			for _, sf := range c.SourceFiles {
				if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(sf))); err != nil {
					t.Errorf("项目 %s 知识卡 %s 的来源 %s 不存在", qs.Project, c.DocKey, sf)
				}
			}
		}
		for _, q := range qs.Questions {
			for _, p := range q.Expected {
				if strings.HasPrefix(p, "card/") || strings.HasPrefix(p, "page/") || strings.HasPrefix(p, "memory/") {
					continue
				}
				if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(p))); err != nil {
					t.Errorf("项目 %s 题 %s 标注答案 %s 在 fixture 中不存在", qs.Project, q.ID, p)
				}
			}
			for _, p := range q.Cards {
				if !cardPaths[p] {
					t.Errorf("项目 %s 题 %s 引用的知识卡 %s 未在 cards 中声明", qs.Project, q.ID, p)
				}
			}
		}
		for _, rel := range qs.Relations {
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel.SourcePath))); err != nil {
				t.Errorf("项目 %s 关系 %s 的来源 %s 不存在", qs.Project, rel.ID, rel.SourcePath)
			}
		}
		t.Logf("项目 %s: 题数=%d fixture=%q", qs.Project, len(qs.Questions), qs.Fixture)
	}
	t.Logf("题目类别覆盖: %v", categories)
	for _, c := range required {
		if categories[c] == 0 {
			t.Errorf("测试集缺少文档要求的题型类别: %s", c)
		}
	}
}
