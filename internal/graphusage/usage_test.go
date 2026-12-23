// usage_test 覆盖图谱证据的记录、读取以及提交前脚本对证据的判定。
package graphusage

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "core.hooksPath=/dev/null"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v 失败: %v %s", args, err, out)
	}
}

// gateRepo 建立含一个符号与一次提交的最小仓库，供脚本级测试使用。
func gateRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nfunc foo() {\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "main.go")
	runGit(t, dir, "commit", "-q", "-m", "init")
	if err := os.MkdirAll(filepath.Join(dir, "wiki"), 0o700); err != nil {
		t.Fatal(err)
	}
	seedGraph(t, filepath.Join(dir, "wiki", "project.db"))
	return dir
}

// seedGraph 用临时 Python 写最小 graph_nodes 表，避免测试携带数据库产物。
func seedGraph(t *testing.T, path string) {
	t.Helper()
	script := strings.Join([]string{
		"import sqlite3,sys",
		"db=sqlite3.connect(sys.argv[1])",
		"db.execute('create table if not exists graph_nodes(path text,name text,start_line int,end_line int,kind text)')",
		"db.execute('insert into graph_nodes(path,name,start_line,end_line,kind) values(?,?,?,?,?)',('main.go','foo',1,3,'symbol'))",
		"db.commit()",
	}, "\n")
	py := filepath.Join(t.TempDir(), "seed.py")
	if err := os.WriteFile(py, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("python3", py, path).CombinedOutput(); err != nil {
		t.Skipf("缺少 python3 或 sqlite 支持: %v %s", err, out)
	}
}

func runGate(t *testing.T, dir string) (int, string) {
	t.Helper()
	script, err := filepath.Abs(filepath.Join("..", "..", "scripts", "check-graph-usage.sh"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", script, dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return exit.ExitCode(), string(out)
		}
		t.Fatalf("执行检查脚本失败: %v", err)
	}
	return 0, string(out)
}

func writeUsage(t *testing.T, dir string, entries []Entry) {
	t.Helper()
	path := filepath.Join(dir, ".git", "repo-wiki", "graph-usage.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, e := range entries {
		b, _ := json.Marshal(e)
		lines = append(lines, string(b))
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestScriptBlocksWithoutEvidenceAndPassesWithIt(t *testing.T) {
	dir := gateRepo(t)
	if rc, out := runGate(t, dir); rc != 0 || !strings.Contains(out, "跳过") {
		t.Fatalf("证据文件尚未生成时应跳过，rc=%d out=%s", rc, out)
	}
	writeUsage(t, dir, []Entry{{Time: time.Now().Unix(), Tool: "kb_graph", Action: "impact", Node: "other"}})
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nfunc foo() { println(1) }\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rc, out := runGate(t, dir)
	if rc != 1 || !strings.Contains(out, "kb_graph impact") {
		t.Fatalf("缺证据应阻塞，rc=%d out=%s", rc, out)
	}
	now := time.Now().Unix()
	writeUsage(t, dir, []Entry{{Time: now, Tool: "kb_graph", Action: "impact", Node: "foo"}, {Time: now, Tool: "kb_changes", Action: "impact", Files: []string{"main.go"}}})
	rc, out = runGate(t, dir)
	if rc != 0 {
		t.Fatalf("证据齐全应通过，rc=%d out=%s", rc, out)
	}
}

func TestScriptExemptsCommentAndTestChanges(t *testing.T) {
	dir := gateRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n// 注释\nfunc foo() {\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if rc, out := runGate(t, dir); rc != 0 {
		t.Fatalf("纯注释改动不应阻塞，rc=%d out=%s", rc, out)
	}
}

func TestRecordAndRead(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	Record(dir, "p1", "kb_graph", "impact", "foo", true, nil)
	entries := Read(dir)
	if len(entries) != 1 || entries[0].Node != "foo" || entries[0].Tool != "kb_graph" {
		t.Fatalf("证据写入读取不对: %+v", entries)
	}
}
