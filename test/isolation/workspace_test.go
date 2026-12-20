// workspace_test 验证 workspace_id/session_id 记录与同名工作区、会话隔离。
package isolation

import (
	"database/sql"
	"testing"
)

func TestWorkspaceAndSessionRecords(t *testing.T) {
	f := newFixture(t)
	repoA := newRepoDir(t, "repo-a")
	repoB := newRepoDir(t, "repo-b")
	a := f.register(repoA)
	b := f.register(repoB)
	sa := f.openStore(a.ProjectID)
	sb := f.openStore(b.ProjectID)
	// 同一仓库多工作区（主工作区 + Worktree）；不同项目可以有同名 workspace_id 与 session_id。
	if err := sa.EnsureWorkspace("ws-main", repoA); err != nil {
		t.Fatal(err)
	}
	if err := sa.EnsureWorkspace("ws-wt", repoA+"/wt"); err != nil {
		t.Fatal(err)
	}
	if err := sb.EnsureWorkspace("ws-main", repoB); err != nil {
		t.Fatal(err)
	}
	if err := sa.EnsureSession("sess-1", "ws-main"); err != nil {
		t.Fatal(err)
	}
	if err := sa.EnsureSession("sess-2", "ws-wt"); err != nil {
		t.Fatal(err)
	}
	if err := sb.EnsureSession("sess-1", "ws-main"); err != nil {
		t.Fatal(err)
	}
	// 未知工作区不得记录会话；空标识被拒绝。
	if err := sa.EnsureSession("sess-bad", "ws-missing"); err == nil {
		t.Fatal("未知 workspace_id 不得记录会话")
	}
	if err := sa.EnsureWorkspace("", repoA); err == nil {
		t.Fatal("空 workspace_id 必须被拒绝")
	}
	if err := sa.EnsureSession("", "ws-main"); err == nil {
		t.Fatal("空 session_id 必须被拒绝")
	}
	dbA := openProjectDB(t, f.dataDir, a.ProjectID)
	dbB := openProjectDB(t, f.dataDir, b.ProjectID)
	for _, tc := range []struct {
		name  string
		db    *sql.DB
		want  []string
		paths []string
	}{
		{"A", dbA, []string{"ws-main", "ws-wt"}, []string{repoA, repoA + "/wt"}},
		{"B", dbB, []string{"ws-main"}, []string{repoB}},
	} {
		wsIDs := queryColumn(t, tc.db, `SELECT workspace_id FROM workspaces ORDER BY workspace_id`)
		if len(wsIDs) != len(tc.want) {
			t.Fatalf("%s 项目工作区记录数不对: %v", tc.name, wsIDs)
		}
		for _, want := range tc.want {
			if !contains(wsIDs, want) {
				t.Fatalf("%s 项目缺少工作区 %s: %v", tc.name, want, wsIDs)
			}
		}
		for i, p := range tc.paths {
			got := queryColumn(t, tc.db, `SELECT path FROM workspaces WHERE workspace_id = ?`, tc.want[i])
			if len(got) != 1 || got[0] != p {
				t.Fatalf("%s 项目工作区路径不对: want %s got %v", tc.name, p, got)
			}
		}
	}
	sessA := queryColumn(t, dbA, `SELECT session_id FROM sessions ORDER BY session_id`)
	sessB := queryColumn(t, dbB, `SELECT session_id FROM sessions ORDER BY session_id`)
	if !contains(sessA, "sess-1") || !contains(sessA, "sess-2") || contains(sessA, "sess-3") {
		t.Fatalf("A 项目会话记录串库: %v", sessA)
	}
	if !contains(sessB, "sess-1") || len(sessB) != 1 {
		t.Fatalf("B 项目会话记录串库: %v", sessB)
	}
	// 同名 session_id 在两个项目中指向各自的工作区，不互相覆盖。
	gotA := queryColumn(t, dbA, `SELECT workspace_id FROM sessions WHERE session_id = 'sess-1'`)
	gotB := queryColumn(t, dbB, `SELECT workspace_id FROM sessions WHERE session_id = 'sess-1'`)
	if len(gotA) != 1 || gotA[0] != "ws-main" || len(gotB) != 1 || gotB[0] != "ws-main" {
		t.Fatalf("会话归属记录异常: A=%v B=%v", gotA, gotB)
	}
}
