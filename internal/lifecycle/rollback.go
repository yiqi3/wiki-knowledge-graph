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
	return changeKnowledge(store, func(tx *storage.Store) (WriteOutcome, error) {
		return rollback(tx, docKey, version)
	})
}

func rollback(store *storage.Store, docKey string, version int) (WriteOutcome, error) {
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
	meta, err := store.SnapshotMeta(docKey, version)
	if err != nil {
		return WriteOutcome{}, err
	}
	meta.Key, meta.Name, meta.Kind, meta.Status = docKey, v.Title, v.Kind, v.Status
	if meta.Status == "" || (meta.Status == model.StatusVerified && len(nonEmpty(meta.SourceFiles)) == 0) {
		meta.Status = model.StatusPending
	}
	if hasMeta {
		cur, ok, err := store.GetDoc(docKey)
		if err != nil {
			return WriteOutcome{}, err
		}
		if !ok {
			return WriteOutcome{}, errors.New("当前正文缺失，无法保留回滚前版本")
		}
		if err := store.SaveSnapshot(cur, curMeta); err != nil {
			return WriteOutcome{}, err
		}
	}
	return restoreVersion(store, v, meta, curMeta.Version)
}

func restoreVersion(store *storage.Store, v model.DocVersion, meta model.DocMeta, oldVersion int) (WriteOutcome, error) {
	docKey, version, status := v.Key, v.Version, meta.Status
	tokens := append(retrieval.NormalizeText(v.Title), retrieval.NormalizeText(v.Body)...)
	if len(tokens) > 256 {
		tokens = tokens[:256]
	}
	doc := model.Doc{Key: docKey, Kind: v.Kind, Path: v.Path, Title: v.Title, Body: v.Body, Tokens: tokens}
	if err := store.UpsertDocs([]model.Doc{doc}); err != nil {
		return WriteOutcome{}, err
	}
	if err := store.UpsertDocMeta(meta); err != nil {
		return WriteOutcome{}, err
	}
	newMeta, _, err := store.GetDocMeta(docKey)
	if err != nil {
		return WriteOutcome{}, err
	}
	if err := store.SaveSnapshot(doc, newMeta); err != nil {
		return WriteOutcome{}, err
	}
	if err := store.AppendLog(model.KnowledgeLog{
		DocKey: docKey, Action: "rollback", OldVersion: oldVersion, NewVersion: newMeta.Version,
		Source: "human", Reason: "回滚到版本 " + fmt.Sprint(version), Status: status, Actor: "human",
	}); err != nil {
		return WriteOutcome{}, err
	}
	return WriteOutcome{Written: true, Status: status, Version: newMeta.Version, Note: "已恢复历史版本正文，回滚前版本仍保留"}, nil
}
