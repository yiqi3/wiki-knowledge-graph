package security

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestResolveInsideAcceptsNestedPath(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "a", "b"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a", "b", "x.md"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ResolveInside(root, "a/b/x.md")
	if err != nil {
		t.Fatalf("合法相对路径应通过: %v", err)
	}
	if filepath.Base(got) != "x.md" {
		t.Fatalf("解析结果不对: %s", got)
	}
}

func TestResolveInsideRejectsInvalidInput(t *testing.T) {
	root := t.TempDir()
	cases := []string{"", "../outside", "a/../../outside", "/etc/passwd", "a\x00b"}
	for _, rel := range cases {
		if _, err := ResolveInside(root, rel); err == nil {
			t.Fatalf("非法路径必须拒绝: %q", rel)
		}
	}
}

func TestResolveInsideRejectsSymlinkEscape(t *testing.T) {
	roottmp := t.TempDir()
	root := filepath.Join(roottmp, "proj")
	outside := filepath.Join(roottmp, "outside")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.md"), []byte("s"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(root, "link.md")); err != nil {
		t.Skipf("当前环境不支持符号链接: %v", err)
	}
	if _, err := ResolveInside(root, "link.md"); !errors.Is(err, ErrOutOfRoot) {
		t.Fatalf("符号链接逃逸必须拒绝，实际: %v", err)
	}
}

func TestResolveInsideAcceptsInternalSymlink(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "real.md"), []byte("r"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "real.md"), filepath.Join(root, "link.md")); err != nil {
		t.Skipf("当前环境不支持符号链接: %v", err)
	}
	if _, err := ResolveInside(root, "link.md"); err != nil {
		t.Fatalf("指向根内的符号链接应放行: %v", err)
	}
}

func TestResolveInsideSimilarPrefixNotBypass(t *testing.T) {
	b := t.TempDir()
	root := filepath.Join(b, "proj")
	sibling := filepath.Join(b, "proj-evil")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(sibling, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sibling, "x.md"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveInside(root, "../proj-evil/x.md"); err == nil {
		t.Fatal("同前缀的兄弟目录不得通过字符串前缀判断绕过")
	}
}

func TestEnsureInside(t *testing.T) {
	root := t.TempDir()
	if err := EnsureInside(root, filepath.Join(root, "new", "file.go")); err != nil {
		t.Fatalf("根内待创建路径应通过: %v", err)
	}
	outside := filepath.Join(filepath.Dir(root), "elsewhere", "file.go")
	if err := EnsureInside(root, outside); !errors.Is(err, ErrOutOfRoot) {
		t.Fatalf("根外路径必须拒绝: %v", err)
	}
}

func TestIsRepoRoot(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := IsRepoRoot(dir); err != nil {
		t.Fatalf("含 .git 目录应识别为仓库根: %v", err)
	}
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := IsRepoRoot(sub); err == nil {
		t.Fatal("子目录不是仓库根，必须拒绝")
	}
}

func TestRejectRootedPaths(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "exists.md"), []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"/exists.md", string(filepath.Separator) + "exists.md", filepath.Join(root, "exists.md")} {
		for _, resolve := range []func(string, string) (string, error){ResolveInside, ResolveForWrite} {
			if _, err := resolve(root, rel); !errors.Is(err, ErrOutOfRoot) {
				t.Fatalf("必须在拼接前拒绝根路径 %q: %v", rel, err)
			}
		}
	}
}

func TestResolveForWriteRejectsLeafSymlink(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	target := filepath.Join(outside, "outside.md")
	if err := os.Symlink(target, filepath.Join(root, "link.md")); err != nil {
		t.Skipf("不支持符号链接: %v", err)
	}
	if _, err := ResolveForWrite(root, "link.md"); !errors.Is(err, ErrOutOfRoot) {
		t.Fatalf("必须拒绝悬空链接: %v", err)
	}
	if err := os.WriteFile(target, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveForWrite(root, "link.md"); !errors.Is(err, ErrOutOfRoot) {
		t.Fatalf("必须拒绝指向根外的已有链接: %v", err)
	}
}

func TestResolveForWriteAllowsNewFile(t *testing.T) {
	root := t.TempDir()
	got, err := ResolveForWrite(root, "card/arch/overview.md")
	if err != nil {
		t.Fatalf("新建文件路径应放行: %v", err)
	}
	if filepath.Base(got) != "overview.md" {
		t.Fatalf("解析结果不对: %s", got)
	}
	if _, err := ResolveForWrite(root, "../escape.md"); !errors.Is(err, ErrOutOfRoot) {
		t.Fatalf("越界写入必须拒绝: %v", err)
	}
	if _, err := ResolveForWrite(root, "/etc/passwd"); err == nil {
		t.Fatal("绝对路径必须拒绝")
	}
}

func TestResolveForWriteRejectsSymlinkedParent(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	out := filepath.Join(base, "out")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(out, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(out, filepath.Join(root, "linkdir")); err != nil {
		t.Skipf("不支持符号链接: %v", err)
	}
	if _, err := ResolveForWrite(root, "linkdir/new.md"); !errors.Is(err, ErrOutOfRoot) {
		t.Fatalf("经由符号链接目录写入根外必须拒绝: %v", err)
	}
}
