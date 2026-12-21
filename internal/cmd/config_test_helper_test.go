// config_test_helper 为命令行测试生成受保护的配置文件，避免平台权限差异影响用例。
package cmd

import (
	"os"
	"testing"
)

// writePrivateConfig 先生成受保护配置再写入内容，避免 Windows 下直接新建文件继承过宽 DACL。
func writePrivateConfig(t *testing.T, path, body string) {
	t.Helper()
	if _, _, err := prepareHTTPConfig(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}
