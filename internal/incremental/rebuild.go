// rebuild 实现全量重建：清空源码派生数据后按当前扫描结果全量写入。
package incremental

import (
	"errors"
	"strings"

	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

// RebuildResult 汇总全量重建的清空计数与重建后的同步计数。
type RebuildResult struct {
	Cleared storage.ClearCounts `json:"cleared"`
	Sync    Result              `json:"sync"`
}

// Rebuild 清空 files、file 文档及全文索引、图谱节点与边后重新写入；用户知识与元数据保留。
func Rebuild(store *storage.Store, repoRoot string, entries []model.FileEntry) (RebuildResult, error) {
	var out RebuildResult
	if store == nil {
		return out, errors.New("存储未初始化")
	}
	if strings.TrimSpace(repoRoot) == "" {
		return out, errors.New("仓库根不能为空")
	}
	err := store.Transaction(func(view *storage.Store) error {
		var err error
		out.Cleared, err = view.ClearSourceData()
		if err != nil {
			return err
		}
		out.Sync, err = syncEntries(view, repoRoot, entries)
		return err
	})
	if err != nil {
		return RebuildResult{}, err
	}
	return out, nil
}
