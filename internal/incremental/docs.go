// docs 只为变化文件重建 file 文档，未变文件不读盘也不重建。
package incremental

import (
	"bytes"
	"os"
	"path"
	"path/filepath"

	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
	"repo-wiki/internal/security"
)

// maxDocBytes 与现有索引入口的单文件文档上限一致。
const maxDocBytes = 512 * 1024

// maxDocTokens 与检索层索引侧词元上限保持一致。
const maxDocTokens = 256

func docKey(rel string) string { return "file:" + rel }

// buildFileDoc 读取变化文件并生成 file 文档；越界、超限、二进制或不可读时返回 false。
func buildFileDoc(repoRoot string, entry model.FileEntry) (model.Doc, bool) {
	full, err := security.ResolveInside(repoRoot, filepath.FromSlash(entry.Path))
	if err != nil {
		return model.Doc{}, false
	}
	body, ok := readDocBody(full)
	if !ok {
		return model.Doc{}, false
	}
	tokens := append(retrieval.NormalizeText(entry.Path), retrieval.NormalizeText(body)...)
	if len(tokens) > maxDocTokens {
		tokens = tokens[:maxDocTokens]
	}
	return model.Doc{
		Key: docKey(entry.Path), Kind: "file", Path: entry.Path,
		Title: path.Base(entry.Path), Body: body, Tokens: tokens,
	}, true
}

// readDocBody 只接受普通、非二进制且不超上限的文件。
func readDocBody(path string) (string, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxDocBytes {
		return "", false
	}
	data, err := os.ReadFile(path)
	if err != nil || bytes.IndexByte(data, 0) >= 0 {
		return "", false
	}
	return string(data), true
}
