package storage

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"repo-wiki/internal/usage"
)

func TestTaskUsageIsolationAndRetry(t *testing.T) {
	s := newProjectStore(t)
	sibling := newProjectStore(t)
	if m, err := s.TaskUsage(); err != nil || m != nil {
		t.Fatal(m, err)
	}
	r := usage.Record{ID: "private-task-id", Context: true}
	if ok, err := s.RecordTaskUsage(r); err != nil || !ok {
		t.Fatal(err)
	}
	if ok, err := s.RecordTaskUsage(r); err != nil || ok {
		t.Fatal("重复计数", err)
	}
	if m, err := sibling.TaskUsage(); err != nil || m != nil {
		t.Fatal("跨项目泄漏", m, err)
	}
	if ok, err := sibling.RecordTaskUsage(r); err != nil || !ok {
		t.Fatal(err)
	}
	out := func(store *Store) string {
		t.Helper()
		var b bytes.Buffer
		if err := store.ExportTaskUsage(&b); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	if strings.Contains(out(s), r.ID) || out(s) == out(sibling) || !strings.HasSuffix(out(s), ",1,0,0\n") {
		t.Fatal("导出没有隔离或包含明文")
	}
	r.Searched = true
	if ok, err := s.RecordTaskUsage(r); !errors.Is(err, ErrTaskConflict) || ok {
		t.Fatal("覆盖已有记录", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.WithContext(ctx).TaskUsage(); err == nil {
		t.Fatal("忽略取消")
	}
	if _, err := s.ClearSourceData(); err != nil {
		t.Fatal(err)
	}
	m, err := s.TaskUsage()
	if err != nil || m == nil || m.Total != 1 || m.ContextOnly != 1 || m.Searched != 0 {
		t.Fatal(m, err)
	}
}

func TestSharedTaskUsageConcurrent(t *testing.T) {
	s := newProjectStore(t)
	tree := newProjectStore(t)
	view := *tree
	view.shared = s
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := usage.Record{ID: "from-worktree", Context: true, Searched: true, Gap: true}
			if _, err := view.RecordTaskUsage(r); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if m, err := s.TaskUsage(); err != nil || m == nil || m.Total != 1 || m.Gaps != 1 {
		t.Fatal(m, err)
	}
	if m, err := tree.TaskUsage(); err != nil || m != nil {
		t.Fatal("误写入工作区快照", m, err)
	}
}

func TestTaskUsageUpgrade(t *testing.T) {
	s := newProjectStore(t)
	seedSourceAndKnowledge(t, s)
	if _, err := s.db.Exec("DROP TABLE task_usage; PRAGMA user_version=10"); err != nil {
		t.Fatal(err)
	}
	if err := s.migrate(); err != nil {
		t.Fatal(err)
	}
	if m, err := s.TaskUsage(); err != nil || m != nil {
		t.Fatal(m, err)
	}
	if _, ok, err := s.GetDocMeta("card:auth"); err != nil || !ok {
		t.Fatal("升级不得删除知识", err)
	}
	if ok, err := s.RecordTaskUsage(usage.Record{ID: "wrong", Gap: true}); err == nil || ok {
		t.Fatal("非法标记")
	}
}
