package quality

import (
	"regexp"
	"strings"
)

var (
	ioReturnRE  = regexp.MustCompile(`返回[^，。；！？]*`)
	ioParamRE   = regexp.MustCompile(`(?:接收|接受|参数|入参)[^，。；！？]*`)
	errorRE     = regexp.MustCompile(`错误|err|panic|异常|recover|失败`)
	zeroRE      = regexp.MustCompile(`零值|默认值|未初始化|零初始化`)
	boundaryRE  = regexp.MustCompile(`为空|空输入|空切片|为 nil|nil 时|输入 nil|零长度|长度为 ?0|长度 0|超过|大于|小于|负数|越界|上限|下限|不足|非空|边界`)
	uncertainRE = regexp.MustCompile(`无法|未能|不能|不足以|不保证|待验证|未证明|未测量|不代表|是否|不确定|可能|取决于|需验证|有待`)
	universalRE = regexp.MustCompile(`所有|全部|每个|任何|始终|总是|一定|必然`)
	perfRE      = regexp.MustCompile(`高性能|更快|最快|低开销|低依赖|零开销|瓶颈|主要成本|显著降低|提升性能|比[^，。；]{0,20}快|耗时|性能`)
	memRE       = regexp.MustCompile(`分配|栈上|堆上|逃逸|复用|容量|扩容|零分配|不分配`)
	negationRE  = regexp.MustCompile(`不返回|不会返回|不检查|未检查|不处理|未处理|忽略|吞掉|没有检查|不分配|零分配|无需分配|不保证|不能保证|不一定|并非`)
	lenZeroRE   = regexp.MustCompile(`len\([^)]*\)\s*[=!]=\s*0`)
)

func clauses(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("，。；！？、", r) })
}

func (e evidenceView) checkBoundary(claim string) []string {
	if uncertainRE.MatchString(claim) {
		return nil
	}
	var reasons []string
	for _, clause := range clauses(claim) {
		if !boundaryRE.MatchString(clause) {
			continue
		}
		if strings.Contains(clause, "不检查") || strings.Contains(clause, "未检查") || strings.Contains(clause, "不处理") || strings.Contains(clause, "未处理") {
			if e.hasGuard() {
				reasons = append(reasons, "声明未处理边界，证据存在边界检查")
			}
			continue
		}
		if (strings.Contains(clause, "为空") || strings.Contains(clause, "为 nil") || strings.Contains(clause, "nil 时") || strings.Contains(clause, "输入 nil") || strings.Contains(clause, "空输入") || strings.Contains(clause, "空切片")) && !e.hasNilGuard() {
			reasons = append(reasons, "声明处理空输入或 nil，证据无对应检查")
		}
		if strings.Contains(clause, "零长度") || strings.Contains(clause, "长度为 0") || strings.Contains(clause, "长度 0") {
			if !e.hasLengthZero() {
				reasons = append(reasons, "声明零长度分支，证据无 len 判零")
			}
		}
		if strings.Contains(clause, "超过") || strings.Contains(clause, "大于") || strings.Contains(clause, "小于") || strings.Contains(clause, "负数") || strings.Contains(clause, "越界") || strings.Contains(clause, "上限") || strings.Contains(clause, "下限") {
			if !e.hasComparison(clause) {
				reasons = append(reasons, "声明边界比较，证据无对应比较分支")
			}
		}
	}
	return reasons
}

func (e evidenceView) hasNilGuard() bool {
	if strings.Contains(e.code, "== nil") || strings.Contains(e.code, "!= nil") || lenZeroRE.MatchString(e.code) {
		return true
	}
	if strings.Contains(e.code, "== \"\"") || strings.Contains(e.code, "!= \"\"") {
		return true
	}
	return strings.Contains(e.code, "len(") && strings.Contains(e.code, "== 0")
}

func (e evidenceView) hasLengthZero() bool {
	return lenZeroRE.MatchString(e.code)
}

func (e evidenceView) hasGuard() bool {
	return e.hasNilGuard() || strings.Contains(e.code, "<=") || strings.Contains(e.code, ">=") || strings.Contains(e.code, "<") || strings.Contains(e.code, ">")
}

var numberRE = regexp.MustCompile(`[0-9]+`)

func (e evidenceView) hasComparison(clause string) bool {
	if !strings.Contains(e.code, "<") && !strings.Contains(e.code, ">") {
		return false
	}
	for _, m := range numberRE.FindAllString(clause, -1) {
		if strings.Contains(e.code, m) {
			return true
		}
	}
	return strings.Contains(e.code, "max") || strings.Contains(e.code, "min") || strings.Contains(e.code, "< 0") || strings.Contains(e.code, ">= 0")
}

func (e evidenceView) checkZero(claim string) []string {
	if !zeroRE.MatchString(claim) {
		return nil
	}
	if uncertainRE.MatchString(claim) {
		return nil
	}
	if !e.hasAny("零值", "默认", "zero", "var ") && !strings.Contains(e.code, "{}") && !strings.Contains(e.summary, "空字符串") && !strings.Contains(e.summary, "未初始化") && !strings.Contains(e.summary, "零初始化") {
		return []string{"声明零值或默认行为，证据未说明"}
	}
	if strings.Contains(claim, "成功") && e.successReturnsValue() {
		return []string{"成功路径返回变量而非零值"}
	}
	return nil
}

// 成功路径出现 return <变量> 时，不能把该返回值当作零值对象。
func (e evidenceView) successReturnsValue() bool {
	for _, line := range strings.Split(e.code, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "return ") {
			continue
		}
		expr := strings.TrimSuffix(strings.TrimPrefix(line, "return "), ",")
		expr = strings.TrimSpace(strings.TrimSuffix(expr, ", nil"))
		if expr == "" || expr == "nil" || expr == "true" || expr == "false" || strings.Contains(expr, "{}") || strings.Contains(expr, "\"") || strings.Contains(expr, "(") {
			continue
		}
		if identRE.MatchString(expr) {
			return true
		}
	}
	return false
}

func (e evidenceView) checkError(claim string) []string {
	if !errorRE.MatchString(claim) || uncertainRE.MatchString(claim) {
		return nil
	}
	for _, clause := range clauses(claim) {
		if !errorRE.MatchString(clause) {
			continue
		}
		switch {
		case strings.Contains(clause, "忽略") || strings.Contains(clause, "吞掉") || strings.Contains(clause, "不检查") || strings.Contains(clause, "未检查") || strings.Contains(clause, "继续执行"):
			if !strings.Contains(e.code, "_ =") && !strings.Contains(e.code, "_, _ =") {
				return []string{"声明忽略错误，证据无丢弃错误的赋值"}
			}
		case strings.Contains(clause, "recover") || strings.Contains(clause, "恢复"):
			if !strings.Contains(e.code, "recover()") {
				return []string{"声明恢复 panic，证据无 recover"}
			}
		case strings.Contains(clause, "panic") || strings.Contains(clause, "异常"):
			if !strings.Contains(e.code, "panic(") && !strings.Contains(e.code, "recover()") {
				return []string{"声明触发 panic，证据无 panic 调用"}
			}
		case strings.Contains(clause, "不返回错误") || strings.Contains(clause, "不会返回错误"):
			if e.hasErrorReturn() {
				return []string{"声明不返回错误，证据存在错误返回"}
			}
		case strings.Contains(clause, "包装") || strings.Contains(clause, "%w"):
			if !strings.Contains(e.code, "fmt.Errorf") || !strings.Contains(e.code, "%w") {
				return []string{"声明包装错误，证据无 %w 包装"}
			}
		case strings.Contains(clause, "错误"):
			if !e.hasErrorReturn() && !strings.Contains(e.code, "if err != nil") && !strings.Contains(e.code, "errors.Is") {
				return []string{"声明处理或返回错误，证据无错误路径"}
			}
		}
	}
	return nil
}
