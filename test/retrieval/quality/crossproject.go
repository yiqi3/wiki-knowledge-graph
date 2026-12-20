// crossproject 构造同名路径与同名符号的两个项目，检查是否出现跨项目错误命中。
package quality

import (
	"fmt"
	"os"
	"strings"
)

// evalCrossProject 同时验证共享数据目录与独立数据目录两种注册方式。
func evalCrossProject() (CrossProjectResult, error) {
	res := CrossProjectResult{SharedProjects: []string{}, SharedDataDirViolations: []string{}, DedicatedChecks: []CrossProjectCheck{}}
	dataDir, err := os.MkdirTemp("", "rw-eval-shared-*")
	if err != nil {
		return res, err
	}
	defer os.RemoveAll(dataDir)
	filesA := crossFiles("AlphaOnly", 1)
	filesB := crossFiles("BetaOnly", 2)
	envA, err := OpenProjectFiles(dataDir, "shared-a", filesA)
	if err != nil {
		return res, err
	}
	defer envA.Close()
	envB, err := OpenProjectFiles(dataDir, "shared-b", filesB)
	if err != nil {
		return res, err
	}
	defer envB.Close()
	res.SharedProjects = []string{"shared-a", "shared-b"}
	for _, c := range []struct {
		env   *Env
		query string
		token string
	}{
		{envA, "BetaOnly 配置", "BetaOnly"},
		{envB, "AlphaOnly 配置", "AlphaOnly"},
	} {
		paths, err := envPaths(c.env, c.query)
		if err != nil {
			return res, err
		}
		for _, p := range paths {
			if !envOwnsToken(c.env, p, c.token) {
				res.SharedDataDirViolations = append(res.SharedDataDirViolations, fmt.Sprintf("%s 查询 %q 返回 %s", c.env.Key, c.query, p))
			}
		}
	}
	for _, c := range []struct {
		env   *Env
		other *Env
		token string
	}{
		{envA, envB, "BetaOnly"},
		{envB, envA, "AlphaOnly"},
	} {
		paths, err := envPaths(c.env, c.token+" 配置")
		if err != nil {
			return res, err
		}
		wrong := 0
		for _, p := range paths {
			if !envOwnsToken(c.env, p, c.token) {
				wrong++
			}
		}
		if wrong > 0 {
			res.DedicatedWrongHits += wrong
		}
		res.DedicatedChecks = append(res.DedicatedChecks, CrossProjectCheck{
			Name: "同名路径下查询对方独有符号", Target: c.env.Key, Query: c.token + " 配置",
			Passed: wrong == 0 && len(paths) == 0, WrongHits: wrong, Observed: fmt.Sprintf("paths=%v", paths),
		})
	}
	for _, c := range []struct {
		env   *Env
		query string
	}{
		{envA, "shared 共享函数"},
		{envB, "shared 共享函数"},
	} {
		paths, err := envPaths(c.env, c.query)
		if err != nil {
			return res, err
		}
		ok := len(paths) > 0
		for _, p := range paths {
			if p != "shared.go" {
				ok = false
			}
		}
		res.DedicatedChecks = append(res.DedicatedChecks, CrossProjectCheck{
			Name: "共享路径项目应命中自己的 shared.go", Target: c.env.Key, Query: c.query,
			Passed: ok, Observed: fmt.Sprintf("paths=%v", paths),
		})
	}
	res.TotalWrongHits = len(res.SharedDataDirViolations) + res.DedicatedWrongHits
	return res, nil
}

// crossFiles 生成带唯一符号与同名共享路径的项目文件集合。
func crossFiles(token string, n int) map[string]string {
	files := map[string]string{
		"config/config.go": fmt.Sprintf("package config\n// %s 仅本项目拥有的配置。\nfunc %s() int { return %d }\n", token, token, n),
		"shared.go":        "package main\n// shared 共享函数占位。\nfunc shared() {}\n",
	}
	for i := 0; i < 8; i++ {
		files[fmt.Sprintf("mod/filler%d.go", i)] = fmt.Sprintf("package mod\n// Filler%d 填充模块。\nfunc Filler%d() int { return %d }\n", i, i, i)
	}
	return files
}

// envOwnsToken 判断返回路径是否为本项目文档且正文含该独有词元。
func envOwnsToken(env *Env, path, token string) bool {
	docs, err := env.DocByPath()
	if err != nil {
		return false
	}
	d, ok := docs[path]
	if !ok {
		return false
	}
	return strings.Contains(d.Body, token) || strings.Contains(d.Title, token)
}
