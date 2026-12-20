package quality

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadCasesAndCoverage(t *testing.T) {
	cases, err := LoadDir("../cases")
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 48 {
		t.Fatalf("样本数应固定为48，实际 %d", len(cases))
	}
	counts := map[string]int{}
	for _, c := range cases {
		counts[c.Category]++
	}
	for _, category := range Categories {
		if counts[category] != 6 {
			t.Fatalf("%s 应有6条，实际 %d", category, counts[category])
		}
	}
	hash, err := HashCases(cases)
	if err != nil || len(hash) != 64 {
		t.Fatalf("题库摘要异常: %q %v", hash, err)
	}
}

func TestLoadDirRejectsBrokenCases(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, list []Case) {
		t.Helper()
		data, err := json.Marshal(list)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	valid := Case{ID: "a", Category: "用途", Claim: "func 用于处理。", Section: 1,
		Evidence: []Evidence{{ID: 1, Code: "func Run(){}"}}, Expected: Supported, Rationale: "证据一致。"}
	bad := []Case{
		{},
		{ID: "a", Category: "未知", Claim: "x", Section: 1, Evidence: valid.Evidence, Expected: Supported, Rationale: "x"},
		{ID: "a", Category: "用途", Claim: "x", Section: 8, Evidence: valid.Evidence, Expected: Supported, Rationale: "x"},
		{ID: "a", Category: "用途", Claim: "x", Section: 1, Expected: Supported, Rationale: "x"},
		{ID: "a", Category: "用途", Claim: "x", Section: 1, Evidence: valid.Evidence, Expected: "maybe", Rationale: "x"},
		{ID: "a", Category: "用途", Claim: "x", Section: 1, Evidence: valid.Evidence, Expected: Supported},
		{ID: "a", Category: "用途", Claim: "x", Section: 1, Evidence: valid.Evidence, Expected: Supported, Rationale: "x", Context: []Section{{Index: 1, Text: "相同章节"}}},
	}
	for i, c := range bad {
		write("bad.json", []Case{c})
		if _, err := LoadDir(dir); err == nil {
			t.Fatalf("第 %d 个非法用例未被拒绝", i)
		}
		if err := os.Remove(filepath.Join(dir, "bad.json")); err != nil {
			t.Fatal(err)
		}
	}
	write("good.json", []Case{valid})
	if _, err := LoadDir(dir); err != nil {
		t.Fatal(err)
	}
	write("dup.json", []Case{valid})
	if _, err := LoadDir(dir); err == nil || !strings.Contains(err.Error(), "重复") {
		t.Fatal("跨文件重复编号未拒绝")
	}
}
