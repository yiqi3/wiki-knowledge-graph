package quality

import (
	"regexp"
	"strings"
)

func (e evidenceView) checkIO(claim string) []string {
	var reasons []string
	for _, clause := range clauses(claim) {
		if loc := ioReturnRE.FindString(clause); loc != "" {
			reasons = append(reasons, e.checkReturn(clause, loc)...)
		}
		if loc := ioParamRE.FindString(clause); loc != "" {
			if strings.Contains(clause, "不接收") || strings.Contains(clause, "无参数") || strings.Contains(clause, "没有参数") {
				loc = clause
			}
			reasons = append(reasons, e.checkParam(loc)...)
		} else if strings.Contains(clause, "不接收") || strings.Contains(clause, "无参数") || strings.Contains(clause, "没有参数") {
			reasons = append(reasons, e.checkParam(clause)...)
		}
		if strings.Contains(clause, "返回") {
			reasons = append(reasons, e.checkReturnTypes(clause)...)
		}
	}
	return reasons
}

func (e evidenceView) checkReturn(clause, segment string) []string {
	negated := strings.Contains(segment, "不返回") || strings.Contains(segment, "不会返回")
	switch {
	case strings.Contains(segment, "空切片"):
		if strings.Contains(e.code, "return nil") && !strings.Contains(e.code, "make([]") && !strings.Contains(e.code, "[]byte{}") {
			return []string{"声明返回空切片，证据只返回 nil"}
		}
	case strings.Contains(segment, "空字符串"):
		if !strings.Contains(e.code, `return ""`) && !strings.Contains(e.code, "strings.Builder") {
			return []string{"声明返回空字符串，证据无对应返回"}
		}
	case strings.Contains(segment, "错误") || strings.Contains(segment, "err"):
		if negated {
			if e.hasErrorReturn() {
				return []string{"声明不返回错误，证据存在错误返回"}
			}
			return nil
		}
		if !e.hasErrorReturn() {
			return []string{"声明返回错误，证据无错误返回路径"}
		}
	case strings.Contains(segment, "nil"):
		if !strings.Contains(e.code, "return nil") {
			return []string{"声明返回 nil，证据无 return nil"}
		}
	case strings.Contains(segment, "true") || strings.Contains(segment, "false"):
		want := "true"
		if strings.Contains(segment, "false") {
			want = "false"
		}
		if !strings.Contains(e.code, "return "+want) {
			return []string{"声明返回 " + want + "，证据无对应返回"}
		}
	}
	for _, tok := range identRE.FindAllString(segment, -1) {
		if commonWords[tok] || len(tok) == 1 {
			continue
		}
		if strings.Contains(segment, "返回") && strings.Contains(e.code, "return") && !e.returnHas(tok) {
			return []string{"声明的返回值 " + tok + " 未出现在返回语句"}
		}
	}
	return nil
}

func (e evidenceView) returnHas(tok string) bool {
	for _, line := range strings.Split(e.code, "\n") {
		if strings.Contains(line, "return") && strings.Contains(line, tok) {
			return true
		}
	}
	return false
}

// 声明只给出单一返回类型时，证据签名必须包含该类型，避免把切片返回说成整数。
func (e evidenceView) checkReturnTypes(clause string) []string {
	if strings.Contains(clause, "错误") {
		return nil
	}
	for _, pair := range [][2]string{{"字符串切片", "[]string"}, {"字节切片", "[]byte"}, {"整数", "int"}, {"字符串", "string"}, {"布尔", "bool"}} {
		if strings.Contains(clause, pair[0]) && !strings.Contains(e.code, pair[1]) {
			return []string{"声明返回类型 " + pair[0] + " 与证据签名不符"}
		}
	}
	return nil
}

func (e evidenceView) hasErrorReturn() bool {
	if strings.Contains(e.code, "return err") || strings.Contains(e.code, "return nil, err") || strings.Contains(e.code, "errors.New") || strings.Contains(e.code, "fmt.Errorf") {
		return true
	}
	return strings.Contains(e.code, "error") && strings.Contains(e.code, "return")
}

var noParamRE = regexp.MustCompile(`func\s+(?:\([^)]*\)\s*)?\w+\s*\(\s*\)`)

func (e evidenceView) checkParam(segment string) []string {
	if strings.Contains(segment, "不接收") || strings.Contains(segment, "无参数") || strings.Contains(segment, "没有参数") {
		if !noParamRE.MatchString(e.code) {
			return []string{"声明无参数，证据函数有参数"}
		}
		return nil
	}
	for _, pair := range [][2]string{{"字符串", "string"}, {"字节切片", "[]byte"}, {"整数", "int"}, {"布尔", "bool"}, {"上下文", "context"}} {
		if strings.Contains(segment, pair[0]) && !strings.Contains(e.code, pair[1]) {
			return []string{"声明参数类型 " + pair[0] + " 与证据签名不符"}
		}
	}
	return nil
}
