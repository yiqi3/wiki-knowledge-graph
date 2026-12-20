package storage

import "testing"

func TestCallModeMigration(t *testing.T) {
	s := newProjectStore(t)
	if _, err := s.db.Exec("ALTER TABLE graph_calls DROP COLUMN call_mode; ALTER TABLE graph_edges DROP COLUMN call_mode; UPDATE graph_module SET name='go-visibility-v3:sample'; PRAGMA user_version=12"); err != nil {
		t.Fatal(err)
	}
	if err := s.migrate(); err != nil {
		t.Fatal(err)
	}
	for _, want := range []bool{true, false} {
		if got, err := s.UpdateGraphModule("sample"); err != nil || got != want {
			t.Fatal(got, err)
		}
	}
	if _, err := s.ListGraphEdges(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CallSitesFor("Entry", "go"); err != nil {
		t.Fatal(err)
	}
}
