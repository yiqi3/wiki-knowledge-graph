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
var locateName = regexp.MustCompile(`(?:定义|声明|实现|入口|各自|分别|找出|在哪|哪里|(?i:\b(?:defines?|declares?|implements?|defined|declared|implemented|definitions?)\b))`)
var testIntent = regexp.MustCompile(`测试|(?i:\btests?\b|_test\.go)`)
var excludesTests = regexp.MustCompile(`非测试|(?:不含|排除|忽略|不要|不包括|除了?)测试|(?i:\b(?:outside|exclud(?:e|ing)|except|without|non)[ -](?:the )?tests?\b)`)

func wantsTests(query string) bool {
	return testIntent.MatchString(query) && !excludesTests.MatchString(query)
}

type goNameStore interface {
	SearchGoNames(names []string) (map[string][]model.DocHit, error)
}

// 中文问句里的源码名字仍按原始大小写匹配。定位任务只取声明，影响分析同时保留使用点。
func (e *Engine) namedSources(query string, ids []string, resp *Response) ([]model.DocHit, error) {
	s, ok := e.store.(goNameStore)
	if !ok || len(ids) == 0 {
		return nil, nil
	}
	uses := combinedIntent.MatchString(query) || changesAcrossFiles.MatchString(query) && !specificLocation(query)
	if !uses && !locateName.MatchString(query) {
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
			"reference", "references", "referenced", "usage", "usages", "used", "uses", "use", "impact", "test", "tests", "outside", "excluding", "except", "without", "non", "different", "builds":
			continue
		}
		// 技术缩写常用来描述一组概念。带下划线的常量或单独点名的缩写仍按大小写查找。
		if strings.ToUpper(name) == name && !strings.Contains(name, "_") && (orderedTopics.MatchString(query) || qualifiesLongName(name, ids, query)) {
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
