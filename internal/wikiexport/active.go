package wikiexport

import (
	"fmt"
	"runtime"
	"strings"
)

// 多平台节点仍供检索，当前构建的架构图和汇总只选两端均属于生产代码的边。
func (m *unit) productionCalls() []call {
	active := map[string]bool{}
	for _, f := range m.Files {
		active[f.Path] = f.production()
	}
	var kept []call
	for _, e := range m.Calls {
		if active[e.From.Path] && active[e.To.Path] {
			kept = append(kept, e)
		}
	}
	return kept
}

func (m *unit) buildNotes() string {
	var lines []string
	var tests, excluded, conditional int
	for _, f := range m.Files {
		if f.Test {
			tests++
			continue
		}
		state := "参与"
		if !f.production() {
			excluded++
			state = "排除"
		} else if f.Build.Condition != "" {
			conditional++
		} else {
			continue
		}
		if len(lines) < 10 {
			lines = append(lines, "- "+state+" "+link(f.Path, 0)+" · "+literal(shorten(f.Build.Condition, 96)))
		}
	}
	if tests+excluded+conditional == 0 {
		return ""
	}
	active := len(m.Files) - tests - excluded
	return fmt.Sprintf("### 构建范围\n\n按 %s/%s 与 %s 默认条件分析。生产文件 %d 个，其中 %d 个带生效的构建条件。测试文件 %d 个，另排除 %d 个文件。索引保留其他构建的源码。\n\n%s\n", runtime.GOOS, runtime.GOARCH, runtime.Version(), active, conditional, tests, excluded, strings.Join(lines, "\n"))
}
