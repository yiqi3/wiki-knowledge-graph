package context

import (
	"context"
	"strings"
	"testing"

	"repo-wiki/internal/model"
)

type fakeStore struct {
	hits  []model.DocHit
	files []model.FileEntry
}

func (f fakeStore) SearchDocs(tokens []string, limit int) ([]model.DocHit, error) {
	if len(tokens) == 0 {
		return nil, nil
	}
	return f.hits, nil
}
func (f fakeStore) ListFiles() ([]model.FileEntry, error) { return f.files, nil }
func (f fakeStore) GetFile(path string) (model.FileEntry, bool, error) {
	for _, fe := range f.files {
		if fe.Path == path {
			return fe, true, nil
		}
	}
	return model.FileEntry{}, false, nil
}

func TestIdentifyTask(t *testing.T) {
	cases := []struct {
		q, explicit string
		task        model.TaskType
		source      string
	}{
		{"修改用户登录会影响哪些地方", "", model.TaskImpactAnalysis, "auto"},
		{"为什么报错", "", model.TaskCodeExplain, "auto"},
		{"修复登录失败", "", model.TaskBugFix, "auto"},
		{"随便看看", "", model.TaskCodeExplain, "fallback"},
		{"随便", "bug_fix", model.TaskBugFix, "explicit"},
	}
	for _, c := range cases {
		task, src := identifyTask(c.q, c.explicit)
		if task != c.task || src != c.source {
			t.Fatalf("查询 %q: 期望 %s/%s 实际 %s/%s", c.q, c.task, c.source, task, src)
		}
	}
}

func TestExtractKeywordsFiltersNoise(t *testing.T) {
	kws := extractKeywords("修改用户登录流程 的 那个 的")
	if len(kws) == 0 || len(kws) > maxKeywords {
		t.Fatalf("关键词数量异常: %v", kws)
	}
	for _, k := range kws {
		if k == "的" || len([]rune(k)) < 2 {
			t.Fatalf("关键词含噪声: %v", kws)
		}
	}
}

func TestBuildEmptyQueryRejected(t *testing.T) {
	e := New(fakeStore{}, DefaultOptions())
	if _, err := e.Build(context.Background(), Request{Query: "   "}); err == nil {
		t.Fatal("空查询必须报错")
	}
}

func TestBuildNoHitsBlocked(t *testing.T) {
	e := New(fakeStore{}, DefaultOptions())
	resp, err := e.Build(context.Background(), Request{Query: "不存在的功能"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Gaps.Status != "blocked" || resp.Gaps.Reason != "not_found" {
		t.Fatalf("无命中必须返回 blocked/not_found: %+v", resp.Gaps)
	}
	if resp.Confidence != model.ConfidenceLow || len(resp.Knowledge) != 0 {
		t.Fatalf("无命中应为低置信度且无知识: %+v", resp)
	}
	if len(resp.Suggestions) == 0 {
		t.Fatal("无命中应给出源码验证建议")
	}
	if len(resp.Relations.Items) == 0 && resp.Relations.Enabled {
		t.Fatal("未启用时不应伪造关系")
	}
}

func TestBuildSevenSectionsAndLimits(t *testing.T) {
	hits := make([]model.DocHit, 0, 8)
	for i := 0; i < 8; i++ {
		p := string(rune('a'+i)) + ".go"
		hits = append(hits, model.DocHit{Key: "file:" + p, Kind: "file", Path: p, Title: "f" + p, Snippet: strings.Repeat("代码", 20), Score: 10 - float64(i)})
	}
	fs := fakeStore{hits: hits, files: []model.FileEntry{{Path: "a.go"}}}
	e := New(fs, DefaultOptions())
	resp, err := e.Build(context.Background(), Request{Query: "修改登录流程", TaskType: "bug_fix", IncludeRelations: true, IncludeHistory: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Knowledge) == 0 || len(resp.Knowledge) > 5 {
		t.Fatalf("知识对象应在 1..5 之间: %d", len(resp.Knowledge))
	}
	if resp.Task.TaskType != model.TaskBugFix || resp.Task.TaskTypeSource != "explicit" {
		t.Fatalf("显式任务类型未生效: %+v", resp.Task)
	}
	if resp.Task.Keywords == nil || resp.Task.TargetModules == nil || resp.Task.RelatedSymbols == nil {
		t.Fatal("任务识别各字段应存在（空切片而非 null）")
	}
	if resp.Budget.MaxItems != 5 || resp.Budget.MaxItemTokens != 1200 {
		t.Fatalf("预算回执默认值不对: %+v", resp.Budget)
	}
	if resp.Confidence == model.ConfidenceLow {
		t.Fatalf("有高分命中不应为低置信度: %+v", resp.Knowledge)
	}
}

func TestBuildBudgetTrimmingRecordsGap(t *testing.T) {
	hits := []model.DocHit{
		{Key: "k1", Kind: "card", Path: "c1.md", Title: "t1", Snippet: strings.Repeat("中", 900), Score: 10},
		{Key: "k2", Kind: "card", Path: "c2.md", Title: "t2", Snippet: strings.Repeat("中", 900), Score: 9},
		{Key: "k3", Kind: "card", Path: "c3.md", Title: "t3", Snippet: strings.Repeat("中", 900), Score: 8},
	}
	e := New(fakeStore{hits: hits}, DefaultOptions())
	resp, err := e.Build(context.Background(), Request{Query: "修改配置参数", TaskType: "config_change", TokenBudget: 1200, MaxItemTokens: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Budget.Used > resp.Budget.Effective {
		t.Fatalf("用量不得超预算: %+v", resp.Budget)
	}
	found := false
	for _, g := range resp.Gaps.Items {
		if g.Type == "found_not_read" {
			found = true
		}
	}
	if !found {
		t.Fatalf("被预算剔除的对象应记为 found_not_read 缺口: %+v", resp.Gaps)
	}
}

func TestBuildLargeItemRejectedAtomically(t *testing.T) {
	hits := []model.DocHit{{Key: "k1", Kind: "card", Path: "big.md", Title: "t", Snippet: strings.Repeat("长", 2000), Score: 10}}
	e := New(fakeStore{hits: hits}, DefaultOptions())
	resp, err := e.Build(context.Background(), Request{Query: "查配置", TaskType: "config_change", MaxItemTokens: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Knowledge) != 0 {
		t.Fatalf("超单条上限应整条剔除而不是截断: %+v", resp.Knowledge)
	}
	found := false
	for _, g := range resp.Gaps.Items {
		if g.Reason == "item_too_large" {
			found = true
		}
	}
	if !found {
		t.Fatalf("应记录 item_too_large 缺口: %+v", resp.Gaps)
	}
}

func TestEstimateTokens(t *testing.T) {
	if got := EstimateTokens("中文四个字"); got != 5 {
		t.Fatalf("中文按字计数: %d", got)
	}
	if got := EstimateTokens("abcdefgh"); got != 2 {
		t.Fatalf("ASCII 按 4 字符计数: %d", got)
	}
	if EstimateTokens("") != 0 {
		t.Fatal("空串应为 0")
	}
}

func TestBuildSourceNotIndexedGap(t *testing.T) {
	hits := []model.DocHit{{Key: "file:x.go", Kind: "file", Path: "x.go", Title: "x.go", Snippet: "func x", Score: 10}}
	e := New(fakeStore{hits: hits}, DefaultOptions())
	resp, err := e.Build(context.Background(), Request{Query: "x.go 做什么", TaskType: "code_explain"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, g := range resp.Gaps.Items {
		if g.Type == "source_not_indexed" {
			found = true
		}
	}
	if !found {
		t.Fatalf("源码未在文件索引时应报 source_not_indexed: %+v", resp.Gaps)
	}
}
