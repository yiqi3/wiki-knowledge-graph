// write 实施知识写入：校验证据、保留原知识、记录冲突与贡献日志。
package lifecycle

import (
	"errors"
	"strings"

	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
	"repo-wiki/internal/storage"
)

var validKinds = map[string]bool{"card": true, "page": true, "memory": true}

// WriteKnowledge 写入或更新知识；与已验证知识冲突时保留原知识并记录冲突。
func WriteKnowledge(store *storage.Store, in WriteInput, commitHash string) (WriteOutcome, error) {
	if store == nil {
		return WriteOutcome{}, errors.New("存储未打开")
	}
	if err := validateWrite(in); err != nil {
		return WriteOutcome{}, err
	}
	return changeKnowledge(store, func(tx *storage.Store) (WriteOutcome, error) {
		return writeKnowledge(tx, in, commitHash)
	})
}

func changeKnowledge(store *storage.Store, fn func(*storage.Store) (WriteOutcome, error)) (WriteOutcome, error) {
	var out WriteOutcome
	err := store.Transaction(func(tx *storage.Store) error {
		var err error
		out, err = fn(tx)
		return err
	})
	if err != nil {
		return WriteOutcome{}, err
	}
	return out, nil
}

func writeKnowledge(store *storage.Store, in WriteInput, commitHash string) (WriteOutcome, error) {
	actor := in.Actor
	if actor == "" {
		actor = "ai"
	}
	oldDoc, hasOld, err := store.GetDoc(in.DocKey)
	if err != nil {
		return WriteOutcome{}, err
	}
	oldMeta, hasMeta, err := store.GetDocMeta(in.DocKey)
	if err != nil {
		return WriteOutcome{}, err
	}
	if hasOld && hasMeta && oldMeta.Status == model.StatusVerified {
		if !canOverrideVerified(in, oldMeta) {
			if err := store.RecordConflict(in.DocKey, "update_conflict", "新内容与已验证知识不一致且证据不足，保留原知识",
				oldDoc.Body, in.Body); err != nil {
				return WriteOutcome{}, err
			}
			return WriteOutcome{Written: false, Status: oldMeta.Status, Version: oldMeta.Version, ConflictRecorded: true,
				Note: "保留原有已验证知识并标记冲突，等待进一步确认"}, nil
		}
	}
	if hasOld && hasMeta {
		if err := store.SaveSnapshot(oldDoc, oldMeta); err != nil {
			return WriteOutcome{}, err
		}
	}
	return persistKnowledge(store, in, oldDoc, oldMeta, hasMeta, actor, commitHash)
}

func persistKnowledge(store *storage.Store, in WriteInput, oldDoc model.Doc, oldMeta model.DocMeta, hasMeta bool, actor, commitHash string) (WriteOutcome, error) {
	oldVersion := 0
	action := "create"
	if hasMeta {
		oldVersion = oldMeta.Version
		action = "update"
	}
	tokens := append(retrieval.NormalizeText(in.Title), retrieval.NormalizeText(in.Body)...)
	if len(tokens) > 256 {
		tokens = tokens[:256]
	}
	path := strings.TrimSpace(in.Path)
	if path == "" {
		path = in.DocKey
	}
	if oldDoc.Path != "" {
		path = oldDoc.Path
	}
	doc := model.Doc{Key: in.DocKey, Kind: in.Kind, Path: path, Title: in.Title, Body: in.Body, Tokens: tokens}
	if err := store.UpsertDocs([]model.Doc{doc}); err != nil {
		return WriteOutcome{}, err
	}
	if err := store.UpsertDocMeta(model.DocMeta{
		Key: in.DocKey, Name: in.Title, Kind: in.Kind, Status: in.Status, SourceFiles: in.SourceFiles,
		SourceVersion: commitHash, Basis: in.Basis, Module: in.Module, Symbols: in.Symbols, Summary: in.Summary,
	}); err != nil {
		return WriteOutcome{}, err
	}
	newMeta, _, err := store.GetDocMeta(in.DocKey)
	if err != nil {
		return WriteOutcome{}, err
	}
	nextVersion := newMeta.Version
	if err := store.SaveSnapshot(doc, newMeta); err != nil {
		return WriteOutcome{}, err
	}
	if err := store.AppendLog(model.KnowledgeLog{
		DocKey: in.DocKey, Action: action, OldVersion: oldVersion, NewVersion: nextVersion,
		Source: actor, CommitHash: commitHash, Reason: in.Basis, Status: in.Status, Actor: actor,
	}); err != nil {
		return WriteOutcome{}, err
	}
	return WriteOutcome{Written: true, Status: in.Status, Version: nextVersion, Note: "已写入并记录贡献日志"}, nil
}

func validateWrite(in WriteInput) error {
	if strings.TrimSpace(in.DocKey) == "" {
		return errors.New("文档标识不能为空")
	}
	if !validKinds[in.Kind] {
		return errors.New("kind 必须是 card、page 或 memory")
	}
	if strings.TrimSpace(in.Title) == "" || strings.TrimSpace(in.Body) == "" {
		return errors.New("title 与 content 不能为空")
	}
	if in.Status != model.StatusVerified && in.Status != model.StatusPending {
		return errors.New("写入状态只能为 verified 或 pending_verification")
	}
	if in.Status == model.StatusVerified && len(nonEmpty(in.SourceFiles)) == 0 {
		return errors.New("标记为 verified 必须提供 source_files")
	}
	return nil
}

// canOverrideVerified 只在人工确认或充分的源码证据下允许覆盖已验证知识。
func canOverrideVerified(in WriteInput, old model.DocMeta) bool {
	if in.Status != model.StatusVerified || len(nonEmpty(in.SourceFiles)) == 0 {
		return false
	}
	if strings.TrimSpace(in.Basis) == "" {
		return false
	}
	// 旧知识列出的来源文件必须被新证据覆盖或新证据独立成立（basis 明确）。
	for _, oldSrc := range old.SourceFiles {
		if !contains(in.SourceFiles, oldSrc) && !strings.Contains(in.Basis, oldSrc) {
			return false
		}
	}
	return true
}

func nonEmpty(v []string) []string {
	out := make([]string, 0, len(v))
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
