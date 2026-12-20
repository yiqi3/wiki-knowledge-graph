package web

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestProjectsAddReuseAndList(t *testing.T) {
	h := newTestHandler(t, testConfig(t))
	cookie := login(t, h, testToken)
	repo := newGitRepo(t)
	id, proj := addProject(t, h, cookie, repo)
	if files, _ := proj["files"].(float64); files < 1 {
		t.Fatalf("新增项目后应完成扫描: %v", proj)
	}
	id2, _ := addProject(t, h, cookie, repo)
	if id != id2 {
		t.Fatalf("同一路径重复添加应复用项目: %s != %s", id, id2)
	}
	w := doReq(h, http.MethodGet, "/admin/api/projects", nil, nil, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("列表接口应成功: %d", w.Code)
	}
	out := decodeJSON(t, w)
	list, _ := out["projects"].([]any)
	if len(list) != 1 {
		t.Fatalf("重复添加后应只有一个项目: %s", w.Body.String())
	}
	first, _ := list[0].(map[string]any)
	if first["project_id"] != id || first["name"] == "" || first["task_status"] == "" {
		t.Fatalf("项目列表字段不完整: %v", first)
	}
	// 响应不能泄露服务器绝对路径。
	if strings.Contains(w.Body.String(), repo) || strings.Contains(w.Body.String(), "/") {
		t.Fatalf("列表响应不应包含路径: %s", w.Body.String())
	}
}

func TestAddNonGitRepoRejectsWithoutPath(t *testing.T) {
	h := newTestHandler(t, testConfig(t))
	cookie := login(t, h, testToken)
	root := t.TempDir()
	body, _ := json.Marshal(map[string]string{"path": root})
	w := doReq(h, http.MethodPost, "/admin/api/projects", body, csrfHeaders(), cookie)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("非 Git 目录应被拒绝，实际 %d", w.Code)
	}
	if strings.Contains(w.Body.String(), root) {
		t.Fatalf("错误信息泄露路径: %s", w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "不是 Git 仓库") {
		t.Fatalf("应返回中文可读错误: %s", w.Body.String())
	}
}

func TestScanRebuildAndKnowledge(t *testing.T) {
	h := newTestHandler(t, testConfig(t))
	cookie := login(t, h, testToken)
	repo := newGitRepo(t)
	id, proj := addProject(t, h, cookie, repo)
	if files, _ := proj["files"].(float64); files != 1 {
		t.Fatalf("首次扫描应识别 1 个源码文件: %v", proj)
	}
	w := doReq(h, http.MethodPost, "/admin/api/projects/"+id+"/scan", []byte("{}"), csrfHeaders(), cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("增量扫描应成功: %d %s", w.Code, w.Body.String())
	}
	w = doReq(h, http.MethodPost, "/admin/api/projects/"+id+"/rebuild", []byte("{}"), csrfHeaders(), cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("重建索引应成功: %d %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), repo) {
		t.Fatalf("重建响应泄露路径: %s", w.Body.String())
	}
	w = doReq(h, http.MethodGet, "/admin/api/projects/"+id+"/knowledge", nil, nil, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("知识列表应成功: %d %s", w.Code, w.Body.String())
	}
	out := decodeJSON(t, w)
	items, _ := out["items"].([]any)
	if len(items) == 0 {
		t.Fatalf("知识列表应包含源码文件文档: %s", w.Body.String())
	}
	if total, _ := out["total"].(float64); total < 1 {
		t.Fatalf("total 应大于 0: %v", out)
	}
}

func TestKnowledgeFilterAndSearch(t *testing.T) {
	h := newTestHandler(t, testConfig(t))
	cookie := login(t, h, testToken)
	id, _ := addProject(t, h, cookie, newGitRepo(t))
	w := doReq(h, http.MethodGet, "/admin/api/projects/"+id+"/knowledge?q=main.go&kind=file", nil, nil, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("筛选接口应成功: %d", w.Code)
	}
	out := decodeJSON(t, w)
	if total, _ := out["total"].(float64); total < 1 {
		t.Fatalf("关键字筛选应命中 main.go: %s", w.Body.String())
	}
	w = doReq(h, http.MethodGet, "/admin/api/projects/"+id+"/knowledge?q=不存在关键字", nil, nil, cookie)
	if out := decodeJSON(t, w); out["total"] != float64(0) {
		t.Fatalf("无匹配筛选应为空: %s", w.Body.String())
	}
	w = doReq(h, http.MethodGet, "/admin/api/projects/"+id+"/search?q=main", nil, nil, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("全文搜索应成功: %d %s", w.Code, w.Body.String())
	}
	if out := decodeJSON(t, w); out["total"] != float64(0) && out["total"] == nil {
		t.Fatalf("搜索返回缺少 total: %s", w.Body.String())
	}
	w = doReq(h, http.MethodGet, "/admin/api/projects/"+id+"/search?q=", nil, nil, cookie)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("空搜索应 400，实际 %d", w.Code)
	}
}

func TestUnknownProjectAndBadProjectID(t *testing.T) {
	h := newTestHandler(t, testConfig(t))
	cookie := login(t, h, testToken)
	for _, path := range []string{"/admin/api/projects/00000000-0000-0000-0000-000000000000/knowledge", "/admin/api/projects/../etc/knowledge"} {
		w := doReq(h, http.MethodGet, path, nil, nil, cookie)
		if w.Code != http.StatusNotFound {
			t.Fatalf("%s 应 404，实际 %d", path, w.Code)
		}
		if strings.Contains(w.Body.String(), "/root") || strings.Contains(w.Body.String(), "/tmp") {
			t.Fatalf("错误信息泄露路径: %s", w.Body.String())
		}
	}
	w := doReq(h, http.MethodPost, "/admin/api/projects/00000000-0000-0000-0000-000000000000/scan", []byte("{}"), csrfHeaders(), cookie)
	if w.Code != http.StatusNotFound {
		t.Fatalf("未知项目扫描应 404，实际 %d", w.Code)
	}
}

func TestOversizedBodyRejected(t *testing.T) {
	h := newTestHandler(t, testConfig(t))
	cookie := login(t, h, testToken)
	big := strings.Repeat("a", maxBodyBytes+1024)
	body, _ := json.Marshal(map[string]string{"path": big})
	w := doReq(h, http.MethodPost, "/admin/api/projects", body, csrfHeaders(), cookie)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("超大请求体应 413，实际 %d %s", w.Code, w.Body.String())
	}
}
