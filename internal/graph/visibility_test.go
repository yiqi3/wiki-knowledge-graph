package graph

import (
	"repo-wiki/internal/model"
	"strings"
	"testing"
)

func TestGoUnexportedCallsStayInPackage(t *testing.T) {
	repo, s := newGraphRepo(t)
	writeRepoFile(t, repo, "service/main.go", "package service\ntype Runner struct{}\nfunc (r Runner) Start(){ r.work(); r.Work() }")
	writeRepoFile(t, repo, "service/worker.go", "package service\nfunc (r Runner) work(){}")
	writeRepoFile(t, repo, "other/task.go", "package other\nfunc work(){}\nfunc Work(){}")
	files := []model.FileEntry{{Path: "service/main.go", Language: "go"}, {Path: "service/worker.go", Language: "go"}, {Path: "other/task.go", Language: "go"}}
	if _, err := IndexProject(s, repo, files); err != nil {
		t.Fatal(err)
	}
	verify := func() {
		t.Helper()
		edges, err := s.ListGraphEdges()
		if err != nil {
			t.Fatal(err)
		}
		local, public := false, false
		for _, edge := range edges {
			if edge.RelType != RelCalls {
				continue
			}
			if strings.Contains(edge.Dst, "other/task.go:work:") {
				t.Fatal("私有符号被跨目录调用", edge)
			}
			local = local || strings.Contains(edge.Dst, "service/worker.go:work:")
			public = public || strings.Contains(edge.Dst, "other/task.go:Work:")
		}
		if !local || !public {
			t.Fatalf("本包方法或导出候选丢失 %v", edges)
		}
	}
	verify()
	writeRepoFile(t, repo, "other/task.go", "package other\n\nfunc work(){}\nfunc Work(){}")
	if _, err := IncrementalIndex(s, repo, files[2:], nil); err != nil {
		t.Fatal(err)
	}
	verify()
}
