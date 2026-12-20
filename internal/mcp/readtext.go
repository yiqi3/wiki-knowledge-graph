// readtext 读取源码文本并限制大小，跳过二进制与大文件。
package mcp

import (
	"bytes"
	"errors"
	"os"
)

const maxDocBytes = 512 * 1024

func readText(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > maxDocBytes {
		return "", errors.New("文件不可索引")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return "", errors.New("疑似二进制文件")
	}
	return string(data), nil
}
