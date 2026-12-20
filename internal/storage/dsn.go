// dsn 生成 SQLite 连接串，统一启用 WAL、忙等待与外键。
package storage

import (
	"net/url"
	"path/filepath"
)

func sqliteDSN(path string) string {
	// SQLite 的本地盘符 URI 必须是 file:///C:/...，否则盘符会被解析成主机名。
	local := filepath.ToSlash(path)
	if filepath.VolumeName(path) != "" && local[0] != '/' {
		local = "/" + local
	}
	u := url.URL{Scheme: "file", Path: local}
	q := url.Values{}
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "foreign_keys(1)")
	u.RawQuery = q.Encode()
	return u.String()
}
