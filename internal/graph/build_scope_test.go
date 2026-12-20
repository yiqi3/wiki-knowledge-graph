package graph

import (
	"go/build"
	"strings"
	"testing"

	"repo-wiki/internal/model"
)

func TestBuildScopeClassification(t *testing.T) {
	for _, tc := range []struct {
		name, header, condition string
		active, test            bool
	}{
		{"x.go", "", "", true, false},
		{"linux.go", "", "", true, false},
		{"_main.go", "", "ignore", false, false},
		{"x.go", "//go:build ignore", "ignore", false, false},
		{"x.go", "//go:build go1.999", "go1.999", false, false},
		{"x.go", "// +build !go1.2", "!go1.2", false, false},
		{"x.go", "//go:build !ignore && go1.20", "!ignore && go1.20", true, false},
		{"x.go", "//go:build special", "special", false, false},
		{"x.go", "/*\n//go:build ignore\n*/", "", true, false},
		{"x_" + build.Default.GOOS + ".go", "", build.Default.GOOS, true, false},
		{"x_linux_amd64_test.go", "", "linux && amd64", false, true},
	} {
		s := GoScope(tc.name, []byte(tc.header+"\n\npackage p\n"))
		if s.Condition != tc.condition || s.Test != tc.test || s.Active != tc.active {
			t.Fatalf("%+v 得到 %+v", tc, s)
		}
	}
}

func TestCompatibleBuilds(t *testing.T) {
	for pair, want := range map[[2]string]bool{
		{"gccgo", "gc"}: false, {"cgo", "wasm"}: false,
		{"windows", "linux"}: false, {"windows", "unix"}: false, {"linux", "android"}: true,
		{"amd64 && windows", "arm64"}: false, {"windows", "wasm"}: false, {"go1.23", "!go1.22"}: false,
		{"go1.22", "!go1.23"}: true, {"go1.23 || !cgo", "cgo && !go1.22"}: false,
		{"go1.23 && extra", "!extra || !go1.24"}: true, {"ignore && linux", ""}: false,
		{"linux || ignore", "linux"}: true, {"go1.99", "go1.23"}: true,
	} {
		if got := overlap(pair); got != want {
			t.Fatalf("%v 得到 %v", pair, got)
		}
	}
}

func TestGraphBuildScopesAfterIncrementalChange(t *testing.T) {
	root, s := newGraphRepo(t)
	var files []model.FileEntry
	for _, name := range []string{"use_linux.go", "work.go", "work_windows.go", "work_test.go", "extra.go", "use_test.go"} {
		src := "package p\nfunc work(){}\n"
		switch name {
		case "use_linux.go", "use_test.go":
			src = "package p\nfunc use(){work()}\n"
		case "work.go":
			src = "//go:build linux\n\n" + src
		case "extra.go":
			src = "//go:build ignore\n\n" + src
		}
		writeRepoFile(t, root, name, src)
		files = append(files, model.FileEntry{Path: name, Language: "go"})
	}
	if _, err := IndexProject(s, root, files); err != nil {
		t.Fatal(err)
	}
	verify := func(want string) {
		t.Helper()
		edges, err := s.ListGraphEdges()
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		tests, windows := false, false
		for _, e := range edges {
			if e.RelType != RelCalls {
				continue
			}
			if e.SourcePath == "use_linux.go" {
				got += strings.Split(e.Dst, ":")[1]
			}
			tests = tests || e.SourcePath == "use_test.go" && strings.Contains(e.Dst, "work_test.go")
			windows = windows || e.SourcePath == "use_test.go" && strings.Contains(e.Dst, "work_windows.go")
			if strings.Contains(e.Dst, "extra.go") {
				t.Fatal(e)
			}
		}
		if got != want || !tests || !windows {
			t.Fatalf("目标 %q 测试边 %t 跨平台 %t", got, tests, windows)
		}
	}
	verify("work.go")
	for _, tag := range []string{"windows", "ignore", "linux", ""} {
		src := "package p\nfunc work(){}\n"
		if tag != "" {
			src = "//go:build " + tag + "\n\n" + src
		}
		writeRepoFile(t, root, "work.go", src)
		if _, err := IncrementalIndex(s, root, files[1:2], nil); err != nil {
			t.Fatal(err)
		}
		if tag == "linux" || tag == "" {
			verify("work.go")
		} else {
			verify("")
		}
	}
}
