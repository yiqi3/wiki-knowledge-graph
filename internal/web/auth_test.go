package web

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestNewHandlerRejectsEmptyAdminToken(t *testing.T) {
	cfg := testConfig(t)
	cfg.AdminToken = ""
	if _, err := NewHandler(cfg); err == nil {
		t.Fatal("管理令牌为空应报错")
	}
	cfg.AdminToken = "   "
	if _, err := NewHandler(cfg); err == nil {
		t.Fatal("空白管理令牌应报错")
	}
}

func TestUnauthenticatedPageAndAPI(t *testing.T) {
	h := newTestHandler(t, testConfig(t))
	w := doReq(h, http.MethodGet, "/admin", nil, nil, nil)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "管理登录") {
		t.Fatalf("未登录应显示登录页: %d", w.Code)
	}
	if strings.Contains(w.Body.String(), testToken) {
		t.Fatal("登录页不能包含管理令牌")
	}
	if loc := doReq(h, http.MethodGet, "/", nil, nil, nil).Header().Get("Location"); loc != "/admin" {
		t.Fatalf("根路径应重定向 /admin，实际 %q", loc)
	}
	for _, probe := range []struct{ method, path string }{{http.MethodGet, "/admin/api/projects"}, {http.MethodPost, "/admin/api/projects"}, {http.MethodPost, "/admin/api/projects/x/scan"}} {
		w := doReq(h, probe.method, probe.path, []byte("{}"), csrfHeaders(), nil)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s 未登录应 401，实际 %d", probe.method, probe.path, w.Code)
		}
		if !strings.Contains(w.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("未登录接口应返回 JSON: %q", w.Header().Get("Content-Type"))
		}
	}
}

func TestLoginWrongTokenAndCSRF(t *testing.T) {
	h := newTestHandler(t, testConfig(t))
	body, _ := json.Marshal(map[string]string{"token": "wrong-token"})
	w := doReq(h, http.MethodPost, "/admin/login", body, csrfHeaders(), nil)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("错误令牌应 401，实际 %d", w.Code)
	}
	if len(w.Result().Cookies()) != 0 {
		t.Fatal("错误令牌不应下发 Cookie")
	}
	valid, _ := json.Marshal(map[string]string{"token": testToken})
	for _, tc := range []struct {
		name    string
		headers map[string]string
	}{
		{"缺 CSRF 头", map[string]string{"Content-Type": "application/json"}},
		{"错误 CSRF 值", map[string]string{"Content-Type": "application/json", "X-Requested-With": "other"}},
		{"非 JSON 类型", map[string]string{"Content-Type": "text/plain", "X-Requested-With": csrfValue}},
	} {
		w := doReq(h, http.MethodPost, "/admin/login", valid, tc.headers, nil)
		if w.Code != http.StatusForbidden {
			t.Fatalf("%s 应 403，实际 %d", tc.name, w.Code)
		}
	}
}

func TestLoginSuccessCookieAndPage(t *testing.T) {
	h := newTestHandler(t, testConfig(t))
	cookie := login(t, h, testToken)
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("会话 Cookie 应 HttpOnly 且 SameSite=Strict: %+v", cookie)
	}
	if len(cookie.Value) < 32 {
		t.Fatalf("会话标识长度不足: %d", len(cookie.Value))
	}
	w := doReq(h, http.MethodGet, "/admin", nil, nil, cookie)
	page := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(page, "新增项目") || !strings.Contains(page, "项目列表") {
		t.Fatal("登录后应显示管理页")
	}
	if strings.Contains(page, testToken) || strings.Contains(page, cookie.Value) {
		t.Fatal("管理页不能包含令牌或会话标识")
	}
	if strings.Contains(page, "http://") || strings.Contains(page, "https://") {
		t.Fatal("管理页不能加载外部资源")
	}
	if w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("X-Frame-Options") != "DENY" || w.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("缺少安全响应头: %v", w.Header())
	}
	// CSRF 头缺失时状态变更接口必须拒绝。
	for _, headers := range []map[string]string{{"Content-Type": "application/json"}, {}} {
		w := doReq(h, http.MethodPost, "/admin/api/projects", []byte(`{"path":"x"}`), headers, cookie)
		if w.Code != http.StatusForbidden {
			t.Fatalf("缺少 CSRF 头应 403，实际 %d", w.Code)
		}
	}
	// 退出后会话失效。
	logout := doReq(h, http.MethodPost, "/admin/logout", []byte("{}"), csrfHeaders(), cookie)
	if logout.Code != http.StatusOK {
		t.Fatalf("退出应成功，实际 %d", logout.Code)
	}
	if w := doReq(h, http.MethodGet, "/admin", nil, nil, cookie); strings.Contains(w.Body.String(), "项目列表") {
		t.Fatal("退出后不应继续显示管理页")
	}
	if w := doReq(h, http.MethodGet, "/admin/api/projects", nil, nil, cookie); w.Code != http.StatusUnauthorized {
		t.Fatalf("退出后 API 应 401，实际 %d", w.Code)
	}
}
