package context

import (
	"strings"

	"repo-wiki/internal/model"
)

// 中文问句经常以自然语言描述源码中的英文配置字段，同一概念只算一次覆盖。
var technicalNames = map[string]string{
	"端口": "port", "认证": "auth", "令牌": "token", "配置": "config", "密码": "password",
	"超时": "timeout", "缓存": "cache", "目录": "dir", "数据": "data", "地址": "addr",
}

func (e *Engine) termHits(term string, ids []string, limit int) ([]model.DocHit, error) {
	hits, err := e.store.SearchDocs(append([]string{term}, ids...), limit)
	alias := technicalNames[term]
	if err != nil || alias == "" {
		return hits, err
	}
	more, err := e.store.SearchDocs(append([]string{alias}, ids...), limit)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(hits))
	for _, h := range hits {
		seen[h.Key] = true
	}
	for _, h := range more {
		if !seen[h.Key] {
			hits = append(hits, h)
		}
	}
	return hits, nil
}

func qualifiedCalls(hits []model.DocHit, qualified string) []model.DocHit {
	out := hits[:0]
	for _, h := range hits {
		if strings.Contains(h.Snippet, qualified) {
			out = append(out, h)
		}
	}
	return out
}
