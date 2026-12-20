package incremental

import (
	"strings"
	"testing"
)

func TestGoPackageBoundCalls(t *testing.T) {
	root, s := newEnv(t)
	writeSource(t, root, "go.mod", "module example.org/old\n")
	writeSource(t, root, "app.go", `package sample
import (
    first "example.org/old/alpha"
    "example.org/old/beta"
    "errors"
)
func New(){}
func Run(){first.New();beta.New();errors.New("ignored")}
`)
	add := func(name string) {
		writeSource(t, root, name, "package "+strings.Split(name, "/")[0]+"\nfunc New(){}\n")
	}
	add("alpha/a.go")
	add("beta/b.go")
	add("other/unused.go")
	check := func(want ...string) {
		t.Helper()
		nodes, err := s.ListGraphNodes()
		if err != nil {
			t.Fatal(err)
		}
		edges, err := s.ListGraphEdges()
		if err != nil {
			t.Fatal(err)
		}
		paths := map[string]string{}
		for _, n := range nodes {
			paths[n.ID] = n.Path
		}
		actual := map[string]bool{}
		for _, e := range edges {
			if e.RelType == "calls" {
				actual[paths[e.Dst]] = true
			}
		}
		if len(actual) != len(want) {
			t.Fatalf("调用目标 %v，期望 %v", actual, want)
		}
		for _, p := range want {
			if !actual[p] {
				t.Fatal(p, actual)
			}
		}
	}
	mustSync(t, s, root)
	check("alpha/a.go", "beta/b.go")
	writeSource(t, root, "alpha/a.go", "package alpha\nfunc Renamed(){}\n")
	add("alpha/new.go")
	res, _ := mustSync(t, s, root)
	if res.GraphFilesAnalyzed != 2 {
		t.Fatal(res)
	}
	check("alpha/new.go", "beta/b.go")
	writeSource(t, root, "go.mod", "module example.org/moved\n")
	mustSync(t, s, root)
	check()
	writeSource(t, root, "go.mod", "module \"example.org/old\" // 恢复\n")
	mustSync(t, s, root)
	check("alpha/new.go", "beta/b.go")
}
