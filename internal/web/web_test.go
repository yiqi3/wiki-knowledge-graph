package web

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"repo-wiki/internal/config"
)

const testToken = "test-admin-token-0123456789"

func testConfig(t *testing.T) config.Config {
	t.Helper()
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	cfg.AdminToken = testToken
	return cfg
}

func newTestHandler(t *testing.T, cfg config.Config) http.Handler {
	t.Helper()
	h, err := NewHandler(cfg)
	if err != nil {
		t.Fatalf("NewHandler 失败: %v", err)
	}
	return h
}

func newGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n// 示例入口\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func doReq(h http.Handler, method, path string, body []byte, headers map[string]string, cookie *http.Cookie) *httptest.ResponseRecorder {
	var r *http.Request
	if body != nil {
		r = httptest.NewRequest(method, path, bytes.NewReader(body))
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func csrfHeaders() map[string]string {
	return map[string]string{"Content-Type": "application/json", "X-Requested-With": csrfValue}
}

func login(t *testing.T, h http.Handler, token string) *http.Cookie {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"token": token})
	w := doReq(h, http.MethodPost, "/admin/login", body, csrfHeaders(), nil)
	if w.Code != http.StatusOK {
		t.Fatalf("登录应成功，状态 %d 响应 %s", w.Code, w.Body.String())
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookie {
			return c
		}
	}
	t.Fatal("登录响应缺少会话 Cookie")
	return nil
}

func decodeJSON(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是合法 JSON: %s (%v)", w.Body.String(), err)
	}
	return out
}

func addProject(t *testing.T, h http.Handler, cookie *http.Cookie, repo string) (string, map[string]any) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"path": repo})
	w := doReq(h, http.MethodPost, "/admin/api/projects", body, csrfHeaders(), cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("添加项目失败，状态 %d 响应 %s", w.Code, w.Body.String())
	}
	out := decodeJSON(t, w)
	proj, _ := out["project"].(map[string]any)
	id, _ := proj["project_id"].(string)
	if id == "" {
		t.Fatalf("添加项目缺少 project_id: %s", w.Body.String())
	}
	return id, proj
}

func readAll(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	b, err := io.ReadAll(w.Result().Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
