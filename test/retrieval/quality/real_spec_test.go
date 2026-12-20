package quality

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPinnedLabels(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	for _, p := range append(corpora, heldOut, encodingProject) {
		t.Run(p.ID, func(t *testing.T) {
			set, err := loadReal("..", p.ID)
			if err != nil {
				t.Fatal(err)
			}
			var files map[string]string
			if p.Version == "" {
				files, err = wikiCorpus(root)
			} else {
				files, err = moduleCorpus(root, p.Module, p.Version)
			}
			if err != nil {
				t.Fatal(err)
			}
			if p == heldOut && (len(set.Questions) != 48 || len(set.Chains) != 10 || len(files) != 488) {
				t.Fatal("迁移复测规模变化", len(set.Questions), len(set.Chains), len(files))
			}
			if err := set.validate(files); err != nil {
				t.Fatal(err)
			}
			idx, err := indexCalls(files, set.Chains)
			if err != nil {
				t.Fatal(err)
			}
			for _, chain := range set.Chains {
				for i, dst := range chain.Nodes[1:] {
					_, name, _ := strings.Cut(dst, "#")
					if len(idx[chain.Nodes[i]][name]) == 0 || idx[dst] == nil {
						t.Errorf("标注与源码不符 %s -> %s", chain.Nodes[i], dst)
					}
				}
			}
		})
	}
}

func TestEvidenceUsesGoIdentifiers(t *testing.T) {
	tokens := sourceTokens(map[string]string{
		"first.go":      "package t\nfunc Handle(){}",
		"second.go":     "package t\n// Handle 不是此文件的代码。\nvar HandleError = \"Handle\"",
		"third.go":      "package t\nfunc Other(){ Handle() }",
		"other_test.go": "package t\nfunc TestOne(){ Handle() }",
	})
	q := realQuestion{Kind: "lookup", Query: "Handle 的实现和使用", Ref: "Handle", Evidence: []string{"first.go#Handle", "third.go#Handle"}}
	if err := q.validate(tokens); err != nil {
		t.Fatal(err)
	}
	for _, paths := range [][]string{{"first.go#Handle"}, {"first.go#Handle", "first.go#Handle"}, {"second.go#Handle", "third.go#Handle"}} {
		q.Evidence = paths
		if q.validate(tokens) == nil {
			t.Fatal(paths)
		}
	}
}

func TestUntrustedModulePath(t *testing.T) {
	for _, path := range []string{"../other.go", "a\\b.go", "C:/a.go", "x/../y.go", "./a.go", "/etc/passwd"} {
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		if _, err := w.Create("test/" + path); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		r, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		if err != nil {
			continue
		}
		if _, _, err := readModule(r.File, "test/"); err == nil {
			t.Fatal("应拒绝", path)
		}
	}
}

func TestSourceHashMismatch(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.sum"), []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := moduleCorpus(root, corpora[0].Module, corpora[0].Version); err == nil || !strings.Contains(err.Error(), "go.sum") {
		t.Fatal(err)
	}
}
