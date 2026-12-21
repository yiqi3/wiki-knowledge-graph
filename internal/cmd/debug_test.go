// debug_test 覆盖调试开关识别与输出行为。
package cmd

import (
	"bytes"
	"strings"
	"testing"
)

func TestDebugRequested(t *testing.T) {
	t.Setenv("RW_DEBUG", "")
	cases := []struct {
		args []string
		want bool
	}{
		{[]string{"-debug"}, true},
		{[]string{"-repo", ".", "-debug"}, true},
		{[]string{"-debug=true"}, true},
		{[]string{"-debug=false"}, false},
		{[]string{"-repo", "."}, false},
		{nil, false},
	}
	for _, c := range cases {
		if got := debugRequested(c.args); got != c.want {
			t.Fatalf("debugRequested(%v)=%v，期望 %v", c.args, got, c.want)
		}
	}
	t.Setenv("RW_DEBUG", "1")
	if !debugRequested(nil) {
		t.Fatal("RW_DEBUG=1 应开启调试")
	}
}

func TestDebugfOnlyWhenEnabled(t *testing.T) {
	var buf bytes.Buffer
	enableDebug(&buf)
	debugf("默认关闭")
	if buf.Len() != 0 {
		t.Fatalf("默认不应输出调试: %s", buf.String())
	}
	debugOn()
	debugf("同步开始：%d", 3)
	if !strings.Contains(buf.String(), "[repo-wiki debug] 同步开始：3") {
		t.Fatalf("调试应带前缀输出: %s", buf.String())
	}
	enableDebug(nil)
}
