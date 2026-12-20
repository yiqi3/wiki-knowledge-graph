package wikiexport

import (
	"fmt"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"

	"repo-wiki/internal/graph"
	"repo-wiki/internal/model"
)

func quickFixture(t *testing.T, module string, files map[string]string) *catalog {
	t.Helper()
	a := newAudit(module)
	c := &catalog{Whole: unit{ID: "project", modulePath: module}}
	for name, text := range files {
		data := []byte(text)
		f := &source{FileEntry: model.FileEntry{Path: name}, Build: graph.GoScope(name, data)}
		f.Test = f.Build.Test
		f.prepareSource(a, data)
		c.Whole.Files = append(c.Whole.Files, f)
	}
	c.Units = group(c.Whole.Files)
	a.check()
	a.prepareQuick(c)
	return c
}

func TestQuickStartProductionAndExamples(t *testing.T) {
	files := map[string]string{
		"core/a.go":       "package data\nfunc First(){}\nfunc Parse(v string) (int,error){panic(\"never-run\")}",
		"core/b_test.go":  "package data_test\nimport x \"example.org/lib/core\"\nfunc ExampleParse(){x.Parse(\"secret\")}\nfunc Marshal(s string)(string,error){return s,nil}",
		"core/private.go": "//go:build ignore\n\npackage data\nfunc Other(){}",
		"cmd/run.go":      "package main\nfunc main() {}",
		"pkg/only.go":     "package only\ntype Item struct{}",
		"private/lib.go":  "package data\nfunc hidden(){}",
	}
	c := quickFixture(t, "example.org/lib", files)
	body := c.Whole.quickStart()
	for _, want := range []string{"data.Parse", "func Parse(v string) (int, error)", "api \"example.org/lib/core\"", `api.Parse("42")`, "if err != nil", "fmt.Println(value)", "core/a.go#L3", "Example 调用", "core/b_test.go#L3", "func main()", "type Item", "private/lib.go#L1"} {
		if !strings.Contains(body, want) {
			t.Errorf("缺少 %s\n%s", want, body)
		}
	}
	for _, bad := range []string{"secret", "never-run", "Marshal", "Other", "hidden", "private.go"} {
		if strings.Contains(body, bad) {
			t.Fatal(bad, body)
		}
	}
	slices.Reverse(c.Whole.Files)
	if c.Whole.quickStart() != body {
		t.Fatal("顺序影响入口选择")
	}
	for _, m := range c.Units {
		s := m.quickStart()
		if strings.Count(s, "\n") >= 25 {
			t.Fatal("模块超长", s)
		}
		if strings.Contains(s, "data.Parse") {
			checkQuickSyntax(t, s)
		}
	}
	checkQuickSyntax(t, body)
}

func checkQuickSyntax(t *testing.T, body string) {
	t.Helper()
	_, code, ok := strings.Cut(body, "```go\n")
	if !ok {
		t.Fatal("缺少代码", body)
	}
	code, _, ok = strings.Cut(code, "```")
	if _, err := parser.ParseFile(token.NewFileSet(), "", code, 0); !ok || err != nil {
		t.Fatal(err, body)
	}
}

func TestQuickFallback(t *testing.T) {
	for _, module := range []string{"", "C:/Users/private", "https://private@example.com", "a/../private", "private\n```"} {
		body := quickFixture(t, module, map[string]string{"a.go": "package data\nfunc Valid(b []byte)bool{return true}"}).Whole.quickStart()
		if !strings.Contains(body, `Valid([]byte("42"))`) || !strings.Contains(body, "同包") || strings.Contains(body, "private") || strings.Contains(body, "go run") || strings.Contains(body, "err !=") {
			t.Fatal(body)
		}
		checkQuickSyntax(t, body)
	}
	for _, decl := range []string{
		"func Remove(path string)bool{return true}",
		"func Parse[T any](t T) int{return 1}",
		"func Parse(t ...int) int{return 1}",
		"func Parse(v string)(string,bool){return v,true}",
		"type T struct{};func (T) Parse(v string)int{return 1}",
		"func Parse(t func())int{return 1}",
	} {
		body := quickFixture(t, "example.org/demo", map[string]string{"a.go": "package data\n" + decl}).Whole.quickStart()
		if strings.Contains(body, "```go") || !strings.Contains(body, "本范围缺少") {
			t.Fatal(body)
		}
	}
}

func TestQuickAllPackages(t *testing.T) {
	files := map[string]string{}
	for i := range 70 {
		files[fmt.Sprintf("p%d/a.go", i)] = `package data
func Marshal(v any)([]byte,error){return nil,nil}`
	}
	body := quickFixture(t, "example.org/demo", files).Whole.quickStart()
	if strings.Count(body, "\n") >= 45 || strings.Count(body, "func Marshal") != 70 || !strings.Contains(body, `api.Marshal("demo")`) {
		t.Fatal(body)
	}
}

func TestQuickOpaqueAndForeign(t *testing.T) {
	c := quickFixture(t, "example.org/demo", map[string]string{
		"a.go":             "package data\ntype Value struct{secret string}\nfunc Parse(s string)(Value,error){return Value{},nil}",
		"third_party/a.go": "package extra\nfunc Marshal(v any)(string,error){return \"secret\",nil}",
	})
	body := c.Whole.quickStart()
	if !strings.Contains(body, `fmt.Printf("%T\n", value)`) || strings.Contains(body, "extra") || strings.Contains(body, "secret") {
		t.Fatal(body)
	}
	checkQuickSyntax(t, body)
}
