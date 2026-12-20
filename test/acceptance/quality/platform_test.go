package qualityaccept

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestGoPlatformAndAcronyms(t *testing.T) {
	env := newProject(t, map[string]string{
		"pipe_windows.go":     "package pipe\nconst MAX_FRAME = 25\nfunc NewPipe(){}",
		"pipe_linux_amd64.go": "package pipe\nfunc NewPipe(){_=MAX_FRAME}",
		"pipe_test.go":        "package pipe\nfunc TestPipe(){NewPipe();_=MAX_FRAME}",
		"api.go":              "package pipe\ntype URI string",
		"parsed.go":           "package pipe\ntype ParsedURI struct{}",
		"wire.go":             "package pipe\nfunc Decode(u URI){}",
		"wire_test.go":        "package pipe\nvar x URI",
	})
	for _, tc := range []struct {
		query string
		paths []string
	}{
		{"Windows 下 NewPipe 定义在哪里？", []string{"pipe_windows.go"}},
		{"Where is NewPipe defined for Linux?", []string{"pipe_linux_amd64.go"}},
		{"Which files define NewPipe for the different builds?", []string{"pipe_linux_amd64.go", "pipe_windows.go"}},
		{"Windows 和 Linux 的 NewPipe 分别在哪实现？", []string{"pipe_linux_amd64.go", "pipe_windows.go"}},
		{"哪些非测试源文件定义或使用 MAX_FRAME？", []string{"pipe_linux_amd64.go", "pipe_windows.go"}},
		{"这个 URI 类型 ParsedURI 的声明在哪？", []string{"parsed.go"}},
		{"URI 和 ParsedURI 的定义在哪？", []string{"api.go", "parsed.go"}},
		{"Where is URI defined or referenced outside tests?", []string{"api.go", "wire.go"}},
		{"Find references and definitions for URI, excluding tests.", []string{"api.go", "wire.go"}},
	} {
		got := pathsOf(ask(t, env.store, tc.query, false))
		slices.Sort(got)
		if !slices.Equal(got, tc.paths) {
			t.Errorf("%s 命中 %v，期望 %v", tc.query, got, tc.paths)
		}
	}
}

func TestCaseSensitiveCandidateLimit(t *testing.T) {
	files := map[string]string{
		"z/reader.go": "package z\nfunc Word32(v uint32){}",
		"z/wire.go":   "package z\nfunc Consume(){Word32(0)}",
	}
	// 高频小写标识符占满全文候选时，仍要给大小写正确的声明和调用留出名额。
	for i := 0; i < 105; i++ {
		files[fmt.Sprintf("freq/x%03d.go", i)] = "package freq\n" + strings.Repeat("var _ word32\n", 4)
	}
	env := newProject(t, files)
	got := pathsOf(ask(t, env.store, "哪些文件定义或使用 Word32？", false))
	slices.Sort(got)
	if !slices.Equal(got, []string{"z/reader.go", "z/wire.go"}) {
		t.Fatal(got)
	}
}

func TestTechnicalLocationFromDescription(t *testing.T) {
	env := newProject(t, map[string]string{
		"queue/connection.go":      "package queue\nfunc RetryConnection(){ /* Configure retry timeout. */ }",
		"queue/storage.go":         "package queue\nfunc WriteLog(){}",
		"queue/connection_test.go": "package queue\nfunc TestRetryTimeout(){}",
		"queue/reader.go":          "package queue\nfunc OpenFile(){}",
	})
	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"哪里实现连接超时重试？", []string{"queue/connection.go"}},
		{"UnknownClient 哪里实现连接超时重试？", nil},
		{"FAKEAPI 哪里实现连接超时重试？", nil},
		{"文件缓存在哪里实现？", nil},
	} {
		got := pathsOf(ask(t, env.store, tc.query, false))
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s 命中 %v", tc.query, got)
		}
	}
}
