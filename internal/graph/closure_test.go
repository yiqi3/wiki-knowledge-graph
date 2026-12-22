package graph

import (
	"repo-wiki/internal/model"
	"testing"
)

func TestClosurePreservesCallMode(t *testing.T) {
	a := NewAnalyzer()
	defer a.Close()
	_, edges, err := a.AnalyzeFile("widget.go", []byte(`package widget
 func Create()func(){
  initState()
  defer process(value())
  go process(value())
  return func(){ process(1) }
 }
 func initState(){}
 func value()int{return 0}
 func process(i int){}
 `), "go")
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, e := range edges {
		if e.RelType == RelCalls {
			counts[e.CallMode]++
		}
	}
	if counts[""] != 3 || counts["defer"] != 1 || counts["go"] != 1 || counts["closure"] != 1 {
		t.Fatal(counts)
	}
}

func TestClosureModeSurvivesReconnection(t *testing.T) {
	repo, s := newGraphRepo(t)
	writeRepoFile(t, repo, "a.go", "package widget\nfunc Create()func(){return func(){ Run() }}")
	writeRepoFile(t, repo, "b.go", "package widget\nfunc Run(){}")
	files := []model.FileEntry{{Path: "a.go", Language: "go"}, {Path: "b.go", Language: "go"}}
	if _, err := IndexProject(s, repo, files); err != nil {
		t.Fatal(err)
	}
	for round := range 2 {
		if round == 1 {
			writeRepoFile(t, repo, "b.go", "package widget\n\nfunc Run(){}")
			if _, err := IncrementalIndex(s, repo, files[1:], nil); err != nil {
				t.Fatal(err)
			}
		}
		g, err := s.Calls("Create", "deps", 1, true)
		if err != nil || len(g.Edges) != 1 || g.Edges[0].CallMode != "closure" {
			t.Fatal(round, err, g)
		}
	}
}
