// auth 提供内存会话、登录退出与 CSRF 校验。
package web

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"mime"
	"net/http"
	"strings"
	"sync"
	"time"
)

const sessionTTL = 12 * time.Hour

type sessionStore struct {
	mu       sync.Mutex
	sessions map[string]time.Time
}

func newSessionStore() *sessionStore {
	return &sessionStore{sessions: make(map[string]time.Time)}
}

func (st *sessionStore) create() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	id := hex.EncodeToString(buf)
	st.mu.Lock()
	defer st.mu.Unlock()
	now := time.Now()
	for k, exp := range st.sessions {
		if now.After(exp) {
			delete(st.sessions, k)
		}
	}
	st.sessions[id] = now.Add(sessionTTL)
	return id, nil
}

func (st *sessionStore) valid(id string) bool {
	if id == "" {
		return false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	exp, ok := st.sessions[id]
	if !ok {
		return false
	}
	if time.Now().After(exp) {
		delete(st.sessions, id)
		return false
	}
	return true
}

func (st *sessionStore) remove(id string) {
	if id == "" {
		return
	}
	st.mu.Lock()
	delete(st.sessions, id)
	st.mu.Unlock()
}

func (s *server) currentSession(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	if !s.sessions.valid(cookie.Value) {
		return ""
	}
	return cookie.Value
}

func validCSRF(r *http.Request) bool {
	if !strings.EqualFold(strings.TrimSpace(r.Header.Get(csrfHeader)), csrfValue) {
		return false
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mediaType == "application/json"
}

func isStateChanging(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func (s *server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.methodNotAllowed(w)
		return
	}
	if !validCSRF(r) {
		writeJSONError(w, http.StatusForbidden, "缺少必要的请求头，已拒绝请求")
		return
	}
	var in struct {
		Token string `json:"token"`
	}
	if status, msg := decodeBody(r, &in); status != 0 {
		writeJSONError(w, status, msg)
		return
	}
	given := strings.TrimSpace(in.Token)
	// 先做摘要再定长比较，避免长度差异影响常量时间比较。
	want := sha256.Sum256([]byte(s.adminToken))
	got := sha256.Sum256([]byte(given))
	if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
		writeJSONError(w, http.StatusUnauthorized, "管理令牌不正确")
		return
	}
	id, err := s.sessions.create()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "创建会话失败")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: id, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, MaxAge: int(sessionTTL.Seconds()),
		Secure: r.TLS != nil,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.methodNotAllowed(w)
		return
	}
	if !validCSRF(r) {
		writeJSONError(w, http.StatusForbidden, "缺少必要的请求头，已拒绝请求")
		return
	}
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		s.sessions.remove(cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, MaxAge: -1})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
