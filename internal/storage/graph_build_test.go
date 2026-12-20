package storage

import "testing"

func TestGraphBuildMigrationReanalyzesGoOnce(t *testing.T) {
	s := newProjectStore(t)
	if _, err := s.db.Exec("DROP TABLE graph_build; UPDATE graph_module SET name='go-visibility-v2:same'; PRAGMA user_version=11"); err != nil {
		t.Fatal(err)
	}
	if err := s.migrate(); err != nil {
		t.Fatal(err)
	}
	for _, want := range []bool{true, false} {
		if got, err := s.UpdateGraphModule("same"); err != nil || got != want {
			t.Fatalf("重建标志 %t，期望 %t，错误 %v", got, want, err)
		}
	}
	if builds, err := s.GraphBuilds(); err != nil || len(builds) != 0 {
		t.Fatal(builds, err)
	}
}
