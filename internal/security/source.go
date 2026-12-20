package security

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
)

// 全文和图谱共用默认扫描上限。额外的扫描限额可提前排除文件。
const MaxSourceBytes = 2 << 20

// 打开前排除非普通文件，打开后仍限制实际读取量，防止文件在检查后增长。
func ReadSource(root, rel string) ([]byte, bool) {
	target, err := ResolveInside(root, filepath.FromSlash(rel))
	if err != nil {
		return nil, false
	}
	info, err := os.Stat(target)
	if err != nil || !info.Mode().IsRegular() || info.Size() > MaxSourceBytes {
		return nil, false
	}
	f, err := os.Open(target)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxSourceBytes+1))
	if err != nil || len(data) > MaxSourceBytes || bytes.IndexByte(data, 0) >= 0 {
		return nil, false
	}
	return data, true
}
