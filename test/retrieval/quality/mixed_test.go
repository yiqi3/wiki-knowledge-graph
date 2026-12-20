package quality

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestMixedIncrementalParity(t *testing.T) {
	p := encodingProject
	files, err := moduleCorpus(filepath.Join("..", "..", ".."), p.Module, p.Version)
	if err != nil {
		t.Fatal(err)
	}
	// 单独混入说明文件，不改变冻结题集的输入和分母。
	files["README.md"] = "PrintableGuideMarker: ValidPrintRune"
	open := func() *Env {
		e, err := OpenProjectFiles(t.TempDir(), "mixed", files)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(e.Close)
		return e
	}
	e := open()
	paths := func(env *Env, q string) []string {
		r, err := env.Ask(q, false)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, k := range r.Knowledge {
			out = append(out, k.Path)
		}
		return out
	}
	if !slices.Contains(paths(e, "PrintableGuideMarker"), "README.md") {
		t.Fatal("说明未索引")
	}
	for _, name := range []string{"ascii/valid_print.go", "ascii/moved.go", "README.md"} {
		old := "ascii/valid_print.go"
		switch name {
		case old:
			files[old] = strings.ReplaceAll(files[old], "ValidPrintRune", "PrintableRuneProbe")
		case "ascii/moved.go":
			files[name] = files[old]
			delete(files, old)
		default:
			delete(files, name)
		}
		if body, ok := files[name]; ok {
			if err := os.WriteFile(filepath.Join(e.RepoRoot, name), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if name != old {
			if name == "README.md" {
				old = name
			}
			if err := os.Remove(filepath.Join(e.RepoRoot, old)); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := syncOnce(e, e.RepoRoot); err != nil {
			t.Fatal(err)
		}
		full := open()
		for _, q := range []string{"ValidPrintRune", "PrintableRuneProbe", "PrintableGuideMarker", "TestValidPrint"} {
			got, want := paths(e, q), paths(full, q)
			if !slices.Equal(got, want) {
				t.Fatalf("%s %s: %v != %v", name, q, got, want)
			}
		}
	}
	if !slices.Contains(paths(e, "PrintableRuneProbe"), "ascii/moved.go") || len(paths(e, "PrintableGuideMarker")) > 0 {
		t.Fatal("移动或删除未生效")
	}
}
