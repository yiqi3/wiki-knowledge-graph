package wikiexport

import "testing"

func TestAuditTargetsByTypeAndPosition(t *testing.T) {
	a := newAudit("example.org/lib")
	a.add("lib.go", []byte("package lib\nfunc Encode[T any](x T){}\n"))
	a.add("app/use.go", []byte(`package app
import "example.org/lib"
type A int
type B int
func (A) Close(){}
func (B) Close(){}
func (B) string(){}
func Use(b A) {
//line other.go:100
lib.Encode[int](1)
b.Close()
_ = string([]byte{})
}
`))
	a.check()
	if len(a.calls) != 2 || !a.calls[goSite{"app/use.go", 10, "lib.go", 2, "Encode"}] || !a.calls[goSite{"app/use.go", 11, "app/use.go", 5, "Close"}] {
		t.Fatal(a.calls)
	}
}
