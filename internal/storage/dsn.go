// dsn 生成 SQLite 连接串，统一启用 WAL、忙等待与外键。
package storage

import (
	"errors"
	"net/url"
	"path/filepath"
	"time"

	"modernc.org/sqlite"
)

func sqliteDSN(path string) string {
	// SQLite 的本地盘符 URI 必须是 file:///C:/...，否则盘符会被解析成主机名。
	local := filepath.ToSlash(path)
	if filepath.VolumeName(path) != "" && local[0] != '/' {
		local = "/" + local
	}
	u := url.URL{Scheme: "file", Path: local}
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "journal_mode(WAL)")
	// 事务只用于写入，在读取旧版本前取得写锁，避免并发升级或更新丢失。
	q.Set("_txlock", "immediate")
	q.Add("_pragma", "foreign_keys(1)")
	u.RawQuery = q.Encode()
	return u.String()
}

// 新库切换 WAL 时可能立即返回 SQLITE_BUSY。只对可重复的初始化重试，用户写入不重放。
func initializeSQLite(init func() error) error {
	deadline := time.Now().Add(5 * time.Second)
	for delay := 5 * time.Millisecond; ; delay = min(delay*2, 100*time.Millisecond) {
		err := init()
		var sqlErr *sqlite.Error
		if !errors.As(err, &sqlErr) || sqlErr.Code()&255 != 5 || time.Now().Add(delay).After(deadline) {
			return err
		}
		time.Sleep(delay)
	}
}
