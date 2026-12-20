package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHashFileStable(t *testing.T) {
	root := t.TempDir()
	p1 := filepath.Join(root, "a.go")
	p2 := filepath.Join(root, "b.go")
	write(t, p1, "package main\n")
	write(t, p2, "package main\n")
	h1, err := HashFile(p1)
	if err != nil {
		t.Fatal(err)
	}
	h2, _ := HashFile(p1)
	h3, err := HashFile(p2)
	if err != nil {
		t.Fatal(err)
	}
	if h1 != h2 {
		t.Fatalf("同一文件重复哈希应一致: %s != %s", h1, h2)
	}
	if h1 != h3 {
		t.Fatalf("相同内容不同路径应一致: %s != %s", h1, h3)
	}
	if len(h1) != 64 {
		t.Fatalf("sha256 十六进制应为 64 位: %d", len(h1))
	}
}

func TestHashFileMissing(t *testing.T) {
	root := t.TempDir()
	_, err := HashFile(filepath.Join(root, "missing.go"))
	if err == nil {
		t.Fatal("不存在的文件应报错")
	}
	if strings.Contains(err.Error(), root) {
		t.Fatalf("错误信息不应泄露绝对路径: %v", err)
	}
	_, err = os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
}
