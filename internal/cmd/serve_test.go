// serve_test 覆盖服务入口的首次配置生成、管理页与 MCP 同端口路由及令牌提示。
package cmd

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"repo-wiki/internal/config"
)

func TestPrepareHTTPConfigRequiresPath(t *testing.T) {
	if _, _, err := prepareHTTPConfig(""); err == nil {
		t.Fatal("缺少配置路径必须报错")
	}
}

func TestPrepareHTTPConfigCreatesFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	cfg, created, err := prepareHTTPConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if !created || cfg.AuthToken == "" || cfg.AdminToken == "" {
		t.Fatalf("首次启动应生成配置与两个令牌: created=%v", created)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("配置文件权限应为 0600: %v %v", err, info)
	}
	again, createdAgain, err := prepareHTTPConfig(path)
	if err != nil || createdAgain || again.AuthToken != cfg.AuthToken || again.AdminToken != cfg.AdminToken {
		t.Fatal("再次启动应复用已有令牌")
	}
}

func TestBuildHTTPHandlerRoutes(t *testing.T) {
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	cfg.AuthToken = "test-auth-token"
	cfg.AdminToken = "test-admin-token"
	h, err := buildHTTPHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "管理") {
		t.Fatalf("管理页应可打开: %d", w.Code)
	}
	req = httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{}`))
	req.RemoteAddr = "127.0.0.1:40000"
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("缺 MCP 令牌应 401，实际 %d", w.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusFound || w.Header().Get("Location") != "/admin" {
		t.Fatalf("根路径应跳转管理页: %d %s", w.Code, w.Header().Get("Location"))
	}
	req = httptest.NewRequest(http.MethodGet, "/mcp", nil)
	req.RemoteAddr = "127.0.0.1:40000"
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code == http.StatusOK {
		t.Fatal("无凭据访问 MCP 不应返回 200")
	}
}

func TestAnnounceFirstStart(t *testing.T) {
	var buf bytes.Buffer
	cfg := config.Default()
	cfg.AuthToken = "auth-1"
	cfg.AdminToken = "admin-1"
	announce(&buf, "127.0.0.1:21873", cfg, true)
	out := buf.String()
	for _, want := range []string{"127.0.0.1:21873/admin", "admin_token: admin-1", "auth_token: auth-1", "仅允许本机与局域网", "只在此次启动显示"} {
		if !strings.Contains(out, want) {
			t.Fatalf("首次启动输出缺少 %q: %s", want, out)
		}
	}
	buf.Reset()
	announce(&buf, "127.0.0.1:21873", cfg, false)
	if strings.Contains(buf.String(), "admin-1") || strings.Contains(buf.String(), "auth-1") {
		t.Fatal("后续启动不得重复打印令牌")
	}
}

func TestExistingConfigFillsAdminToken(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	body := "auth_token: keep-me\nhttp_addr: 127.0.0.1:21999\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, created, err := prepareHTTPConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if created || cfg.AuthToken != "keep-me" || cfg.AdminToken == "" {
		t.Fatalf("已有配置应保留 auth_token 并补写 admin_token: %+v", cfg)
	}
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), "admin_token:") {
		t.Fatalf("补写的 admin_token 应写回文件: %v", err)
	}
}
