package incremental

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"repo-wiki/internal/config"
	"repo-wiki/internal/scanner"
	"repo-wiki/internal/security"
	"repo-wiki/internal/storage"
)

func TestLargeSourceUpgrade(t *testing.T) {
	root, s, file := newEnvWithDB(t)
	writeSource(t, root, "small.go", "package p\nfunc Small(){}")
	writeSource(t, root, "large.go", "package p\n//"+strings.Repeat("x", (1<<20)+1)+"\nfunc LargeEntry(){}")
	result, _ := mustSync(t, s, root)
	if result.DocsUpdated != 2 || result.GraphFilesAnalyzed != 2 {
		t.Fatal(result)
	}
	if err := s.DeleteDocs([]string{"file:large.go"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA user_version=9"); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(file)
	s, err = storage.OpenProjectStore(filepath.Dir(filepath.Dir(dir)), filepath.Base(dir))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	result, _ = mustSync(t, s, root)
	if result.FilesUnchanged != 1 || result.FilesChanged != 1 || result.DocsUpdated != 1 || result.GraphFilesAnalyzed != 1 {
		t.Fatal(result)
	}
	hits, err := s.SearchGoNames([]string{"LargeEntry"})
	if err != nil || len(hits["LargeEntry"]) != 1 || !hasSymbol(nodeByPath(s, "large.go"), "LargeEntry") {
		t.Fatal(hits, err)
	}
	result, _ = mustSync(t, s, root)
	if result.FilesUnchanged != 2 || result.DocsUpdated != 0 || result.GraphFilesAnalyzed != 0 {
		t.Fatal(result)
	}
}

func TestBoundedSourceRead(t *testing.T) {
	root, s := newEnv(t)
	if config.Default().Scan.MaxFileBytes != security.MaxSourceBytes {
		t.Fatal("扫描上限漂移")
	}
	body := "package p\nfunc Marker(){}\n//"
	body += strings.Repeat("a", security.MaxSourceBytes-len(body))
	writeSource(t, root, "big.go", body)
	if _, ok := security.ReadSource(root, "big.go"); !ok {
		t.Fatal("应允许边界大小")
	}
	small, err := scanner.New(scanner.Options{MaxFileBytes: 512 << 10}).Scan(root)
	if err != nil || len(small) != 0 {
		t.Fatal(small, err)
	}
	writeSource(t, root, "big.go", body+"x")
	writeSource(t, root, "binary.go", "xxx\x00xxx")
	result, _ := mustSync(t, s, root)
	if result.DocsUpdated != 0 || result.GraphFilesAnalyzed != 0 || result.GraphFilesSkipped != 2 {
		t.Fatal(result)
	}
	if _, ok := security.ReadSource(root, "../big.go"); ok {
		t.Fatal("越界读取")
	}
}
