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

func TestQualifiedMembersAndTags(t *testing.T) {
	body := `package cache
type Pool[K comparable,V any] struct { Size int ` + "`json:\"hidden.Size\"`" + ` }
type Source interface { Fetch() int }
func (*Pool[K,V]) Fetch() int {return 0}
func Fetch() int {return 1}
`
	got := GoNames(body, []string{"cache.Pool", "Pool.Size", "cache.Size", "Source.Fetch", "Pool.Fetch", "cache.Pool.Fetch", "cache.Fetch", "hidden.Size", "cache.Source.Size", "Fetch"})
	want := []GoMatch{
		{"", "cache.Pool", 2, true, false}, {"", "Pool.Size", 2, true, false},
		{"", "Source.Fetch", 3, true, false}, {"", "Pool.Fetch", 4, true, false},
		{"", "cache.Pool.Fetch", 4, true, false}, {"", "cache.Fetch", 5, true, true},
		{"", "Fetch", 5, true, true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("实际提取 %+v", got)
	}
}
