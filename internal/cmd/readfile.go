// readfile 读取源码文本并限制大小，避免二进制或超大文件进入索引。
package cmd

import (
	"bytes"
	"errors"
	"os"
)

const maxDocBytes = 512 * 1024

func readTextFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("不是普通文件")
	}
	if info.Size() > maxDocBytes {
		return "", errors.New("文件超过索引上限")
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
