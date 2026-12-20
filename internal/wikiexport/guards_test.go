package wikiexport

import (
	"strings"
	"testing"
)

func TestLocalGuardEvidence(t *testing.T) {
	a := newAudit("sample")
	f := a.add("code.go", []byte(`package sample
func Read(data []byte) string {
 if len(data)==0 {
  return empty
 }
 if len(data)==2 { return "private value" }
 if len(data)==3 { log(); return empty }
 return ""
}
`))
	rows := guards(a.fs, f)
	if len(rows) != 1 || !strings.Contains(rows[0], "len(data) == 0") || !strings.Contains(rows[0], "code.go#L4") || strings.Contains(rows[0], "private") {
		t.Fatal(rows)
	}
}
