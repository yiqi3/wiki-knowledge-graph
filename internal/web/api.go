// api 实现管理 API：项目列表/注册/扫描/重建与知识查看。
package web

import (
	"context"
	"net/http"
	"strings"
	"time"

	"repo-wiki/internal/incremental"
	"repo-wiki/internal/scanner"
	"repo-wiki/internal/storage"
)

type projectView struct {
	ProjectID  string `json:"project_id"`
	Name       string `json:"name"`
	Files      int    `json:"files"`
	Docs       int    `json:"docs"`
	TaskStatus string `json:"task_status"`
	CreatedAt  string `json:"created_at,omitempty"`
}

type knowledgeItem struct {
	Key    string `json:"key"`
	Kind   string `json:"kind"`
	Path   string `json:"path"`
	Title  string `json:"title"`
	Status string `json:"status,omitempty"`
	Body   string `json:"body,omitempty"`
}

func (s *server) openProject(projectID string) (storage.Project, *storage.Store, error) {
	p, store, err := storage.OpenWorkspace(s.dataDir, projectID, "")
	if err != nil {
		return storage.Project{}, nil, err
	}
	return p, store, nil
}

func (s *server) projectViewFor(p storage.Project) projectView {
	v := projectView{ProjectID: p.ProjectID, Name: p.Name, TaskStatus: s.tasks.status(p.ProjectID)}
	store, err := storage.OpenProjectStore(s.dataDir, p.ProjectID)
	if err != nil {
		return v
	}
	defer store.Close()
	if files, docs, err := store.IndexCounts(); err == nil {
		v.Files, v.Docs = files, docs
	}
	return v
}

func (s *server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	reg, err := storage.OpenRegistry(s.dataDir)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "打开项目注册表失败")
		return
	}
	defer reg.Close()
	projects, err := reg.ListProjects()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "读取项目列表失败")
		return
	}
	out := make([]projectView, 0, len(projects))
	for _, p := range projects {
		v := s.projectViewFor(p)
		v.CreatedAt = p.CreatedAt
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": out})
}

func (s *server) handleAddProject(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Path string `json:"path"`
	}
	if status, msg := decodeBody(r, &in); status != 0 {
		writeJSONError(w, status, msg)
		return
	}
	root := strings.TrimSpace(in.Path)
	if root == "" {
		writeJSONError(w, http.StatusBadRequest, "请输入服务器上的 Git 仓库路径")
		return
	}
	reg, err := storage.OpenRegistry(s.dataDir)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "打开项目注册表失败")
		return
	}
	defer reg.Close()
	p, err := reg.RegisterWorkspace(root)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, s.publicError(err))
		return
	}
	if err := s.scanProject(r.Context(), p); err != nil {
		writeJSONError(w, http.StatusInternalServerError, s.publicError(err))
		return
	}
	v := s.projectViewFor(p)
	v.CreatedAt = p.CreatedAt
	writeJSON(w, http.StatusOK, map[string]any{"project": v})
}

func (s *server) scanProject(ctx context.Context, p storage.Project) error {
	store, err := storage.OpenProjectStore(s.dataDir, p.ProjectID)
	if err != nil {
		return err
	}
	defer store.Close()
	ctx, cancel := context.WithTimeout(ctx, s.taskTimeout())
	defer cancel()
	done, err := s.tasks.acquire(ctx, p.ProjectID, "scanning")
	if err != nil {
		return err
	}
	defer done()
	store = store.WithContext(ctx)
	previous, err := store.ListFiles()
	if err != nil {
		return err
	}
	entries, _, err := scanner.New(scanner.Options{ExtraIgnoreDirs: s.cfg.Scan.ExtraIgnoreDirs, MaxFileBytes: s.cfg.Scan.MaxFileBytes}).ScanIncremental(ctx, p.RepoRoot, previous)
	if err != nil {
		return err
	}
	_, err = incremental.Sync(store, p.RepoRoot, entries)
	return err
}

func (s *server) rebuildProject(ctx context.Context, p storage.Project) error {
	store, err := storage.OpenProjectStore(s.dataDir, p.ProjectID)
	if err != nil {
		return err
	}
	defer store.Close()
	ctx, cancel := context.WithTimeout(ctx, s.taskTimeout())
	defer cancel()
	done, err := s.tasks.acquire(ctx, p.ProjectID, "rebuilding")
	if err != nil {
		return err
	}
	defer done()
	store = store.WithContext(ctx)
	entries, err := scanner.New(scanner.Options{ExtraIgnoreDirs: s.cfg.Scan.ExtraIgnoreDirs, MaxFileBytes: s.cfg.Scan.MaxFileBytes}).ScanContext(ctx, p.RepoRoot)
	if err != nil {
		return err
	}
	_, err = incremental.Rebuild(store, p.RepoRoot, entries)
	return err
}

func (s *server) handleScan(w http.ResponseWriter, r *http.Request, projectID string) {
	reg, err := storage.OpenRegistry(s.dataDir)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "打开项目注册表失败")
		return
	}
	defer reg.Close()
	p, err := reg.ResolveProject(projectID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, s.publicError(err))
		return
	}
	if err := s.scanProject(r.Context(), p); err != nil {
		writeJSONError(w, http.StatusInternalServerError, s.publicError(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"project": s.projectViewFor(p)})
}

func (s *server) handleRebuild(w http.ResponseWriter, r *http.Request, projectID string) {
	reg, err := storage.OpenRegistry(s.dataDir)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "打开项目注册表失败")
		return
	}
	defer reg.Close()
	p, err := reg.ResolveProject(projectID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, s.publicError(err))
		return
	}
	if err := s.rebuildProject(r.Context(), p); err != nil {
		writeJSONError(w, http.StatusInternalServerError, s.publicError(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"project": s.projectViewFor(p)})
}

func (s *server) taskTimeout() time.Duration {
	if s.cfg.TaskTimeoutSeconds > 0 {
		return time.Duration(s.cfg.TaskTimeoutSeconds) * time.Second
	}
	return 300 * time.Second
}
