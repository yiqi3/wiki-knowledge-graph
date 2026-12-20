// Package incremental 按文件哈希做增量同步：未变文件不重读、不重建文档、不重解析图谱。
// 文件哈希、全文索引与图谱必须同时生效，防止失败重试时跳过未完成的变更。
package incremental

import (
	"errors"
	"strings"

	"repo-wiki/internal/graph"
	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

// Result 汇总一次增量同步的计数；FilesScanned 为去重后的本次扫描条目数。
type Result struct {
	ASTHits            int `json:"ast_hits"`
	FilesScanned       int `json:"files_scanned"`
	FilesUnchanged     int `json:"files_unchanged"`
	FilesChanged       int `json:"files_changed"`
	FilesAdded         int `json:"files_added"`
	FilesDeleted       int `json:"files_deleted"`
	DocsUpdated        int `json:"docs_updated"`
	GraphFilesAnalyzed int `json:"graph_files_analyzed"`
	GraphFilesSkipped  int `json:"graph_files_skipped"`
	GraphFilesRemoved  int `json:"graph_files_removed"`
	GraphNodes         int `json:"graph_nodes"`
	GraphEdges         int `json:"graph_edges"`
}

// Sync 将本次扫描结果与已入库文件比对，只更新变化文件、清理已删文件并增量更新图谱。
func Sync(store *storage.Store, repoRoot string, entries []model.FileEntry) (Result, error) {
	if store == nil {
		return Result{}, errors.New("存储未初始化")
	}
	if strings.TrimSpace(repoRoot) == "" {
		return Result{}, errors.New("仓库根不能为空")
	}
	var result Result
	err := store.Transaction(func(view *storage.Store) error {
		var err error
		result, err = syncEntries(view, repoRoot, entries)
		return err
	})
	if err != nil {
		return Result{}, err
	}
	return result, nil
}

func syncEntries(store *storage.Store, repoRoot string, entries []model.FileEntry) (Result, error) {
	stored, err := store.ListFiles()
	if err != nil {
		return Result{}, err
	}
	set := classify(stored, entries)
	result := Result{
		FilesScanned:   len(set.entries),
		FilesUnchanged: set.unchanged,
		FilesChanged:   len(set.modified),
		FilesAdded:     len(set.added),
		FilesDeleted:   len(set.removed),
	}
	if err := store.UpsertFiles(set.refreshed); err != nil {
		return Result{}, err
	}
	changed := make([]model.FileEntry, 0, len(set.modified)+len(set.added))
	changed = append(changed, set.modified...)
	changed = append(changed, set.added...)
	if err := applyFilesAndDocs(store, repoRoot, changed, set.removed, &result); err != nil {
		return result, err
	}
	if len(changed) == 0 && len(set.removed) == 0 {
		return result, nil
	}
	summary, err := graph.IncrementalIndex(store, repoRoot, changed, set.removed)
	if err != nil {
		return result, err
	}
	result.ASTHits = summary.ASTHits
	result.GraphFilesAnalyzed = summary.FilesAnalyzed
	result.GraphFilesSkipped = summary.FilesSkipped
	result.GraphFilesRemoved = summary.FilesRemoved
	result.GraphNodes = summary.Nodes
	result.GraphEdges = summary.Edges
	return result, nil
}

// applyFilesAndDocs 写入变化文件的文件记录与文档，并删除已删文件的记录与文档。
func applyFilesAndDocs(store *storage.Store, repoRoot string, changed []model.FileEntry, removed []string, result *Result) error {
	if len(changed) > 0 {
		docs := make([]model.Doc, 0, len(changed))
		stale := make([]string, 0)
		for _, f := range changed {
			if err := store.Context().Err(); err != nil {
				return err
			}
			doc, ok := buildFileDoc(repoRoot, f)
			if !ok {
				// 文件变为不可索引时清掉旧文档，避免检索命中过期内容。
				stale = append(stale, docKey(f.Path))
				continue
			}
			docs = append(docs, doc)
		}
		if err := store.UpsertFiles(changed); err != nil {
			return err
		}
		if err := store.UpsertDocs(docs); err != nil {
			return err
		}
		if len(stale) > 0 {
			if err := store.DeleteDocs(stale); err != nil {
				return err
			}
		}
		result.DocsUpdated = len(docs)
	}
	if len(removed) > 0 {
		if err := store.DeleteFiles(removed); err != nil {
			return err
		}
		keys := make([]string, 0, len(removed))
		for _, p := range removed {
			keys = append(keys, docKey(p))
		}
		if err := store.DeleteDocs(keys); err != nil {
			return err
		}
	}
	return nil
}
