package context

import (
	"regexp"
	"strings"

	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
)

var bindingIntent = regexp.MustCompile(`处理器|处理函数|入参|参数|绑定|注册|(?i:\b(?:handler|arguments|parameters|registered)\b)`)
var parameterIntent = regexp.MustCompile(`入参|参数|(?i:\b(?:arguments|parameters)\b)`)
var schemaIntent = regexp.MustCompile(`建表|表结构|表.{0,5}(?:声明|定义|创建)|(?:声明|定义|创建).{0,48}表|(?i:\b(?:create|defines?)\b.{0,48}\btable\b)`)
var tableIntent = regexp.MustCompile(`读写|写入|读取|插入|更新|数据库|(?i:\b(?:SQL|reads?|writes?)\b)`)

var columnIntent = regexp.MustCompile(`字段|列名|(?i:\bcolumn\b)`)
var qualifiedColumn = regexp.MustCompile(`([a-zA-Z_][a-zA-Z_0-9]*)\.([a-zA-Z_][a-zA-Z_0-9]*)`)

func (e *Engine) sourceSites(query string, ids []string, resp *Response) ([]model.DocHit, error) {
	store, ok := e.store.(interface {
		SearchGoSites(retrieval.SiteQuery) ([]model.DocHit, bool, error)
	})
	if !ok || len(ids) == 0 {
		return nil, nil
	}
	q, ok := siteIntent(query, ids)
	if !ok {
		return nil, nil
	}
	hits, complete, err := store.SearchGoSites(q)
	hits = preferProduction(hits, query)
	if err == nil && q.Kind == retrieval.Registration && len(hits) > 0 && !complete {
		resp.Gaps.Items = append(resp.Gaps.Items, GapItem{Type: "not_in_kb", Tier: "symbol", Symbol: q.Name, Reason: "registration_incomplete"})
		resp.Suggestions = append(resp.Suggestions, "仅定位到部分注册信息，请核对检索范围、同名绑定和处理函数声明")
	}
	return hits, err
}

func siteIntent(query string, ids []string) (retrieval.SiteQuery, bool) {
	var names []string
	for _, name := range queryNames(query, ids) {
		switch strings.ToLower(name) {
		case "does", "do", "sql", "table", "column", "handler", "parameters", "arguments", "registered", "read", "reads", "write", "writes", "create":
			continue
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		return retrieval.SiteQuery{}, false
	}
	q := retrieval.SiteQuery{Name: names[0]}
	switch {
	case columnIntent.MatchString(query) && tableIntent.MatchString(query):
		q.Kind = retrieval.ColumnAccess
		if pair := qualifiedColumn.FindStringSubmatch(query); len(names) == 1 && len(pair) == 3 && pair[2] == q.Name {
			q.Table = pair[1]
		} else if len(names) == 2 && strings.Contains(strings.ReplaceAll(query, " ", ""), names[0]+"表") {
			q.Table, q.Name = names[0], names[1]
		} else if len(names) != 1 {
			return retrieval.SiteQuery{}, false
		}
	case len(names) != 1:
		return retrieval.SiteQuery{}, false
	case bindingIntent.MatchString(query):
		q.Kind = retrieval.Registration
		q.WithInput = parameterIntent.MatchString(query)
	case schemaIntent.MatchString(query):
		q.Kind = retrieval.TableSchema
	case tableIntent.MatchString(query):
		q.Kind = retrieval.TableAccess
	default:
		return retrieval.SiteQuery{}, false
	}
	return q, true
}
