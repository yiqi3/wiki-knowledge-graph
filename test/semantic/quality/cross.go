package quality

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	modalStrongRE = regexp.MustCompile(`总是|总是会|一定会|必然|所有|全部|始终|绝不`)
	modalWeakRE   = regexp.MustCompile(`可能|不一定|部分|有些|不能保证|不保证|有时|取决于`)
	compareRE     = regexp.MustCompile(`比较|相等|等价|相同|一致|大小关系|排序|是否相符`)
	purposeRE     = regexp.MustCompile(`判断|检测|校验|检查|验证|是否合法|是否有效`)
	qualifiedRE   = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)\.([A-Z][A-Za-z0-9_]*)`)
	orderRE       = regexp.MustCompile(`先([^，。；！？]{1,12})[后再]([^，。；！？]{1,12})`)
)

// checkCrossSection 只比较声明与明确给出的其他章节，不把缺失上下文当作矛盾。
func (e evidenceView) checkCrossSection(claim string, context []Section) []string {
	var reasons []string
	for _, s := range context {
		other := s.Text
		if contradiction(claim, other) {
			reasons = append(reasons, "与第 "+strconv.Itoa(s.Index)+" 节存在矛盾")
		}
	}
	return reasons
}

func contradiction(claim, other string) bool {
	if modalContradiction(claim, other) || negationContradiction(claim, other) || numberContradiction(claim, other) {
		return true
	}
	if changedComparison(other, claim) {
		return true
	}
	return orderContradiction(claim, other)
}

func sharedIdentifiers(a, b string) []string {
	seen := map[string]bool{}
	var out []string
	for _, w := range identRE.FindAllString(b, -1) {
		seen[w] = true
	}
	mark := map[string]bool{}
	for _, w := range identRE.FindAllString(a, -1) {
		if seen[w] && !commonWords[w] && len(w) > 1 && !mark[w] {
			mark[w] = true
			out = append(out, w)
		}
	}
	return out
}

func modalContradiction(claim, other string) bool {
	if !(modalStrongRE.MatchString(claim) && modalWeakRE.MatchString(other)) {
		return false
	}
	return len(sharedIdentifiers(claim, other)) > 0 || sharedHan(claim, other)
}

func negationContradiction(claim, other string) bool {
	if !sharedHan(claim, other) && len(sharedIdentifiers(claim, other)) == 0 {
		return false
	}
	a, b := negationRE.MatchString(claim), negationRE.MatchString(other)
	if a == b {
		return false
	}
	keys := []string{"返回", "错误", "分配", "复用", "检查", "处理", "忽略", "nil", "容量", "panic"}
	for _, k := range keys {
		if strings.Contains(claim, k) && strings.Contains(other, k) {
			return true
		}
	}
	return false
}

func sharedHan(a, b string) bool {
	seen := map[rune]bool{}
	for _, r := range b {
		if r >= 0x4e00 && r <= 0x9fff {
			seen[r] = true
		}
	}
	count := 0
	for _, r := range a {
		if seen[r] {
			count++
		}
	}
	return count >= 4
}

func numberContradiction(claim, other string) bool {
	for _, unit := range []string{"最多", "至少", "次", "个", "行", "字节"} {
		if !strings.Contains(claim, unit) || !strings.Contains(other, unit) {
			continue
		}
		a, okA := numberNear(claim, unit)
		b, okB := numberNear(other, unit)
		if okA && okB && a != b && (len(sharedIdentifiers(claim, other)) > 0 || sharedHan(claim, other)) {
			return true
		}
	}
	return false
}

func numberNear(text, unit string) (int, bool) {
	idx := strings.Index(text, unit)
	if idx < 0 {
		return 0, false
	}
	start := max(0, idx-12)
	part := text[start:idx]
	nums := regexp.MustCompile(`[0-9]+`).FindAllString(part, -1)
	if len(nums) == 0 {
		return 0, false
	}
	n, err := strconv.Atoi(nums[len(nums)-1])
	return n, err == nil
}

// 比较用途不能改写成对单个输入的有效性判断。
func changedComparison(start, conclusion string) bool {
	for _, sentence := range clauses(start) {
		names := qualifiedRE.FindAllString(sentence, -1)
		if len(names) != 1 || !compareRE.MatchString(sentence) {
			continue
		}
		for _, clause := range clauses(conclusion) {
			if containsString(qualifiedRE.FindAllString(clause, -1), names[0]) && purposeRE.MatchString(clause) && !compareRE.MatchString(clause) {
				return true
			}
		}
	}
	return false
}

func containsString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func orderContradiction(claim, other string) bool {
	a := orderRE.FindStringSubmatch(claim)
	b := orderRE.FindStringSubmatch(other)
	if len(a) != 3 || len(b) != 3 {
		return false
	}
	return sharedHan(claim, other) && strings.TrimSpace(a[1]) == strings.TrimSpace(b[2]) && strings.TrimSpace(a[2]) == strings.TrimSpace(b[1])
}
