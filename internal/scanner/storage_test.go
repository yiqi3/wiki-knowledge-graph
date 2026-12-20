package scanner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGoStoragePackage(t *testing.T) {
	root := t.TempDir()
	for _, path := range []string{"internal/storage/docs.go", "internal/storage/client.json", "internal/storage/cache/data.go", "storage/user.go", "pkg/storage/doc.go"} {
		abs := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte("package storage"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(opts Options, count int) {
		t.Helper()
		entries, err := New(opts).Scan(root)
		if err != nil || len(entries) != count {
			t.Fatalf("期望 %d 个源码包文件: %v %+v", count, err, entries)
		}
		for _, e := range entries {
			if e.Path != "internal/storage/docs.go" && e.Path != "pkg/storage/doc.go" {
				t.Fatalf("误纳入数据文件: %+v", e)
			}
		}
	}
	check(Options{}, 0)
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example"), 0o600); err != nil {
		t.Fatal(err)
	}
	check(Options{}, 2)
	check(Options{ExtraIgnoreDirs: []string{"storage"}}, 0)
}
