// tokens 估算文本 token 数：中文按每字 1 token，ASCII 按 4 字符 1 token。
package context

import "unicode"

// EstimateTokens 是预算计量的统一估算函数，覆盖中英文混合文本。
func EstimateTokens(s string) int {
	if s == "" {
		return 0
	}
	han, ascii := 0, 0
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			han++
		} else {
			ascii++
		}
	}
	return han + (ascii+3)/4
}

// excerpt 截取命中片段并限制长度，不整页塞入上下文。
func excerpt(body string, maxTokens int) (string, int) {
	if maxTokens <= 0 {
		maxTokens = 120
	}
	if EstimateTokens(body) <= maxTokens {
		return body, EstimateTokens(body)
	}
	runes := []rune(body)
	cut := len(runes)
	for cut > 0 && EstimateTokens(string(runes[:cut])) > maxTokens {
		cut = cut * 3 / 4
	}
	if cut < 1 {
		cut = 1
	}
	return string(runes[:cut]) + "…", EstimateTokens(string(runes[:cut])) + 1
}
