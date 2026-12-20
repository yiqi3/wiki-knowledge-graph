package retrieval

import (
	"reflect"
	"testing"
)

func TestSourceDeclarationsAndRefs(t *testing.T) {
	body := `package example
// Phantom 仅出现在注释。
const Text = "Phantom"
type Record struct { Size int ` + "`json:\"max_size,omitempty\"`" + ` }
type Reader interface { ReadRecord() Record }
type Fetch = Reader
func Handle(){_ = lib.LoadRecord()}
`
	names := []string{"Text", "Size", "Reader", "ReadRecord", "Fetch", "max_size", "Handle", "LoadRecord", "Phantom", "loadRecord", "Load"}
	got := GoNames(body, names)
	want := []GoMatch{{"", "Text", 3, true, false}, {"", "Size", 4, true, false}, {"", "Reader", 5, true, false}, {"", "ReadRecord", 5, true, false}, {"", "Fetch", 6, true, false}, {"", "max_size", 4, true, false}, {"", "Handle", 7, true, true}, {"", "LoadRecord", 7, false, false}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("实际提取 %+v", got)
	}
	if len(GoNames("package x\nfunc Broken(", []string{"", "Broken"})) != 0 {
		t.Fatal("不完整声明不应当作已确认定义")
	}
}
