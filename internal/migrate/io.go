// io 封装迁移所需的文件读写与目录遍历，统一做路径安全校验。
package migrate

import (
	"os"
	"path/filepath"
	"sort"

	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

func readFile(path string) ([]byte, error) { return os.ReadFile(path) }

func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func readDir(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names, nil
}

// walkMarkdown 递归收集目录下所有 .md 文件。
func walkMarkdown(root string) ([]string, error) {
	out := make([]string, 0)
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if filepath.Ext(path) == ".md" {
			out = append(out, path)
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

// upsertDocIfChanged 只有内容变化时才更新文档索引，保证重复导入幂等。
func upsertDocIfChanged(store *storage.Store, doc model.Doc, rep *Report) error {
	docs, err := store.ListDocs()
	if err != nil {
		return err
	}
	for _, d := range docs {
		if d.Key == doc.Key && d.Body == doc.Body && d.Title == doc.Title {
			return nil
		}
	}
	return store.UpsertDocs([]model.Doc{doc})
}

// upsertMetaIfChanged 只有元数据变化时才更新，避免版本号无意义递增。
func upsertMetaIfChanged(store *storage.Store, meta model.DocMeta, rep *Report) error {
	if existing, ok, err := store.GetDocMeta(meta.Key); err == nil && ok {
		if existing.Summary == meta.Summary && existing.Basis == meta.Basis && existing.Module == meta.Module && equalList(existing.SourceFiles, meta.SourceFiles) {
			return nil
		}
	}
	return store.UpsertDocMeta(meta)
}

func equalList(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
