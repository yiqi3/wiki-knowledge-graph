// Package web 提供 Repo Wiki 管理页面与管理 API。路由：GET / 重定向到 /admin；GET /admin 显示登录页或管理页；
// POST /admin/login、/admin/logout；GET|POST /admin/api/projects；POST /admin/api/projects/{id}/scan|rebuild；
// GET /admin/api/projects/{id}/knowledge?q=&kind=、/admin/api/projects/{id}/search?q=。
package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"

	"repo-wiki/internal/config"
)

const (
	sessionCookie    = "rw_admin_session"
	csrfHeader       = "X-Requested-With"
	csrfValue        = "repo-wiki-admin"
	maxBodyBytes     = 256 << 10
	maxKnowledgePage = 100
	maxBodyRunes     = 4000
	cspPolicy        = "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"
)

type server struct {
	cfg        config.Config
	dataDir    string
	adminToken string
	sessions   *sessionStore
	tasks      *taskTracker
}

// NewHandler 返回管理页面与 API 的统一处理器；管理令牌为空时拒绝创建。
func NewHandler(cfg config.Config) (http.Handler, error) {
	token := strings.TrimSpace(cfg.AdminToken)
	if token == "" {
		return nil, errors.New("管理令牌不能为空，请配置 admin_token")
	}
	if strings.TrimSpace(cfg.DataDir) == "" {
		return nil, errors.New("数据目录不能为空，请配置 data_dir")
	}
	dataDir, err := filepath.Abs(cfg.DataDir)
	if err != nil {
		return nil, errors.New("数据目录不合法")
	}
	return &server{cfg: cfg, dataDir: dataDir, adminToken: token, sessions: newSessionStore(), tasks: newTaskTracker()}, nil
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", cspPolicy)
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	path := r.URL.Path
	switch {
	case path == "/":
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			s.methodNotAllowed(w)
			return
		}
		http.Redirect(w, r, "/admin", http.StatusFound)
	case path == "/admin" || path == "/admin/":
		s.handleAdminPage(w, r)
	case path == "/admin/login":
		s.handleLogin(w, r)
	case path == "/admin/logout":
		s.handleLogout(w, r)
	case strings.HasPrefix(path, "/admin/api/"):
		s.handleAPI(w, r)
	default:
		http.Error(w, "页面不存在", http.StatusNotFound)
	}
}

func (s *server) handleAdminPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		s.methodNotAllowed(w)
		return
	}
	if s.currentSession(r) == "" {
		writeHTML(w, http.StatusOK, loginPage)
		return
	}
	writeHTML(w, http.StatusOK, adminPage)
}

func (s *server) handleAPI(w http.ResponseWriter, r *http.Request) {
	if s.currentSession(r) == "" {
		writeJSONError(w, http.StatusUnauthorized, "未登录或会话已失效")
		return
	}
	if isStateChanging(r.Method) && !validCSRF(r) {
		writeJSONError(w, http.StatusForbidden, "缺少必要的请求头，已拒绝请求")
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/admin/api/"), "/"), "/")
	if len(parts) == 1 && parts[0] == "projects" {
		switch r.Method {
		case http.MethodGet:
			s.handleListProjects(w, r)
		case http.MethodPost:
			s.handleAddProject(w, r)
		default:
			s.methodNotAllowed(w)
		}
		return
	}
	if len(parts) == 3 && parts[0] == "projects" && parts[1] != "" {
		id, action := parts[1], parts[2]
		switch action {
		case "scan":
			if r.Method != http.MethodPost {
				s.methodNotAllowed(w)
				return
			}
			s.handleScan(w, r, id)
		case "rebuild":
			if r.Method != http.MethodPost {
				s.methodNotAllowed(w)
				return
			}
			s.handleRebuild(w, r, id)
		case "knowledge":
			if r.Method != http.MethodGet {
				s.methodNotAllowed(w)
				return
			}
			s.handleKnowledge(w, r, id)
		case "search":
			if r.Method != http.MethodGet {
				s.methodNotAllowed(w)
				return
			}
			s.handleSearch(w, r, id)
		default:
			writeJSONError(w, http.StatusNotFound, "接口不存在")
		}
		return
	}
	writeJSONError(w, http.StatusNotFound, "接口不存在")
}

func (s *server) methodNotAllowed(w http.ResponseWriter) {
	writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
}

func decodeBody(r *http.Request, dst any) (int, string) {
	if r.Body == nil {
		return http.StatusBadRequest, "请求内容格式不正确"
	}
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return http.StatusRequestEntityTooLarge, "请求内容过大"
		}
		return http.StatusBadRequest, "请求内容格式不正确"
	}
	return 0, ""
}

func writeHTML(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "响应生成失败")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	data, _ := json.Marshal(map[string]string{"error": msg})
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

// publicError 对外收敛错误：任何带路径分隔符或数据目录的消息一律替换为通用中文提示。
func (s *server) publicError(err error) string {
	if err == nil {
		return "操作失败"
	}
	msg := strings.TrimSpace(strings.ReplaceAll(err.Error(), "\n", " "))
	if msg == "" || strings.ContainsAny(msg, "/\\") || strings.Contains(msg, s.dataDir) {
		return "操作失败，请检查仓库与数据目录状态后重试"
	}
	return msg
}
