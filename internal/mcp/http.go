// http 提供带鉴权与请求大小限制的 Streamable HTTP MCP 入口。
package mcp

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"repo-wiki/internal/config"
)

// NewHTTPHandler 创建带鉴权与限制的 Streamable HTTP 处理器；未配置凭据时拒绝启动。
func NewHTTPHandler(cfg config.Config) (http.Handler, error) {
	token := strings.TrimSpace(cfg.AuthToken)
	if token == "" {
		return nil, errNoToken
	}
	srv, err := NewServer(Deps{Config: cfg, HTTPMode: true})
	if err != nil {
		return nil, err
	}
	mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, nil)
	limit := cfg.MaxRequestBytes
	if limit <= 0 {
		limit = 1 << 20
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, token) {
			writeJSONError(w, http.StatusUnauthorized, "未授权：需要有效的访问凭据")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		mcpHandler.ServeHTTP(w, r)
	}), nil
}

func authorized(r *http.Request, token string) bool {
	got := strings.TrimSpace(r.Header.Get("X-API-Token"))
	if got == "" {
		auth := strings.TrimSpace(r.Header.Get("Authorization"))
		if len(auth) >= 7 && strings.EqualFold(auth[:7], "Bearer ") {
			got = strings.TrimSpace(auth[7:])
		}
	}
	if got == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(token)) == 1
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
