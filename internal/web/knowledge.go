// knowledge 实现知识列表、筛选与全文搜索接口。
package web

import (
	"net/http"
	"strings"
)

func (s *server) handleKnowledge(w http.ResponseWriter, r *http.Request, projectID string) {
	_, store, err := s.openProject(projectID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, s.publicError(err))
		return
	}
	defer store.Close()
	docs, err := store.ListDocs()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "读取知识列表失败")
		return
	}
	metas, err := store.ListDocMetas()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "读取知识状态失败")
		return
	}
	statusByKey := make(map[string]string, len(metas))
	for _, m := range metas {
		statusByKey[m.Key] = m.Status
	}
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	kindFilter := strings.TrimSpace(r.URL.Query().Get("kind"))
	items := make([]knowledgeItem, 0, len(docs))
	for _, d := range docs {
		if kindFilter != "" && d.Kind != kindFilter {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(d.Title+" "+d.Path+" "+d.Body), q) {
			continue
		}
		body := d.Body
		if runes := []rune(body); len(runes) > maxBodyRunes {
			body = string(runes[:maxBodyRunes]) + "…"
		}
		items = append(items, knowledgeItem{Key: d.Key, Kind: d.Kind, Path: d.Path, Title: d.Title, Status: statusByKey[d.Key], Body: body})
	}
	total := len(items)
	if len(items) > maxKnowledgePage {
		items = items[:maxKnowledgePage]
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (s *server) handleSearch(w http.ResponseWriter, r *http.Request, projectID string) {
	_, store, err := s.openProject(projectID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, s.publicError(err))
		return
	}
	defer store.Close()
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSONError(w, http.StatusBadRequest, "请输入搜索关键字")
		return
	}
	hits, err := store.SearchDocs(strings.Fields(q), 20)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, s.publicError(err))
		return
	}
	items := make([]knowledgeItem, 0, len(hits))
	for _, h := range hits {
		items = append(items, knowledgeItem{Key: h.Key, Kind: h.Kind, Path: h.Path, Title: h.Title, Status: h.Status, Body: h.Snippet})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}
