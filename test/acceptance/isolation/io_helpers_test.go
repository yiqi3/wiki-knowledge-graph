// io_helpers_test 提供 MCP 验收所需的只读文件与文本辅助函数。
package isolationaccept

import (
	"os"
	"strings"
	"testing"
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取文件失败 %s: %v", path, err)
	}
	return string(data)
}

func toText(items []map[string]any) string {
	var sb strings.Builder
	for _, item := range items {
		for _, v := range item {
			if s, ok := v.(string); ok {
				sb.WriteString(s)
				sb.WriteByte('\n')
			}
		}
	}
	return sb.String()
}
