package context

import (
	"regexp"
	"slices"
	"strings"

	"repo-wiki/internal/model"
)

var packageEntry = regexp.MustCompile(`包级函数|包.{0,16}入口|(?i:package[- ]level function)`)
var combinedIntent = regexp.MustCompile(`(?:声明|定义|实现).{0,5}(?:调用|使用|引用)|(?:调用|使用|引用).{0,5}(?:声明|定义|实现)`)
var changesAcrossFiles = regexp.MustCompile(`影响|涉及|核对|复查|检查|引用|使用|分布|传递|调用位置|哪些.{0,10}(?:文件|代码)|(?i:\b(?:usages?|references?|referenced|uses?|used|impact)\b)`)
var declarationIntent = regexp.MustCompile(`定义|声明|实现|入口|(?i:\b(?:defines?|declares?|implements?|defined|declared|implemented|definitions?)\b)`)
var locateName = regexp.MustCompile(`各自|分别|找出|在哪|哪里`)
var dottedIdentifiers = regexp.MustCompile(identifiers.String() + `(?:\.` + identifiers.String() + `)*`)
var englishSelectorLocation = regexp.MustCompile(`(?i)^\s*where\s+(?:is|are)\s+\w+(?:\.\w+){1,2}\s*\??\s*$`)
var testIntent = regexp.MustCompile(`测试|(?i:\btests?\b|_test\.go)`)
var excludesTests = regexp.MustCompile(`非测试|(?:不含|排除|忽略|不要|不包括|除了?)测试|(?i:\b(?:outside|exclud(?:e|ing)|except|without|non)[ -](?:the )?tests?\b)`)

func wantsTests(query string) bool {
	return testIntent.MatchString(query) && !excludesTests.MatchString(query)
}

// 限定名只约束声明定位。引用可能使用别名，不能从调用者的变量名推断接收者类型。
func declarationIDs(query string) []string {
	if !strings.Contains(query, ".") || strings.ContainsAny(query, "/\\") {
		return nil
	}
	// 方法本身可能就叫 Use 或 Impact，识别问题意图时只检查限定名之外的文字。
	intent := dottedIdentifiers.ReplaceAllStringFunc(query, func(word string) string {
		if strings.Contains(word, ".") {
			return "_"
		}
		return word
	})
	explicit := declarationIntent.MatchString(intent)
	if !explicit && !locateName.MatchString(intent) && !englishSelectorLocation.MatchString(query) || wantsUses(intent) {
		return nil
	}
	ids := dottedIdentifiers.FindAllString(query, maxKeywords)
	for _, id := range ids {
		i := strings.LastIndexByte(id, '.')
		if i >= 0 && !strings.HasSuffix(id, ".go") && (explicit || id[i+1] >= 'A' && id[i+1] <= 'Z') {
			return ids
		}
	}
	return nil
}

func wantsUses(query string) bool {
	return combinedIntent.MatchString(query) || changesAcrossFiles.MatchString(query) && !specificLocation(query)
}

type goNameStore interface {
	SearchGoNames(names []string) (map[string][]model.DocHit, error)
}

// 中文问句里的源码名字仍按原始大小写匹配。定位任务只取声明，影响分析同时保留使用点。
func (e *Engine) namedSources(query string, ids []string, uses bool, resp *Response) ([]model.DocHit, error) {
	s, ok := e.store.(goNameStore)
	if !ok || len(ids) == 0 {
		return nil, nil
	}
	names := queryNames(query, ids)
	if len(names) == 0 {
		return nil, nil
	}
	groups, err := s.SearchGoNames(names)
	if err != nil {
		return nil, err
	}
	if uses {
		// 配置键按 YAML 风格命名，源码字段常是驼峰；只在查使用点时合并别名，声明仍按原键匹配标签。
		aliases := map[string]string{}
		var aliasNames []string
		for _, name := range names {
			if alias := camelAlias(name); alias != "" {
				aliases[name] = alias
				aliasNames = append(aliasNames, alias)
			}
		}
		if len(aliasNames) > 0 {
			more, err := s.SearchGoNames(aliasNames)
			if err != nil {
				return nil, err
			}
			for name, alias := range aliases {
				groups[name] = append(groups[name], more[alias]...)
			}
		}
	}
	var out []model.DocHit
	var found, missing []string
	for _, name := range names {
		matches := preferProduction(groups[name], query)
		if !uses {
			matches = preferPlatform(query, declarations(matches))
			if packageEntry.MatchString(query) && slices.ContainsFunc(matches, func(h model.DocHit) bool { return h.PackageFunc }) {
				matches = slices.DeleteFunc(matches, func(h model.DocHit) bool { return !h.PackageFunc })
			}
			if len(names) > 1 {
				prioritizeDistinct(matches)
			}
		}
		if len(matches) == 0 {
			missing = append(missing, name)
			continue
		}
		found = append(found, name)
		out = append(out, matches...)
	}
	missing = keepMissing(missing, found, query)
	// 只有显式并列时才允许按名字拆开作答，避免放松单个查询的附加条件。
	if len(found) == 0 || len(missing) > 0 && !explicitList.MatchString(query) {
		return nil, nil
	}
	resp.Task.RelatedSymbols = found
	for _, name := range missing {
		resp.Gaps.Items = append(resp.Gaps.Items, GapItem{Type: "not_in_kb", Tier: "symbol", Symbol: name, Reason: "symbol_not_matched"})
	}
	if len(missing) > 0 {
		resp.Suggestions = append(resp.Suggestions, "部分标识符在当前范围内没有匹配，请核对大小写、检索范围和索引状态")
	}
	return out, nil
}

// 工具名常写成小写下划线，和 Go 符号一起出现时不能因它不是声明而阻断另一个符号。
func keepMissing(missing, found []string, query string) []string {
	if explicitList.MatchString(query) {
		return missing
	}
	goFound := slices.ContainsFunc(found, func(name string) bool {
		return strings.ContainsAny(name, "ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	})
	if !goFound {
		return missing
	}
	return slices.DeleteFunc(missing, func(name string) bool {
		return strings.HasPrefix(name, "kb_") && name == strings.ToLower(name)
	})
}

// 配置键 snake_case 对应的 Go 字段通常逐段首字母大写。
func camelAlias(name string) string {
	if name == "" || name != strings.ToLower(name) || !strings.Contains(name, "_") {
		return ""
	}
	var b strings.Builder
	for _, part := range strings.Split(name, "_") {
		if part == "" {
			return ""
		}
		b.WriteString(strings.ToUpper(part[:1]))
		b.WriteString(part[1:])
	}
	return b.String()
}

func looksLikeGoSymbol(name string) bool {
	return strings.ContainsAny(name, "ABCDEFGHIJKLMNOPQRSTUVWXYZ_") && !strings.ContainsAny(name, "/\\")
}

func specificLocation(query string) bool {
	return strings.Contains(query, "哪些文件定义") || strings.Contains(query, "哪些文件声明") || strings.Contains(query, "分别") || strings.Contains(query, "各在") || strings.Contains(query, "各自") || strings.Contains(query, "的定义") || strings.Contains(query, "哪里实现")
}

func queryNames(query string, ids []string) []string {
	var names []string
	seen := map[string]bool{}
	for i, name := range ids {
		if seen[name] || len(name) < 2 {
			continue
		}
		if i+1 < len(ids) && strings.Contains(query, name+"."+ids[i+1]) {
			continue
		}
		switch strings.ToLower(name) {
		case "windows", "linux", "macos", "golang", "go", "where", "is", "are", "the", "and", "or", "in", "of", "which", "files", "file", "find", "for",
			"implements", "implement", "implemented", "defines", "define", "defined", "declares", "declare", "declared", "definition", "definitions",
			"reference", "references", "referenced", "usage", "usages", "used", "uses", "use", "impact", "test", "tests", "outside", "excluding", "except", "without", "non", "different", "builds",
			"who", "calls", "call", "called", "caller", "callers", "what", "how", "why", "when", "does", "do", "did", "record", "web":
			continue
		}
		// 技术缩写常用来描述一组概念。带下划线的常量或单独点名的缩写仍按大小写查找。
		if strings.ToUpper(name) == name && !strings.ContainsAny(name, "_.") && (orderedTopics.MatchString(query) || qualifiesLongName(name, ids, query)) {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	return names
}

// 多个名字一起定位时，先给每个名字最有依据的声明留出排序空间。并列候选仍保留。
func prioritizeDistinct(hits []model.DocHit) {
	best := 0.0
	for _, h := range hits {
		best = max(best, h.Score)
	}
	for i := range hits {
		if hits[i].Score < best {
			hits[i].Score = 0
		}
	}
}

// 问句中缩写既可能是术语，也可能是并列的类型名。后者需要保留两个声明。
func qualifiesLongName(acronym string, ids []string, query string) bool {
	if explicitList.MatchString(query) {
		return false
	}
	for _, id := range ids {
		if id != acronym && strings.Contains(id, acronym) {
			return true
		}
	}
	return false
}

var explicitList = regexp.MustCompile(`和|与|及|、|,|，|(?i:\band\b)`)
