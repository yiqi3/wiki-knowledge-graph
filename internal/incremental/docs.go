// docs 只为变化文件重建 file 文档，未变文件不读盘也不重建。
package incremental

import (
	"path"

	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
	"repo-wiki/internal/security"
)

func docKey(rel string) string { return "file:" + rel }

// buildFileDoc 读取变化文件并生成 file 文档；越界、超限、二进制或不可读时返回 false。
func buildFileDoc(repoRoot string, entry model.FileEntry) (model.Doc, bool) {
	data, ok := security.ReadSource(repoRoot, entry.Path)
	if !ok {
		return model.Doc{}, false
	}
	body := string(data)
	tokens := retrieval.NormalizeText(entry.Path + "\n" + body)
	return model.Doc{
		Key: docKey(entry.Path), Kind: "file", Path: entry.Path,
		Title: path.Base(entry.Path), Body: body, Tokens: tokens,
	}, true
}
