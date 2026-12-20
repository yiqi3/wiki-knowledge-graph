package quality

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"go/build"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"repo-wiki/internal/security"
)

// 只读取项目已锁定的模块。离线复测不执行第三方代码，不在只读模块缓存里创建项目标记。
type corpus struct{ ID, Module, Version string }

var encodingProject = corpus{"encoding", "github.com/segmentio/encoding", "v0.5.4"}

var heldOut = corpus{"sys", "golang.org/x/sys", "v0.49.0"}

var corpora = []corpus{
	{"uuid", "github.com/google/uuid", "v1.6.0"},
	{"oauth2", "golang.org/x/oauth2", "v0.35.0"},
	{"sdk", "github.com/modelcontextprotocol/go-sdk", "v1.9.1"},
	{"wiki", "repo-wiki", ""},
}

func moduleCorpus(root, name, version string) (map[string]string, error) {
	cache := os.Getenv("GOMODCACHE")
	if cache == "" {
		paths := filepath.SplitList(build.Default.GOPATH)
		if len(paths) == 0 {
			return nil, fmt.Errorf("请设置离线 GOMODCACHE")
		}
		cache = filepath.Join(paths[0], "pkg", "mod")
	}
	file, err := security.ResolveInside(cache, filepath.FromSlash("cache/download/"+name+"/@v/"+version+".zip"))
	if err != nil {
		return nil, fmt.Errorf("离线模块包不可用，请准备 %s@%s", name, version)
	}
	z, err := zip.OpenReader(file)
	if err != nil {
		return nil, fmt.Errorf("无法读取模块包 %s", name)
	}
	defer z.Close()
	sums, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		return nil, fmt.Errorf("缺少 go.sum")
	}
	files, sum, err := readModule(z.File, name+"@"+version+"/")
	if err != nil {
		return nil, err
	}
	expected := name + " " + version + " " + sum
	if !slices.Contains(strings.Split(strings.ReplaceAll(string(sums), "\r", ""), "\n"), expected) {
		return nil, fmt.Errorf("%s %s 的源码与 go.sum 不符", name, version)
	}
	return files, nil
}

// 按 Go 模块 h1 规则校验完整文件列表。只有普通 Go 源码和模块声明参与建库。
func readModule(entries []*zip.File, prefix string) (map[string]string, string, error) {
	slices.SortFunc(entries, func(a, b *zip.File) int { return strings.Compare(a.Name, b.Name) })
	digest := sha256.New()
	files := map[string]string{}
	var size uint64
	for i, entry := range entries {
		rel, ok := strings.CutPrefix(entry.Name, prefix)
		if !ok || !validRelative(rel) || !entry.Mode().IsRegular() || i > 0 && entries[i-1].Name == entry.Name {
			return nil, "", fmt.Errorf("模块包包含非法或重复路径")
		}
		if entry.UncompressedSize64 > 16<<20 || size+entry.UncompressedSize64 > 128<<20 {
			return nil, "", fmt.Errorf("超出评测模块大小限制")
		}
		size += entry.UncompressedSize64
		r, err := entry.Open()
		if err != nil {
			return nil, "", err
		}
		body, err := io.ReadAll(io.LimitReader(r, int64(entry.UncompressedSize64)+1))
		r.Close()
		if err != nil || uint64(len(body)) != entry.UncompressedSize64 {
			return nil, "", fmt.Errorf("模块文件读取失败")
		}
		fmt.Fprintf(digest, "%x  %s\n", sha256.Sum256(body), entry.Name)
		if strings.HasSuffix(rel, ".go") || rel == "go.mod" {
			files[rel] = string(body)
		}
	}
	return files, "h1:" + base64.StdEncoding.EncodeToString(digest.Sum(nil)), nil
}

func validRelative(rel string) bool {
	return rel != "." && fs.ValidPath(rel) && !strings.ContainsAny(rel, "\\:\x00\r\n") && filepath.IsLocal(filepath.FromSlash(rel))
}

// 本仓库只取产品代码和同包测试，排除评测器、题库和含答案的验收文档。
func wikiCorpus(root string) (map[string]string, error) {
	files := map[string]string{}
	for _, dir := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.Type().IsRegular() || filepath.Ext(path) != ".go" {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			files[filepath.ToSlash(rel)] = strings.ReplaceAll(string(b), "\r\n", "\n")
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("读取本仓库 %s 失败", dir)
		}
	}
	content, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return nil, fmt.Errorf("缺少项目模块声明")
	}
	files["go.mod"] = strings.ReplaceAll(string(content), "\r\n", "\n")
	return files, nil
}
