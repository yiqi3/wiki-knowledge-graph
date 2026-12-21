package context

import (
	"context"
	"path"
	"regexp"
	"sort"
	"strings"

	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
)

// 界面类问句常带评价词和泛词，严格 AND 几乎必然查空；只对明确的界面意图启用 OR 回退。
var uiIntent = regexp.MustCompile(`页面|界面|样式|布局|按钮|菜单|卡片|颜色|字体|输入框|弹窗|表格|图标|导航|侧栏|主题|图表|分页|筛选|展示|显示|列表|好看|难看|太乱|丑|美观|漂亮|看不清|没反应|前端|首页|控制台|(?i:css|html|\.js\b)`)
var uiNegation = regexp.MustCompile(`不存在|没有这个|没有该|无此|找不到|搜不到|未找到|不提供|未提供|没有提供`)
var uiEvaluation = regexp.MustCompile(`不好看|好看|难看|太乱|太丑|丑|有问题|问题|不对|没反应|看不清|不美观|美观|漂亮|效果不好|改一下|改下|修改|调整|优化|美化|重新设计|弄一下|帮我|帮忙|看一下|看看|怎么改`)
var uiGenericWords = regexp.MustCompile(`页面|界面|样式|布局|前端|显示|展示|整体|整个`)
var uiGlobalIntent = regexp.MustCompile(`整个|整体|全部|全站|网站风格|风格`)

var uiStopChars = map[rune]bool{
	'的': true, '了': true, '是': true, '在': true, '和': true, '与': true, '太': true, '很': true,
	'吗': true, '呢': true, '啊': true, '吧': true, '这': true, '那': true, '哪': true, '个': true,
	'我': true, '你': true, '请': true, '帮': true, '改': true, '想': true, '会': true, '能': true,
	'把': true, '被': true, '有': true, '就': true, '也': true, '都': true, '不': true, '下': true,
	'么': true, '怎': true, '为': true, '去': true,
}

var uiGenericEnglish = map[string]bool{
	"the": true, "a": true, "an": true, "of": true, "to": true, "in": true, "is": true, "are": true,
	"how": true, "where": true, "what": true, "why": true, "who": true, "which": true, "when": true,
	"does": true, "do": true, "did": true, "from": true, "with": true, "and": true, "or": true,
	"for": true, "by": true, "on": true, "this": true, "that": true, "it": true, "we": true, "i": true,
	"css": true, "html": true, "js": true,
}

// requiredUIIDs 提取大小写或下划线形式的标识符；它们必须是候选的硬条件，避免查空后误召回泛词文件。
func requiredUIIDs(query string) []string {
	var out []string
	for _, id := range identifiers.FindAllString(query, maxKeywords) {
		low := strings.ToLower(id)
		if len(id) < 2 || uiGenericEnglish[low] {
			continue
		}
		if !strings.ContainsAny(id, "ABCDEFGHIJKLMNOPQRSTUVWXYZ_") {
			continue
		}
		seen := false
		for _, old := range out {
			if old == low {
				seen = true
				break
			}
		}
		if !seen {
			out = append(out, low)
		}
	}
	return out
}

// uiSearchTerms 清掉评价词与问句外壳，保留对象和部位词，并用界面词表补充英文同义线索。
func uiSearchTerms(query string) []string {
	text := uiEvaluation.ReplaceAllString(query, " ")
	if uiIntent.MatchString(query) {
		text = uiGenericWords.ReplaceAllString(text, " ")
	}
	var out []string
	add := func(t string) {
		if t == "" {
			return
		}
		for _, old := range out {
			if old == t {
				return
			}
		}
		out = append(out, t)
	}
	for _, tok := range retrieval.NormalizeQuery(text) {
		if hasHan(tok) {
			if len([]rune(tok)) != 2 {
				continue
			}
			skip := false
			for _, r := range tok {
				if uiStopChars[r] {
					skip = true
					break
				}
			}
			if skip {
				continue
			}
			add(tok)
			continue
		}
		if len(tok) >= 2 && !uiGenericEnglish[tok] {
			add(tok)
		}
	}
	if uiIntent.MatchString(query) {
		expanded := 0
		for _, pair := range uiLexicon {
			if !strings.Contains(query, pair.zh) {
				continue
			}
			for _, word := range strings.Fields(pair.en) {
				if expanded >= 8 {
					break
				}
				before := len(out)
				add(word)
				if len(out) > before {
					expanded++
				}
			}
		}
	}
	if len(out) > 32 {
		out = out[:32]
	}
	return out
}

func hasHan(s string) bool {
	for _, r := range s {
		if r >= '\u4e00' && r <= '\u9fff' {
			return true
		}
	}
	return false
}

func isFrontendPath(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".html", ".css", ".js", ".vue", ".tsx", ".jsx", ".svelte":
		return true
	}
	return false
}

// relaxedUIHits 在严格匹配失败后按清理后的词逐个检索并合并；返回 nil 表示没有可回退的界面意图。
func (e *Engine) relaxedUIHits(ctx context.Context, query string, ids []string, limit int) ([]model.DocHit, bool, error) {
	if !uiIntent.MatchString(query) {
		return nil, false, nil
	}
	if uiNegation.MatchString(query) {
		return nil, true, nil
	}
	terms := uiSearchTerms(query)
	req := requiredUIIDs(query)
	if len(req) > 0 {
		kept := terms[:0]
		for _, term := range terms {
			inside := false
			for _, id := range req {
				if term == id || strings.Contains(id, term) {
					inside = true
					break
				}
			}
			if !inside {
				kept = append(kept, term)
			}
		}
		terms = kept
	}
	if len(terms) == 0 {
		return nil, true, nil
	}
	// 泛词在 BM25 下排名靠后，窗口太小会把主题样式文件挤出候选；存储层上限 100。
	perTerm := min(max(limit*6, 60), 100)
	type candidate struct {
		hit     model.DocHit
		matches int
		sum     float64
	}
	byKey := map[string]*candidate{}
	for _, term := range terms {
		if err := ctx.Err(); err != nil {
			return nil, true, err
		}
		tokens := append([]string{term}, req...)
		hits, err := e.store.SearchDocs(tokens, perTerm)
		if err != nil {
			return nil, true, err
		}
		for _, hit := range hits {
			c := byKey[hit.Key]
			if c == nil {
				c = &candidate{hit: hit}
				byKey[hit.Key] = c
			}
			c.matches++
			c.sum += hit.Score
		}
	}
	if len(byKey) == 0 {
		return nil, true, nil
	}
	var hits []model.DocHit
	for _, c := range byKey {
		hit := c.hit
		score := c.sum
		if isFrontendPath(hit.Path) {
			score *= 2.5
		}
		lower := strings.ToLower(hit.Path)
		if strings.HasSuffix(lower, ".html") {
			score *= 1.8
			if strings.HasPrefix(lower, "user/") || strings.HasPrefix(lower, "yqapi/") {
				score *= 1.2
			}
		}
		stem := strings.ToLower(path.Base(hit.Path))
		base := strings.TrimSuffix(stem, path.Ext(stem))
		for _, term := range terms {
			if len(term) >= 3 && !hasHan(term) && strings.Contains(stem, term) {
				score *= 1.5
			}
		}
		for _, term := range terms {
			if len(term) >= 3 && !hasHan(term) && term == base {
				score *= 1.8
				break
			}
		}
		if uiGlobalIntent.MatchString(query) {
			for _, key := range []string{"app", "theme", "base", "layout", "global"} {
				if strings.Contains(stem, key) {
					// 用户说整个页面时，全局主题/基础样式文件比零散组件更值得先看。
					score *= 6
					break
				}
			}
		}
		hit.Score = score
		hit.Coverage = float64(c.matches) / float64(len(terms))
		hits = append(hits, hit)
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].Path < hits[j].Path
	})
	return hits, true, nil
}
