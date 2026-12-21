// dsn_test 覆盖 SQLite 连接串的关键 pragma。
package storage

import (
	"net/url"
	"strings"
	"testing"
)

func TestSQLiteDSNMemoryTempStore(t *testing.T) {
	dsn := sqliteDSN("/tmp/project.db")
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	pragmas := u.Query()["_pragma"]
	if !strings.Contains(strings.Join(pragmas, ","), "temp_store(MEMORY)") {
		t.Fatalf("DSN 应启用内存临时表，避免受限环境临时目录不可写: %v", pragmas)
	}
	if !strings.Contains(strings.Join(pragmas, ","), "journal_mode(WAL)") || !strings.Contains(strings.Join(pragmas, ","), "busy_timeout(5000)") {
		t.Fatalf("DSN 不应丢失原有 pragma: %v", pragmas)
	}
}
