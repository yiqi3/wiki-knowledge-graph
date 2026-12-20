package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
	wiki "repo-wiki/internal/wikiexport"
)

func TestBookCLI(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("RW_AI_URL", "")
	if err := os.MkdirAll("repo/.git", 0700); err != nil {
		t.Fatal(err)
	}
	save := func(name, s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join("repo", name), []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	save("main.go", "package app\nfunc Run(){Load()}\n")
	save("loader.go", "package app\nfunc Load(){}\n")
	save("说明 (测试).md", "# 项目说明")
	save("config.yaml", "secret: do-not-index")
	run := func(expect bool, action string, flags ...string) wiki.Result {
		t.Helper()
		var out bytes.Buffer
		err := Run(context.Background(), "wiki", append([]string{action, "-repo", "repo"}, flags...), &out, io.Discard)
		if (err == nil) != expect {
			t.Fatalf("%s %v: %s", action, err, out.Bytes())
		}
		var r wiki.Result
		if err == nil && json.Unmarshal(out.Bytes(), &r) != nil {
			t.Fatal(out.String())
		}
		return r
	}
	plan := run(true, "plan")
	if plan.Files != 3 || plan.Pages != 1 || len(plan.Plan) != 1 {
		t.Fatal(plan)
	}
	if _, err := os.Stat("repo/wiki"); !os.IsNotExist(err) {
		t.Fatal("预览写入了产物")
	}
	first := run(true, "build", "-ai")
	if first.Failed != 1 || first.Cards != 4 || first.Written == 0 {
		t.Fatal(first)
	}
	if r := run(true, "build"); r.Written != 0 || r.Unchanged != first.Written {
		t.Fatal(r)
	}
	run(true, "check")
	page := filepath.Join("wiki", plan.Plan[0].Page)
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join("repo", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if !strings.Contains(read(page), "file://loader.go#L2") || !strings.Contains(read(page), "mermaid") {
		t.Fatal("调用证据缺失")
	}
	var meta struct {
		Sources []string `yaml:"source_files"`
		Status  string   `yaml:"status"`
	}
	card := read("wiki/knowledge/zh/" + plan.Plan[0].ID + "/概述.md")
	if yaml.Unmarshal([]byte(strings.Split(card, "---")[1]), &meta) != nil || len(meta.Sources) != 3 || meta.Status != "pending_verification" {
		t.Fatal(meta)
	}
	manual := "<!-- human-edited: start id=\"note\" -->\n人工复核\n<!-- human-edited: end -->"
	save(page, read(page)+"\n"+manual+"\n")
	save("loader.go", "package app\n\nfunc Load(){}\n")
	run(false, "check")
	if r := run(true, "build"); r.Written == 0 || r.Unchanged == 0 {
		t.Fatal(r)
	}
	if !strings.Contains(read(page), manual) || !strings.Contains(read(page), "file://loader.go#L3") {
		t.Fatal("手工区块或引用丢失")
	}
	run(true, "check")
	if err := os.Remove("repo/说明 (测试).md"); err != nil {
		t.Fatal(err)
	}
	if r := run(true, "build"); r.Pages != 0 || r.Archived != 1 {
		t.Fatal(r)
	}
	run(true, "check")
	save("wiki/README.md", "用户内容")
	run(false, "build")
	if read("wiki/README.md") != "用户内容" {
		t.Fatal("覆盖人工文件")
	}
}
