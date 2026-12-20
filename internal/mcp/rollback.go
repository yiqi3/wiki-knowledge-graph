package mcp

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"repo-wiki/internal/lifecycle"
	"repo-wiki/internal/security"
	"repo-wiki/internal/storage"
)

// 只发布本服务管理的文件，迁移知识的历史路径不能用于回写原仓库。
func rollbackKnowledge(store *storage.Store, dataDir, id string, in maintenanceInput) (lifecycle.WriteOutcome, error) {
	var out lifecycle.WriteOutcome
	err := store.Transaction(func(tx *storage.Store) error {
		var err error
		out, err = lifecycle.Rollback(tx, in.DocKey, in.Version)
		if err != nil {
			return err
		}
		doc, ok, err := tx.GetDoc(in.DocKey)
		if err != nil || !ok {
			return errors.New("未找到回滚正文")
		}
		root, err := knowledgeRoot(dataDir, id)
		if err != nil {
			return err
		}
		data := []byte(doc.Body)
		rel := doc.Path
		journal := doc.Kind == "memory" && doc.Path == "memory/PROJECT.md" && doc.Key == "memory:"+doc.Title
		if journal {
			root = filepath.Join(filepath.Dir(root), "memory")
			rel = "PROJECT.md"
		} else if doc.Key != doc.Kind+":"+doc.Path || !strings.HasPrefix(doc.Path, doc.Kind+"/") {
			return nil
		}
		if err := os.MkdirAll(root, 0700); err != nil {
			return err
		}
		target, err := security.ResolveForWrite(root, rel)
		if err != nil {
			return err
		}
		if journal {
			data, err = appendMemory(target, doc.Title, doc.Body)
			if err != nil {
				return err
			}
		}
		return lifecycle.PublishFile(tx, target, data)
	})
	if err != nil {
		return lifecycle.WriteOutcome{}, errors.New("回滚失败，请检查版本、路径与目录写权限")
	}
	return out, nil
}
