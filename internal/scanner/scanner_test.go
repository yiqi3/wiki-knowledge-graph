package scanner

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"repo-wiki/internal/model"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func pathsOf(entries []model.FileEntry) []string {
	paths := make([]string, 0, len(entries))
	for _, e := range entries {
		paths = append(paths, e.Path)
	}
	return paths
}

func TestScanFiltersAndMetadata(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "main.go"), "package main\n")
	write(t, filepath.Join(root, "README.md"), "# readme\n")
	write(t, filepath.Join(root, "image.png"), "binary")
	write(t, filepath.Join(root, "src", "app.js"), "console.log(1);\n")
	write(t, filepath.Join(root, "node_modules", "dep.js"), "x")
	write(t, filepath.Join(root, ".git", "config.json"), "{}")
	write(t, filepath.Join(root, "dist", "bundle.js"), "x")
	write(t, filepath.Join(root, "vendor", "lib.go"), "x")
	write(t, filepath.Join(root, "runtime", "state.go"), "x")
	write(t, filepath.Join(root, "wiki", "page.md"), "x")
	write(t, filepath.Join(root, ".cache", "c.go"), "x")
	write(t, filepath.Join(root, "coverage", "cov.go"), "x")
	write(t, filepath.Join(root, "uploads", "u.go"), "x")
	write(t, filepath.Join(root, "archive", "old.go"), "x")
	write(t, filepath.Join(root, "archivex", "keep.go"), "package keep\n")
	for _, dir := range []string{".tmp-1", "tmp-2", ".bak-3", "backup-4", ".trash-5"} {
		write(t, filepath.Join(root, dir, "a.go"), "x")
	}
	write(t, filepath.Join(root, "tmpfile", "keep.go"), "package keep\n")
	write(t, filepath.Join(root, "config.yaml"), "a: 1\n")
	write(t, filepath.Join(root, "proxy", "config.yaml"), "a: 1\n")
	write(t, filepath.Join(root, "proxy", "sub_url.txt"), "url\n")
	write(t, filepath.Join(root, ".ssh", "notes.txt"), "x")
	write(t, filepath.Join(root, ".keys", "notes.md"), "x")
	write(t, filepath.Join(root, "credentials.json"), "{}")
	write(t, filepath.Join(root, "secrets.json"), "{}")
	write(t, filepath.Join(root, "id_rsa"), "key")
	write(t, filepath.Join(root, ".env"), "X=1")
	write(t, filepath.Join(root, "generated", "gen.go"), "package gen\n")
	write(t, filepath.Join(root, "Makefile"), "all:\n")
	fixed := time.Date(2024, 1, 2, 3, 4, 5, 678_000_000, time.UTC)
	if err := os.Chtimes(filepath.Join(root, "main.go"), fixed, fixed); err != nil {
		t.Fatal(err)
	}
	s := New(Options{ExtraIgnoreDirs: []string{"generated"}})
	entries, err := s.Scan(root)
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	got := pathsOf(entries)
	want := []string{"README.md", "archivex/keep.go", "main.go", "src/app.js", "tmpfile/keep.go"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("文件集合不对\n得到: %v\n期望: %v", got, want)
	}
	var main model.FileEntry
	for _, e := range entries {
		if e.Path == "main.go" {
			main = e
		}
	}
	sum := sha256.Sum256([]byte("package main\n"))
	if main.Hash != hex.EncodeToString(sum[:]) {
		t.Fatalf("哈希不对: %s", main.Hash)
	}
	if main.Size != int64(len("package main\n")) {
		t.Fatalf("大小不对: %d", main.Size)
	}
	if main.ModTime != fixed.UnixMilli() {
		t.Fatalf("修改时间应为 Unix 毫秒: %d", main.ModTime)
	}
	if main.Language != "go" {
		t.Fatalf("语言不对: %s", main.Language)
	}
}

func TestScanSizeLimitAndSameNameDifferentHash(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "small.go"), "0123456789")
	write(t, filepath.Join(root, "large.go"), strings.Repeat("x", 21))
	write(t, filepath.Join(root, "exact.go"), strings.Repeat("y", 20))
	write(t, filepath.Join(root, "a", "util.go"), "package a\n")
	write(t, filepath.Join(root, "b", "util.go"), "package b\n")
	small, err := New(Options{MaxFileBytes: 20}).Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	got := pathsOf(small)
	want := []string{"a/util.go", "b/util.go", "exact.go", "small.go"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("大小上限过滤不对: %v", got)
	}
	if small[0].Hash == small[1].Hash {
		t.Fatal("同名不同内容的文件哈希必须不同")
	}
	all, err := New(Options{}).Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 5 {
		t.Fatalf("上限为 0 不应过滤文件: %v", pathsOf(all))
	}
}

func TestScanValidatesRoot(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "a.go")
	write(t, file, "package a\n")
	for _, bad := range []string{"", filepath.Join(root, "missing"), file} {
		if _, err := New(Options{}).Scan(bad); err == nil {
			t.Fatalf("应拒绝非法扫描根: %q", bad)
		}
	}
	_, err := New(Options{}).Scan(filepath.Join(root, "missing"))
	if err != nil && strings.Contains(err.Error(), root) {
		t.Fatalf("错误信息不应泄露绝对路径: %v", err)
	}
}

func TestScanSkipsSymlinkEscapes(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "repo")
	outside := filepath.Join(base, "outside")
	write(t, filepath.Join(root, "main.go"), "package main\n")
	original := filepath.Join(root, "src", "app.go")
	write(t, original, "package app\n")
	write(t, filepath.Join(outside, "secret.go"), "package secret\n")
	write(t, filepath.Join(outside, "dir", "hidden.go"), "package hidden\n")
	links := map[string]string{
		"link_in.go":     original,
		"link_out.go":    filepath.Join(outside, "secret.go"),
		"link_dir":       filepath.Join(outside, "dir"),
		"broken.go":      filepath.Join(root, "missing.go"),
		"backup-evil.go": filepath.Join(outside, "secret.go"),
	}
	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Skipf("当前环境不支持符号链接: %v", err)
		}
	}
	entries, err := New(Options{}).Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	got := pathsOf(entries)
	want := []string{"link_in.go", "main.go", "src/app.go"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("符号链接处理不对\n得到: %v\n期望: %v", got, want)
	}
	if entries[0].Hash != entries[2].Hash {
		t.Fatal("root 内符号链接应指向同一内容哈希")
	}
}
