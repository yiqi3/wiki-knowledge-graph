// status 实施知识状态流转：可能过期与已失效都必须留痕，不删除文档。
package lifecycle

import (
	"errors"
	"strings"

	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

// MarkPossiblyStale 把指定知识标为可能过期；只处理已验证或待验证的知识。
// 返回本次实际改动的文档数；已处于可能过期的不重复计数，保证重复调用幂等。
func MarkPossiblyStale(store *storage.Store, docKeys []string, reason string) (int, error) {
	if store == nil {
		return 0, errors.New("存储未打开")
	}
	if strings.TrimSpace(reason) == "" {
		reason = "对应源码发生变化"
	}
	var count int
	err := store.Transaction(func(tx *storage.Store) error {
		var err error
		count, err = markStale(tx, docKeys, reason)
		return err
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}

func markStale(store *storage.Store, docKeys []string, reason string) (int, error) {
	marked := 0
	for _, key := range docKeys {
		if strings.TrimSpace(key) == "" {
			continue
		}
		meta, ok, err := store.GetDocMeta(key)
		if err != nil {
			return marked, err
		}
		if !ok || meta.Status == model.StatusPossiblyStale || meta.Status == model.StatusDeprecated {
			continue
		}
		if err := store.SetDocStatus(key, model.StatusPossiblyStale); err != nil {
			return marked, err
		}
		if err := store.AppendLog(model.KnowledgeLog{
			DocKey: key, Action: "mark_possibly_stale", OldVersion: meta.Version, NewVersion: meta.Version,
			Source: "git", Reason: reason, Status: model.StatusPossiblyStale, Actor: "system",
		}); err != nil {
			return marked, err
		}
		marked++
	}
	return marked, nil
}

// Deprecate 把知识标为已失效并记录日志；不删除文档，保留可追溯性。
func Deprecate(store *storage.Store, docKey, reason string) error {
	if store == nil {
		return errors.New("存储未打开")
	}
	if strings.TrimSpace(docKey) == "" {
		return errors.New("文档标识不能为空")
	}
	return store.Transaction(func(tx *storage.Store) error { return deprecate(tx, docKey, reason) })
}

func deprecate(store *storage.Store, docKey, reason string) error {
	meta, ok, err := store.GetDocMeta(docKey)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("知识元数据不存在")
	}
	if err := store.SetDocStatus(docKey, model.StatusDeprecated); err != nil {
		return err
	}
	return store.AppendLog(model.KnowledgeLog{
		DocKey: docKey, Action: "deprecate", OldVersion: meta.Version, NewVersion: meta.Version,
		Source: "human", Reason: reason, Status: model.StatusDeprecated, Actor: "human",
	})
}
