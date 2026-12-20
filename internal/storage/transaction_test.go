package storage

import (
	"context"
	"errors"
	"testing"

	"repo-wiki/internal/model"
)

func TestCancelTransactionRestoresSnapshot(t *testing.T) {
	store := newProjectStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err := store.WithContext(ctx).Transaction(func(view *Store) error {
		if err := view.UpsertFiles([]model.FileEntry{{Path: "partial.go"}}); err != nil {
			return err
		}
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("事务未报告取消: %v", err)
	}
	if _, found, err := store.GetFile("partial.go"); err != nil || found {
		t.Fatalf("取消后应回滚: %v %v", found, err)
	}
}

func TestSnapshotRollsBackWithoutEvidence(t *testing.T) {
	store := newProjectStore(t)
	if _, err := store.db.Exec("DROP TABLE version_evidence"); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveSnapshot(model.Doc{Key: "x"}, model.DocMeta{Key: "x", Version: 1}); err == nil {
		t.Fatal("未报告证据保存失败")
	}
	if _, found, err := store.GetDocVersion("x", 1); err != nil || found {
		t.Fatal("残留不完整版本")
	}
}
