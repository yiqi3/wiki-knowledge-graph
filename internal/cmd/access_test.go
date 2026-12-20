// access_test 覆盖 MCP 仅本机与局域网可用，以及反向代理转发头的可信判断。
package cmd

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"repo-wiki/internal/config"
)

func testServeConfig(t *testing.T) config.Config {
	t.Helper()
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	cfg.AuthToken = "test-auth-token"
	cfg.AdminToken = "test-admin-token"
	return cfg
}

func TestMCPLANOnly(t *testing.T) {
	cases := []struct {
		name       string
		remote     string
		forwarded  []string
		wantStatus int
		realIP     string
	}{
		{"本机直连", "127.0.0.1:1234", nil, http.StatusNoContent, ""},
		{"局域网直连", "192.168.2.10:1234", nil, http.StatusNoContent, ""},
		{"公网直连", "203.0.113.5:1234", nil, http.StatusForbidden, ""},
		{"本机代理转发局域网", "127.0.0.1:1234", []string{"192.168.2.10"}, http.StatusNoContent, ""},
		{"本机代理转发公网", "127.0.0.1:1234", []string{"203.0.113.5"}, http.StatusForbidden, ""},
		{"本机代理多级转发取最右", "127.0.0.1:1234", []string{"192.168.2.10, 203.0.113.5"}, http.StatusForbidden, ""},
		{"局域网代理转发公网", "192.168.2.2:1234", []string{"203.0.113.5"}, http.StatusForbidden, ""},
		{"公网伪造转发头", "203.0.113.5:1234", []string{"127.0.0.1"}, http.StatusForbidden, ""},
		{"本机代理转发非法值", "127.0.0.1:1234", []string{"not-an-ip"}, http.StatusForbidden, ""},
		{"本机代理仅带真实来源公网", "127.0.0.1:1234", nil, http.StatusForbidden, "203.0.113.5"},
		{"本机代理仅带真实来源局域网", "127.0.0.1:1234", nil, http.StatusNoContent, "192.168.2.10"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := mcpLANOnly(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			}))
			req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
			req.RemoteAddr = tc.remote
			for _, v := range tc.forwarded {
				req.Header.Add("X-Forwarded-For", v)
			}
			if tc.realIP != "" {
				req.Header.Set("X-Real-IP", tc.realIP)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != tc.wantStatus {
				t.Fatalf("状态码应为 %d，实际 %d", tc.wantStatus, w.Code)
			}
		})
	}
}

func TestWebStaysOpenToPublic(t *testing.T) {
	cfg := testServeConfig(t)
	h, err := buildHTTPHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.RemoteAddr = "203.0.113.5:1234"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("公网访问管理页应可打开登录页，实际 %d", w.Code)
	}
	req = httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.RemoteAddr = "203.0.113.5:1234"
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("公网访问 MCP 应 403，实际 %d", w.Code)
	}
}

func TestDisplayAddr(t *testing.T) {
	if got := displayAddr("0.0.0.0:21873"); got != "127.0.0.1:21873" {
		t.Fatalf("通配地址应显示本机地址: %s", got)
	}
	if got := displayAddr("192.168.2.5:21873"); got != "192.168.2.5:21873" {
		t.Fatalf("具体地址应原样显示: %s", got)
	}
}
