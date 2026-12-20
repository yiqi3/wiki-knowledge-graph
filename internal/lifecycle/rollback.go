// rollback 实现知识版本回滚：恢复历史正文与状态，保留回滚前的版本以便再次追溯。
package lifecycle

import (
	"errors"
	"fmt"

	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
	"repo-wiki/internal/storage"
)

// Rollback 把知识恢复到指定历史版本；不删除历史版本。
func Rollback(store *storage.Store, docKey string, version int) (WriteOutcome, error) {
	if store == nil {
		return WriteOutcome{}, errors.New("存储未打开")
	}
	if docKey == "" || version <= 0 {
		return WriteOutcome{}, errors.New("回滚需要文档标识与正版本号")
	}
	v, ok, err := store.GetDocVersion(docKey, version)
	if err != nil {
		return WriteOutcome{}, err
	}
	if !ok {
		return WriteOutcome{}, fmt.Errorf("找不到版本 %d", version)
	}
	curMeta, hasMeta, err := store.GetDocMeta(docKey)
	if err != nil {
		return WriteOutcome{}, err
	}
	status := v.Status
	if status == "" {
		status = model.StatusPending
	}
	if hasMeta {
		if curDoc, ok, err := findDoc(store, docKey); err == nil && ok {
			_ = store.SaveDocVersion(model.DocVersion{Key: docKey, Version: curMeta.Version, Title: curDoc.Title, Body: curDoc.Body, Path: curDoc.Path, Kind: curDoc.Kind, Status: curMeta.Status, CreatedAt: curMeta.UpdatedAt})
		}
	}
	tokens := append(retrieval.NormalizeText(v.Title), retrieval.NormalizeText(v.Body)...)
	if len(tokens) > 256 {
		tokens = tokens[:256]
	}
	if err := store.UpsertDocs([]model.Doc{{Key: docKey, Kind: v.Kind, Path: v.Path, Title: v.Title, Body: v.Body, Tokens: tokens}}); err != nil {
		return WriteOutcome{}, err
	}
	meta := model.DocMeta{Key: docKey, Name: v.Title, Kind: v.Kind, Status: status, Basis: "回滚到版本 " + fmt.Sprint(version), SourceFiles: []string{}}
	if hasMeta {
		meta.SourceFiles = curMeta.SourceFiles
		meta.Module = curMeta.Module
		meta.Symbols = curMeta.Symbols
	}
	if err := store.UpsertDocMeta(meta); err != nil {
		return WriteOutcome{}, err
	}
	newMeta, _, err := store.GetDocMeta(docKey)
	if err != nil {
		return WriteOutcome{}, err
	}
	if err := store.AppendLog(model.KnowledgeLog{
		DocKey: docKey, Action: "rollback", OldVersion: curMeta.Version, NewVersion: newMeta.Version,
		Source: "human", Reason: "回滚到版本 " + fmt.Sprint(version), Status: status, Actor: "human",
	}); err != nil {
		return WriteOutcome{}, err
	}
	return WriteOutcome{Written: true, Status: status, Version: newMeta.Version, Note: "已恢复历史版本正文，回滚前版本仍保留"}, nil
}
