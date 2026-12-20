package scanner

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
)

// HashFile 流式计算文件的 sha256 十六进制摘要。
// 错误信息不携带路径，避免把绝对路径暴露给调用方。
func HashFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", errors.New("读取文件失败")
	}
	defer file.Close()
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", errors.New("读取文件失败")
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}
