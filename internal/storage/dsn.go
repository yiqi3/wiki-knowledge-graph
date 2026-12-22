// dsn 生成 SQLite 连接串，统一启用 WAL、忙等待与外键。
package storage

import (
	"errors"
	"net/url"
	"path/filepath"
	"sync"
	"time"

	"modernc.org/sqlite"
)

func sqliteDSN(path string) string {
	return sqliteDSNWith(path, "WAL", false)
}

// sqliteDSNWith 生成指定日志模式与读写方式的连接串；只读连接不设置写参数。
func sqliteDSNWith(path, journal string, readOnly bool) string {
	// SQLite 的本地盘符 URI 必须是 file:///C:/...，否则盘符会被解析成主机名。
	local := filepath.ToSlash(path)
	if filepath.VolumeName(path) != "" && local[0] != '/' {
		local = "/" + local
	}
	u := url.URL{Scheme: "file", Path: local}
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(5000)")
	if readOnly {
		q.Set("mode", "ro")
	} else {
		q.Add("_pragma", "journal_mode("+journal+")")
		// 事务只用于写入，在读取旧版本前取得写锁，避免并发升级或更新丢失。
		q.Set("_txlock", "immediate")
	}
	q.Add("_pragma", "foreign_keys(1)")
	// 临时表与排序放内存，避免受限环境临时目录不可写时无法打开数据库。
	q.Add("_pragma", "temp_store(MEMORY)")
	u.RawQuery = q.Encode()
	return u.String()
}

var opening sync.Map

// 同一文件按到达顺序初始化，避免首次迁移尚未提交就耗尽其他连接的忙等待时间。
// 仅队尾清除记录。不同数据库不互相等待，跨进程竞争仍由 SQLite 处理。
func initializeSQLite(file string, init func() error) error {
	done := make(chan struct{})
	prev, waiting := opening.Swap(file, done)
	if waiting {
		<-prev.(chan struct{})
	}
	defer func() {
		opening.CompareAndDelete(file, done)
		close(done)
	}()

	// 只重试可重复的初始化，用户写入不重放。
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
