// publish 实现知识写入与磁盘文件的原子发布，供 MCP 写入与导出入库共用。
package lifecycle

import (
	"os"
	"path/filepath"

	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

// CanOverrideVerified 导出覆盖判定供入库预览复用，规则与写入路径保持一致。
func CanOverrideVerified(in WriteInput, old model.DocMeta) bool {
	return canOverrideVerified(in, old)
}

// WriteKnowledgeFile 在同一事务内写知识并替换磁盘文件；文件发布失败时数据库回滚。
func WriteKnowledgeFile(store *storage.Store, in WriteInput, target string, data []byte) (WriteOutcome, error) {
	var out WriteOutcome
	err := store.Transaction(func(tx *storage.Store) error {
		var err error
		out, err = WriteKnowledge(tx, in, "")
		if err != nil || !out.Written {
			return err
		}
		return PublishFile(tx, target, data)
	})
	if err != nil {
		return WriteOutcome{}, err
	}
	return out, nil
}

// PublishFile 以同目录临时文件原子替换目标，供同事务内的知识落盘与回滚复用。
func PublishFile(tx *storage.Store, target string, data []byte) error {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".knowledge-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := tx.Context().Err(); err != nil {
		return err
	}
	return os.Rename(f.Name(), target)
}
