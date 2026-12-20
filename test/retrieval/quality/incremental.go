// incrementalChecks 在临时仓库上跑初始、无变化、改、增、删五类增量检查，并单列已知限制。
package quality

import (
	"fmt"
	"os"
	"path/filepath"

	"repo-wiki/internal/incremental"
	"repo-wiki/internal/model"
	"repo-wiki/internal/scanner"
)

// evalIncremental 用独立临时仓库和独立数据目录核对增量索引正确率。
func evalIncremental() (IncrementalResult, error) {
	res := IncrementalResult{Checks: []IncrementalCheck{}, KnownLimitations: []KnownLimitation{}}
	repo, err := NewRepoFromFiles(map[string]string{
		"config/config.go": "package config\n// Port 配置端口默认值。\nfunc Port() int { return 8080 }\n",
		"auth/login.go":    "package auth\n// Login 校验账号密码并创建会话。\nfunc Login() bool { return true }\n",
		"order/price.go":   "package order\n// CalcTotal 计算订单总金额。\nfunc CalcTotal() int { return 0 }\n",
	})
	if err != nil {
		return res, err
	}
	defer os.RemoveAll(repo)
	dataDir, err := os.MkdirTemp("", "rw-eval-data-*")
	if err != nil {
		return res, err
	}
	defer os.RemoveAll(dataDir)
	env, err := openProject(dataDir, repo, "incremental", nil)
	if err != nil {
		return res, err
	}
	defer env.Close()
	files, err := env.Store.ListFiles()
	if err != nil {
		return res, err
	}
	res.Checks = append(res.Checks, checkInitial(len(files) == 3 && hasPaths(files, "config/config.go", "auth/login.go", "order/price.go"), fmt.Sprintf("初始索引 %d 个文件", len(files))))
	res2, err := syncOnce(env, repo)
	if err != nil {
		return res, err
	}
	res.Checks = append(res.Checks, checkUnchanged(res2))
	if err := os.WriteFile(filepath.Join(repo, "config", "config.go"), []byte("package config\n// ListenPort 新的端口配置名。\nfunc ListenPort() int { return 9090 }\n"), 0o600); err != nil {
		return res, err
	}
	res3, err := syncOnce(env, repo)
	if err != nil {
		return res, err
	}
	res.Checks = append(res.Checks, checkChanged(res3, env))
	if err := os.WriteFile(filepath.Join(repo, "order", "discount.go"), []byte("package order\n// Discount 满减折扣规则。\nfunc Discount() int { return 20 }\n"), 0o600); err != nil {
		return res, err
	}
	res4, err := syncOnce(env, repo)
	if err != nil {
		return res, err
	}
	res.Checks = append(res.Checks, checkAdded(res4, env))
	if err := os.Remove(filepath.Join(repo, "order", "price.go")); err != nil {
		return res, err
	}
	res5, err := syncOnce(env, repo)
	if err != nil {
		return res, err
	}
	res.Checks = append(res.Checks, checkDeleted(res5, env))
	for _, c := range res.Checks {
		if c.Passed {
			res.Passed++
		}
	}
	res.Total = len(res.Checks)
	if res.Total > 0 {
		res.CorrectRate = float64(res.Passed) / float64(res.Total)
	}
	lim, err := checkStaleCallLimit()
	if err != nil {
		return res, err
	}
	res.KnownLimitations = append(res.KnownLimitations, lim)
	return res, nil
}

// syncOnce 重新扫描仓库并执行一次增量同步。
func syncOnce(env *Env, repo string) (incremental.Result, error) {
	files, err := scanner.New(scanner.Options{}).Scan(repo)
	if err != nil {
		return incremental.Result{}, err
	}
	return incremental.Sync(env.Store, repo, files)
}

func hasPaths(files []model.FileEntry, paths ...string) bool {
	set := make(map[string]bool, len(files))
	for _, f := range files {
		set[f.Path] = true
	}
	for _, p := range paths {
		if !set[p] {
			return false
		}
	}
	return true
}

func checkInitial(ok bool, detail string) IncrementalCheck {
	return IncrementalCheck{Name: "initial", Passed: ok, Detail: detail}
}

func checkUnchanged(r incremental.Result) IncrementalCheck {
	ok := r.FilesUnchanged == 3 && r.FilesChanged == 0 && r.FilesAdded == 0 && r.FilesDeleted == 0
	return IncrementalCheck{Name: "unchanged", Passed: ok, Detail: fmt.Sprintf("unchanged=%d changed=%d added=%d deleted=%d", r.FilesUnchanged, r.FilesChanged, r.FilesAdded, r.FilesDeleted)}
}

func checkChanged(r incremental.Result, env *Env) IncrementalCheck {
	paths, err := envPaths(env, "ListenPort 端口配置")
	if err != nil {
		return IncrementalCheck{Name: "changed", Detail: "查询失败: " + err.Error()}
	}
	ok := r.FilesChanged == 1 && r.FilesAdded == 0 && r.FilesDeleted == 0 && len(paths) > 0 && paths[0] == "config/config.go"
	return IncrementalCheck{Name: "changed", Passed: ok, Detail: fmt.Sprintf("changed=%d paths=%v", r.FilesChanged, paths)}
}

func checkAdded(r incremental.Result, env *Env) IncrementalCheck {
	paths, err := envPaths(env, "Discount 满减折扣")
	if err != nil {
		return IncrementalCheck{Name: "added", Detail: "查询失败: " + err.Error()}
	}
	ok := r.FilesAdded == 1 && r.FilesChanged == 0 && r.FilesDeleted == 0 && len(paths) > 0 && paths[0] == "order/discount.go"
	return IncrementalCheck{Name: "added", Passed: ok, Detail: fmt.Sprintf("added=%d paths=%v", r.FilesAdded, paths)}
}

func checkDeleted(r incremental.Result, env *Env) IncrementalCheck {
	paths, err := envPaths(env, "CalcTotal 订单总金额")
	if err != nil {
		return IncrementalCheck{Name: "deleted", Detail: "查询失败: " + err.Error()}
	}
	ok := r.FilesDeleted == 1 && r.FilesChanged == 0 && r.FilesAdded == 0 && !containsPath(paths, "order/price.go")
	return IncrementalCheck{Name: "deleted", Passed: ok, Detail: fmt.Sprintf("deleted=%d paths=%v", r.FilesDeleted, paths)}
}

func envPaths(env *Env, query string) ([]string, error) {
	resp, err := env.Ask(query, false)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(resp.Knowledge))
	for _, k := range resp.Knowledge {
		paths = append(paths, k.Path)
	}
	return paths, nil
}

// checkStaleCallLimit 复现已知限制：未变文件指向被改符号的旧调用边不会重算。
func checkStaleCallLimit() (KnownLimitation, error) {
	lim := KnownLimitation{Name: "未变文件旧调用边未重算"}
	repo, err := NewRepoFromFiles(map[string]string{
		"a.go": "package main\nfunc main() { helper() }\n",
		"b.go": "package main\nfunc helper() {}\n",
	})
	if err != nil {
		return lim, err
	}
	defer os.RemoveAll(repo)
	dataDir, err := os.MkdirTemp("", "rw-eval-data-*")
	if err != nil {
		return lim, err
	}
	defer os.RemoveAll(dataDir)
	env, err := openProject(dataDir, repo, "stale", nil)
	if err != nil {
		return lim, err
	}
	defer env.Close()
	if err := os.WriteFile(filepath.Join(repo, "b.go"), []byte("\npackage main\n\nfunc helper() {}\n"), 0o600); err != nil {
		return lim, err
	}
	if _, err := syncOnce(env, repo); err != nil {
		return lim, err
	}
	edges, err := env.Store.ListGraphEdges()
	if err != nil {
		return lim, err
	}
	nodes, err := env.NodesByID()
	if err != nil {
		return lim, err
	}
	mainToHelper := 0
	for _, e := range edges {
		if e.RelType != "calls" {
			continue
		}
		if nodeName(nodes, e.Src) == "main" && nodeName(nodes, e.Dst) == "helper" {
			mainToHelper++
		}
	}
	lim.Detail = fmt.Sprintf("改 b.go 后 main->helper 调用边数=%d（a.go 未变被跳过，旧边被清理且未重算；全量重建可恢复）", mainToHelper)
	lim.Reproduced = mainToHelper != 1
	return lim, nil
}
