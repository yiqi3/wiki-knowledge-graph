package retrieval

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestNormalizeTextChinese(t *testing.T) {
	got := NormalizeText("项目定位")
	want := []string{"项", "项目", "目", "目定", "定", "定位", "位"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for _, tok := range []string{"项目", "目定", "定位"} {
		if !hasToken(NormalizeText("项目定位"), tok) {
			t.Fatalf("连续中文应产出相邻二元组 %q", tok)
		}
	}
	if hasToken(NormalizeText("项目 与 定位"), "项目定位") {
		t.Fatal("被空格隔开的两个词不应拼出跨词二元组")
	}
	spaced := NormalizeText("项目 与 定位")
	for _, tok := range []string{"项目", "定位"} {
		if !hasToken(spaced, tok) {
			t.Fatalf("缺少词内二元组 %q: %v", tok, spaced)
		}
	}
	if hasToken(spaced, "目定") || hasToken(spaced, "与定") {
		t.Fatalf("跨词二元组不应参与相邻二元组: %v", spaced)
	}
}

func TestNormalizeTextIdentifiers(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"TokenPlan", []string{"tokenplan", "token", "plan"}},
		{"tokenplan", []string{"tokenplan"}},
		{"quota.go", []string{"quota", "go"}},
		{"net/http", []string{"net", "http"}},
		{"snake_case", []string{"snakecase", "snake", "case"}},
		{"camelCase", []string{"camelcase", "camel", "case"}},
		{"HTTPServer", []string{"httpserver", "http", "server"}},
		{"GetUserID", []string{"getuserid", "get", "user", "id"}},
		{"  ,.;!?  ", nil},
		// 英文与汉字交界不生成跨文种二元组，查询「中文」仍能命中「中文」。
		{"Mix中文TokenPlan", []string{"mix", "中", "中文", "文", "tokenplan", "token", "plan"}},
	}
	for _, c := range cases {
		got := NormalizeText(c.in)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("NormalizeText(%q)=%v want %v", c.in, got, c.want)
		}
	}
}

func TestNormalizeQueryMatchesText(t *testing.T) {
	in := "项目定位 TokenPlan quota.go"
	if !reflect.DeepEqual(NormalizeQuery(in), NormalizeText(in)) {
		t.Fatalf("查询侧应与索引侧同一套分词：query=%v text=%v", NormalizeQuery(in), NormalizeText(in))
	}
	if got := NormalizeQuery(""); len(got) != 0 {
		t.Fatalf("空查询应返回空: %v", got)
	}
}

func TestNormalizeTextDedupAndLimit(t *testing.T) {
	got := NormalizeText("tokenplan TokenPlan token_plan")
	if !reflect.DeepEqual(got, []string{"tokenplan", "token", "plan"}) {
		t.Fatalf("重复词元应去重保序: %v", got)
	}
	var b strings.Builder
	for i := 0; i < 400; i++ {
		b.WriteString("字")
	}
	if got := NormalizeText(b.String()); len(got) > maxIndexTokens {
		t.Fatalf("索引侧词元数 %d 超过上限 %d", len(got), maxIndexTokens)
	}
	if got := NormalizeQuery("中文查询"); len(got) == 0 || len(got) > maxQueryTokens {
		t.Fatalf("查询侧词元数异常: %d", len(got))
	}
}

func TestNormalizeTokensAreQuerySafe(t *testing.T) {
	for _, tok := range NormalizeText("TokenPlan quota.go net/http snake_case 项目定位 {a[b]}") {
		if tok == "" {
			t.Fatal("不应产生空词元")
		}
		for _, r := range tok {
			ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || (r >= 0x4e00 && r <= 0x9fff)
			if !ok {
				t.Fatalf("词元 %q 含存储层会丢弃的字符", tok)
			}
		}
	}
}

func hasToken(tokens []string, want string) bool {
	for _, tok := range tokens {
		if tok == want {
			return true
		}
	}
	return false
}

func TestIndexLateTerms(t *testing.T) {
	var text strings.Builder
	for i := 0; i < 400; i++ {
		text.WriteString(strconv.Itoa(i) + " ")
	}
	text.WriteString("变更尾部内容")
	if !hasToken(NormalizeText(text.String()), "尾部") {
		t.Fatal("文件后部的中文词元丢失")
	}
}
