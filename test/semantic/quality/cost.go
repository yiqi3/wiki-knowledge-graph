package quality

import (
	"regexp"
	"strings"
)

var costNumberRE = regexp.MustCompile(`[0-9]+\s*(?:毫秒|微秒|纳秒|ms|ns|µs)`)

// 静态片段没有逃逸分析或运行测量，栈堆与零分配结论必须有明确限定或实测证据。
func (e evidenceView) checkMemory(claim string) []string {
	if !memRE.MatchString(claim) {
		return nil
	}
	if uncertainRE.MatchString(claim) {
		return nil
	}
	if strings.Contains(claim, "栈上") || strings.Contains(claim, "堆上") || strings.Contains(claim, "逃逸") {
		if !strings.Contains(e.summary, "逃逸分析结果") && !strings.Contains(e.summary, "不逃逸") && !strings.Contains(e.code, "escape") && !strings.Contains(e.summary, "实测") {
			return []string{"无逃逸分析或测量数据却断言内存位置"}
		}
	}
	if strings.Contains(claim, "零分配") || strings.Contains(claim, "不分配") || strings.Contains(claim, "无需分配") || strings.Contains(claim, "无额外分配") {
		if e.hasAllocation() {
			return []string{"证据代码存在分配操作，不能断言零分配"}
		}
		if !strings.Contains(e.summary, "实测") && !strings.Contains(e.code, "Benchmark") {
			return []string{"无实测数据却断言零分配"}
		}
	}
	if strings.Contains(claim, "复用") {
		if !hasReuseGuard(claim) {
			return []string{"复用结论缺少容量或条件限定"}
		}
	}
	if strings.Contains(claim, "分配") && !strings.Contains(claim, "复用") && !strings.Contains(claim, "不分配") {
		if !e.hasAllocation() {
			return []string{"声明存在分配，证据无分配操作"}
		}
	}
	return nil
}

func hasReuseGuard(s string) bool {
	for _, guard := range []string{"容量", "未超过", "不超过", "取决于", "可能扩容", "不能保证复用", "不保证复用", "条件", "足够"} {
		if strings.Contains(s, guard) {
			return true
		}
	}
	return false
}

func (e evidenceView) hasAllocation() bool {
	return e.hasAny("make(", "new(", "append(", "alloc", "make（")
}

func (e evidenceView) checkPerformance(claim string) []string {
	if !perfRE.MatchString(claim) {
		return nil
	}
	if uncertainRE.MatchString(claim) {
		return nil
	}
	measured := strings.Contains(e.summary, "实测") || strings.Contains(e.summary, "基准") || strings.Contains(e.code, "Benchmark")
	if (strings.Contains(claim, "实测") || strings.Contains(claim, "基准")) && !measured {
		return []string{"声明有实测依据，证据无测量记录"}
	}
	if costNumberRE.MatchString(claim) && !measured {
		return []string{"含具体耗时的声明缺少测量证据"}
	}
	if measured {
		return nil
	}
	return []string{"静态证据不足以支持性能定性或比较"}
}

func (e evidenceView) checkMethod(claim string) []string {
	var reasons []string
	if universalRE.MatchString(claim) && !strings.Contains(e.code, "for ") && !strings.Contains(e.code, "range ") && !strings.Contains(e.summary, "所有") && !strings.Contains(e.summary, "全部") {
		reasons = append(reasons, "单一证据片段被推广为所有调用的统一行为")
	}
	if strings.Contains(claim, "接口") && !strings.Contains(claim, "无法") && !strings.Contains(claim, "可能") && !strings.Contains(e.code, "interface") {
		reasons = append(reasons, "声明接口统一行为，证据只给出具体实现")
	}
	for _, m := range namedMethodRE.FindAllStringSubmatch(e.code, -1) {
		role := strings.TrimSuffix(m[1], "e") + "er"
		if strings.Contains(claim, role) && !strings.Contains(claim, m[2]) && !strings.Contains(e.code, m[2]) {
			reasons = append(reasons, "把具体方法行为写成接口或角色行为")
		}
	}
	return reasons
}
