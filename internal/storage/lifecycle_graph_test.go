package storage

import (
	"testing"

	"repo-wiki/internal/model"
)

func newProjectStore(t *testing.T) *Store {
	t.Helper()
	dataDir := t.TempDir()
	reg, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reg.Close() })
	p, err := reg.RegisterProject(newGitRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	s, err := OpenProjectStore(dataDir, p.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestDocMetaVersioningAndStatus(t *testing.T) {
	s := newProjectStore(t)
	if err := s.UpsertDocMeta(model.DocMeta{Key: "card:a", Status: model.StatusPending, SourceFiles: []string{"a.go"}, Basis: "读源码", Module: "core"}); err != nil {
		t.Fatal(err)
	}
	m, ok, err := s.GetDocMeta("card:a")
	if err != nil || !ok || m.Version != 1 || m.Status != model.StatusPending {
		t.Fatalf("首次元数据不对: %v %+v", err, m)
	}
	if err := s.UpsertDocMeta(model.DocMeta{Key: "card:a", Status: model.StatusVerified, SourceFiles: []string{"a.go"}, Basis: "测试通过"}); err != nil {
		t.Fatal(err)
	}
	m, _, _ = s.GetDocMeta("card:a")
	if m.Version != 2 || m.Status != model.StatusVerified {
		t.Fatalf("第二次更新版本应递增: %+v", m)
	}
	if err := s.UpsertDocMeta(model.DocMeta{Key: "card:b", Status: "bogus"}); err == nil {
		t.Fatal("非法状态必须拒绝")
	}
	if err := s.SetDocStatus("card:a", model.StatusPossiblyStale); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDocStatus("missing", model.StatusDeprecated); err == nil {
		t.Fatal("不存在的元数据必须报错")
	}
	metas, err := s.ListDocMetas()
	if err != nil || len(metas) != 1 || metas[0].Status != model.StatusPossiblyStale {
		t.Fatalf("列表不对: %v %+v", err, metas)
	}
}

func TestKnowledgeLogAppendAndList(t *testing.T) {
	s := newProjectStore(t)
	if err := s.AppendLog(model.KnowledgeLog{DocKey: "card:a", Action: "create", OldVersion: 0, NewVersion: 1, Source: "ai", Status: model.StatusPending}); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendLog(model.KnowledgeLog{DocKey: "card:a", Action: "update", OldVersion: 1, NewVersion: 2, Source: "ai", Reason: "补证据"}); err != nil {
		t.Fatal(err)
	}
	logs, err := s.ListLogs("card:a", 10)
	if err != nil || len(logs) != 2 {
		t.Fatalf("应有两日志: %v %+v", err, logs)
	}
	if logs[0].Action != "update" || logs[0].NewVersion != 2 {
		t.Fatalf("应按时间倒序: %+v", logs[0])
	}
	if err := s.AppendLog(model.KnowledgeLog{DocKey: ""}); err == nil {
		t.Fatal("缺文档键必须拒绝")
	}
}

func TestConflictRecordAndResolve(t *testing.T) {
	s := newProjectStore(t)
	if err := s.RecordConflict("card:a", "update_conflict", "与已验证知识不一致", "旧内容", "新内容"); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListConflicts("open")
	if err != nil || len(list) != 1 || list[0].DocKey != "card:a" {
		t.Fatalf("冲突记录不对: %v %+v", err, list)
	}
	if err := s.ResolveConflict(list[0].ID, "resolved"); err != nil {
		t.Fatal(err)
	}
	list, _ = s.ListConflicts("open")
	if len(list) != 0 {
		t.Fatalf("已处理冲突不应再出现在 open: %+v", list)
	}
	if err := s.ResolveConflict(999, "resolved"); err == nil {
		t.Fatal("不存在的冲突应报错")
	}
	if err := s.ResolveConflict(1, "whatever"); err == nil {
		t.Fatal("非法处理结果必须拒绝")
	}
}

func TestGraphStoreNodesEdgesAndNeighbors(t *testing.T) {
	s := newProjectStore(t)
	nodes := []model.GraphNode{
		{ID: "file:main.go", Kind: "file", Name: "main.go", Path: "main.go", StartLine: 1, EndLine: 10},
		{ID: "symbol:main.go:main", Kind: "symbol", Name: "main", Path: "main.go", StartLine: 3, EndLine: 6},
		{ID: "symbol:main.go:helper", Kind: "symbol", Name: "helper", Path: "main.go", StartLine: 8, EndLine: 10},
	}
	if err := s.UpsertGraphNodes(nodes); err != nil {
		t.Fatal(err)
	}
	edges := []model.GraphEdge{
		{Src: "symbol:main.go:main", Dst: "symbol:main.go:helper", RelType: "calls", SourcePath: "main.go", StartLine: 4, EndLine: 4, EvidenceType: "static_analysis", Confidence: "static"},
		{Src: "file:main.go", Dst: "symbol:main.go:main", RelType: "defines", SourcePath: "main.go", StartLine: 3, EndLine: 3, EvidenceType: "static_analysis", Confidence: "static"},
	}
	if err := s.UpsertGraphEdges(edges); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertGraphEdges(edges); err != nil {
		t.Fatal(err)
	}
	all, err := s.ListGraphEdges()
	if err != nil || len(all) != 2 {
		t.Fatalf("重复写入不应产生重复边: %v %d", err, len(all))
	}
	ns, es, err := s.GraphNeighbors("main", 2)
	if err != nil || len(ns) != 3 || len(es) != 2 {
		t.Fatalf("邻居查询不对: %v 节点=%d 边=%d", err, len(ns), len(es))
	}
	if bad := []model.GraphEdge{{Src: "a", Dst: "b", RelType: "calls", EvidenceType: "lie", Confidence: "static"}}; s.UpsertGraphEdges(bad) == nil {
		t.Fatal("非法证据类型必须拒绝")
	}
	if bad := []model.GraphEdge{{Src: "a", Dst: "b", RelType: "calls", EvidenceType: "static_analysis", Confidence: "certain"}}; s.UpsertGraphEdges(bad) == nil {
		t.Fatal("非法置信状态必须拒绝")
	}
	if err := s.ClearGraph(); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.ListGraphNodes(); len(n) != 0 {
		t.Fatal("清空后仍剩节点")
	}
}

func TestStoreMigratesFromVersion1(t *testing.T) {
	// 真实模拟 v1 旧库：只保留 v1 的表，删除 v2/v3 新增的表与列，再验证升级保留旧数据。
	s := newProjectStore(t)
	if err := s.UpsertDocs([]model.Doc{{Key: "old", Kind: "card", Path: "old.md", Title: "旧", Body: "旧内容", Tokens: []string{"旧"}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertDocMeta(model.DocMeta{Key: "old", Status: model.StatusPending}); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`DROP TABLE IF EXISTS doc_versions`,
		`DROP TABLE IF EXISTS module_meta`,
		`ALTER TABLE doc_meta DROP COLUMN name`,
		`ALTER TABLE doc_meta DROP COLUMN kind`,
		`ALTER TABLE doc_meta DROP COLUMN symbols`,
		`ALTER TABLE doc_meta DROP COLUMN summary`,
		`ALTER TABLE doc_meta DROP COLUMN source_version`,
		`ALTER TABLE doc_meta DROP COLUMN last_verified_at`,
		`PRAGMA user_version = 1`,
	} {
		if _, err := s.db.Exec(stmt); err != nil {
			t.Fatalf("准备旧库失败 %s: %v", stmt, err)
		}
	}
	if err := s.migrate(); err != nil {
		t.Fatalf("v1 旧库迁移失败: %v", err)
	}
	var ver int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&ver); err != nil || ver != schemaVersion {
		t.Fatalf("迁移后版本应为 %d: %v %d", schemaVersion, err, ver)
	}
	if err := s.UpsertDocMeta(model.DocMeta{Key: "k", Status: model.StatusPending}); err != nil {
		t.Fatalf("迁移后新表应可用: %v", err)
	}
	hits, err := s.SearchDocs([]string{"旧"}, 5)
	if err != nil || len(hits) != 1 {
		t.Fatalf("迁移不得丢旧文档: %v %+v", err, hits)
	}
}
