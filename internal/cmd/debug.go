// debug 提供 CLI 调试开关：参数 -debug、环境变量 RW_DEBUG 或配置 log_level: debug。
package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"
)

var (
	debugOut    io.Writer
	debugTarget io.Writer
)

// debugRequested 在解析前粗查参数，避免解析失败时丢掉调试输出。
func debugRequested(args []string) bool {
	if v := strings.TrimSpace(os.Getenv("RW_DEBUG")); v != "" && v != "0" && !strings.EqualFold(v, "false") {
		return true
	}
	for _, a := range args {
		if a == "--" {
			return false
		}
		if a == "-debug" || a == "--debug" {
			return true
		}
		if strings.HasPrefix(a, "-debug=") {
			v := strings.TrimPrefix(a, "-debug=")
			return v != "0" && !strings.EqualFold(v, "false")
		}
	}
	return false
}

// enableDebug 记录默认输出目标；传 nil 关闭，避免同进程测试相互影响。
func enableDebug(w io.Writer) {
	debugTarget = w
	debugOut = nil
}

// debugOn 打开调试输出，未设置目标时退回标准错误。
func debugOn() {
	if debugTarget == nil {
		debugTarget = os.Stderr
	}
	debugOut = debugTarget
}

// debugf 仅在调试开启时写一行，不改变默认输出。
func debugf(format string, args ...any) {
	if debugOut == nil {
		return
	}
	fmt.Fprintf(debugOut, "[repo-wiki debug] "+format+"\n", args...)
}
