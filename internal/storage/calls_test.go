package storage

import (
	"repo-wiki/internal/model"
	"testing"
)

func TestCallCacheUpgrade(t *testing.T) {
	s := newProjectStore(t)
	seedSourceAndKnowledge(t, s)
	if _, err := s.db.Exec("DROP TABLE graph_calls; PRAGMA user_version=3"); err != nil {
		t.Fatal(err)
	}
	if err := s.migrate(); err != nil {
		t.Fatal(err)
	}
	f, ok, err := s.GetFile("main.go")
	if err != nil || !ok || f.Hash != "" {
		t.Fatalf("升级后必须重新提取旧文件的调用点: %v %+v", err, f)
	}
	if _, ok, err := s.GetDocMeta("card:auth"); err != nil || !ok {
		t.Fatalf("升级不得删除知识: %v", err)
	}
	f.Hash = "current"
	if err := s.UpsertFiles([]model.FileEntry{f}); err != nil {
		t.Fatal(err)
	}
	if err := s.migrate(); err != nil {
		t.Fatal(err)
	}
	f, ok, err = s.GetFile("main.go")
	if err != nil || !ok || f.Hash != "current" {
		t.Fatalf("同版本重新打开时不得使缓存失效: %v %+v", err, f)
	}
}

func TestV8MigrationPreservesExistingCalls(t *testing.T) {
	s := newProjectStore(t)
	seedSourceAndKnowledge(t, s)
	if _, err := s.db.Exec(`DROP TABLE graph_calls;
        CREATE TABLE graph_calls(caller TEXT,callee TEXT,start_line INTEGER,end_line INTEGER,PRIMARY KEY(caller,callee,start_line));
        CREATE INDEX calls_name ON graph_calls(callee);
        INSERT INTO graph_nodes VALUES('src','symbol','Run','main.go','go',1,4);
        INSERT INTO graph_calls VALUES('src','New',2,2);
        PRAGMA user_version=8`); err != nil {
		t.Fatal(err)
	}
	if err := s.migrate(); err != nil {
		t.Fatal(err)
	}
	calls, err := s.CallSitesFor("New", "go")
	if err != nil || len(calls) != 1 || calls[0].TargetDir != "" {
		t.Fatal(calls, err)
	}
	file, ok, err := s.GetFile("main.go")
	if err != nil || !ok || file.Hash != "" {
		t.Fatal(file, err)
	}
	if _, ok, err := s.GetDocMeta("card:auth"); err != nil || !ok {
		t.Fatal(err)
	}
}
