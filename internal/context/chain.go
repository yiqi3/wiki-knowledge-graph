package context

import "repo-wiki/internal/model"

type chainStore interface {
	CalleeFiles([]string, int) ([]model.DocHit, error)
}

// 只扩展一跳且只从本次命中的源码出发，避免通过公共函数带入整张图谱。
func (e *Engine) expandChain(hits []model.DocHit, limit int) ([]model.DocHit, error) {
	g, ok := e.store.(chainStore)
	if !ok {
		return hits, nil
	}
	var files []string
	for _, hit := range hits {
		if hit.Kind == "file" {
			files = append(files, hit.Path)
		}
		if len(files) >= limit {
			break
		}
	}
	if len(files) == 0 {
		return hits, nil
	}
	more, err := g.CalleeFiles(files, limit)
	if err != nil {
		return nil, err
	}
	return append(hits, more...), nil
}
