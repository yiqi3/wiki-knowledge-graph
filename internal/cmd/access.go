// access 限制 MCP 接口仅接受本机与局域网来源，并处理反向代理转发的真实来源。
package cmd

import (
	"net"
	"net/http"
	"strings"
)

// mcpLANOnly 只放行本机与局域网来源；直连来源为可信代理时才采信 X-Forwarded-For 最右一项。
func mcpLANOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !lanRequest(r) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("{\"error\":\"MCP 接口仅允许本机与局域网访问\"}"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// lanRequest 判断请求来源是否为本机或局域网；公网直连即使伪造转发头也会被拒绝。
func lanRequest(r *http.Request) bool {
	peer, ok := hostIP(r.RemoteAddr)
	if !ok || !isLAN(peer) {
		return false
	}
	values := r.Header.Values("X-Forwarded-For")
	if len(values) > 0 {
		client, ok := rightmostIP(values)
		return ok && isLAN(client)
	}
	// 有的反向代理只设置 X-Real-IP，同样按真实来源判断。
	if real := strings.TrimSpace(r.Header.Get("X-Real-IP")); real != "" {
		ip, ok := parseForwardedIP(real)
		return ok && isLAN(ip)
	}
	return true
}

func hostIP(remoteAddr string) (net.IP, bool) {
	host, _, err := net.SplitHostPort(strings.TrimSpace(remoteAddr))
	if err != nil {
		host = strings.TrimSpace(remoteAddr)
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return nil, false
	}
	return ip, true
}

// rightmostIP 取转发链最右一项：它是离本服务最近的代理实际看到的来源，客户端无法伪造。
func rightmostIP(values []string) (net.IP, bool) {
	parts := strings.Split(strings.Join(values, ","), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		s := strings.TrimSpace(parts[i])
		if s == "" {
			continue
		}
		return parseForwardedIP(s)
	}
	return nil, false
}

func parseForwardedIP(s string) (net.IP, bool) {
	s = strings.TrimSpace(s)
	if ip := net.ParseIP(s); ip != nil {
		return ip, true
	}
	if host, _, err := net.SplitHostPort(s); err == nil {
		if ip := net.ParseIP(host); ip != nil {
			return ip, true
		}
	}
	return nil, false
}

func isLAN(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}
