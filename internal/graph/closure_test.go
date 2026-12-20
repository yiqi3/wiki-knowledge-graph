package graph

import "testing"

func TestClosureDoesNotBecomeOuterCall(t *testing.T) {
	a := NewAnalyzer()
	defer a.Close()
	_, edges, err := a.AnalyzeFile("widget.go", []byte(`package widget
 func Create()func(){ initState(); return func(){ process() } }
 func initState(){}
 func process(){}
 `), "go")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	for _, e := range edges {
		if e.RelType == RelCalls {
			calls++
			if e.Dst != "symbol:widget.go:initState:3" {
				t.Fatal(e)
			}
		}
	}
	if calls != 1 {
		t.Fatal(edges)
	}
}
