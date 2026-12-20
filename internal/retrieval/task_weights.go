package retrieval

import (
	"path"
	"strings"

	"repo-wiki/internal/model"
)

const (
	kindFile   = "file"
	kindSymbol = "symbol"
	kindConfig = "config"
	kindAPI    = "api"
	kindDB     = "db"
	kindTest   = "test"
	kindCard   = "card"
	kindPage   = "page"
	kindMemory = "memory"
)

// canonicalKind 只认统一枚举；未知取值统一按 file 处理，避免漏项造成零分或 panic。
func canonicalKind(kind string) string {
	switch k := strings.ToLower(strings.TrimSpace(kind)); k {
	case kindSymbol, kindConfig, kindAPI, kindDB, kindTest, kindCard, kindPage, kindMemory, kindFile:
		return k
	case "source", "code":
		return kindFile
	default:
		return kindFile
	}
}

func kindLabel(kind string) string {
	switch kind {
	case kindSymbol:
		return "符号"
	case kindConfig:
		return "配置项"
	case kindAPI:
		return "接口"
	case kindDB:
		return "数据表"
	case kindTest:
		return "测试"
	case kindCard:
		return "知识卡片"
	case kindPage:
		return "知识页面"
	case kindMemory:
		return "长期记忆"
	default:
		return "文件"
	}
}

// isExactKind 标记可被精确点名的代码对象，对应排序维度的「精确命中」信号。
func isExactKind(kind string) bool {
	switch kind {
	case kindSymbol, kindConfig, kindAPI, kindDB:
		return true
	}
	return false
}

// kindAuthority 是来源可信度信号：源码对象高于知识卡片与长期记忆。
var kindAuthority = map[string]float64{
	kindFile: 1.0, kindSymbol: 1.0, kindConfig: 1.0, kindAPI: 1.0, kindDB: 1.0,
	kindCard: 0.9, kindPage: 0.9, kindMemory: 0.85, kindTest: 0.9,
}

// taskKindFactors 是各任务类型对知识对象 kind 的加权；未列出的任务类型一律均权。
var taskKindFactors = map[model.TaskType]map[string]float64{
	model.TaskConfigChange: {
		kindConfig: 1.50, kindAPI: 0.95, kindSymbol: 1.05, kindFile: 0.90,
		kindTest: 0.85, kindCard: 0.95, kindPage: 0.95, kindMemory: 0.85, kindDB: 0.85,
	},
	model.TaskBugFix: {
		kindSymbol: 1.40, kindFile: 1.15, kindTest: 1.15, kindAPI: 1.00,
		kindConfig: 0.95, kindDB: 0.95, kindCard: 0.85, kindPage: 0.85, kindMemory: 0.80,
	},
	model.TaskArchitecture: {
		kindPage: 1.45, kindCard: 1.10, kindFile: 1.15, kindSymbol: 1.05,
		kindConfig: 1.00, kindAPI: 0.95, kindDB: 0.95, kindMemory: 0.90, kindTest: 0.80,
	},
	model.TaskCodeExplain: {
		kindCard: 1.40, kindPage: 1.30, kindMemory: 1.30, kindSymbol: 1.10,
		kindFile: 0.95, kindConfig: 0.95, kindAPI: 0.95, kindDB: 0.95, kindTest: 0.85,
	},
}

func kindFactor(task model.TaskType, kind string) float64 {
	table, ok := taskKindFactors[task]
	if !ok {
		return 1
	}
	if f, ok := table[kind]; ok && f > 0 {
		return f
	}
	return 1
}

// pathFactor 是路径相关信号：配置任务偏配置文件，架构任务偏模块元数据，修复任务略偏测试路径。
func pathFactor(task model.TaskType, rawPath string) float64 {
	p := strings.ToLower(strings.ReplaceAll(rawPath, "\\", "/"))
	if p == "" {
		return 1
	}
	switch task {
	case model.TaskConfigChange:
		if isConfigPath(p) {
			return 1.20
		}
	case model.TaskArchitecture:
		if isModulePath(p) {
			return 1.20
		}
	case model.TaskBugFix:
		if IsTestPath(p) {
			return 1.10
		}
	}
	return 1
}

func isConfigPath(p string) bool {
	switch path.Ext(p) {
	case ".yaml", ".yml", ".toml", ".json", ".ini", ".conf", ".env", ".properties", ".xml":
		return true
	}
	return path.Base(p) == "dockerfile" || path.Base(p) == "makefile"
}

func isModulePath(p string) bool {
	base := path.Base(p)
	if base == "_module.yaml" || base == "_index.yaml" {
		return true
	}
	if strings.HasPrefix(p, "modules/") || strings.Contains(p, "/modules/") {
		return true
	}
	if strings.Contains(base, "module") || strings.Contains(base, "architecture") {
		return true
	}
	return strings.Contains(p, "dependenc")
}

func IsTestPath(p string) bool {
	base := path.Base(p)
	if strings.HasSuffix(base, "_test.go") || strings.Contains(base, ".test.") || strings.Contains(base, ".spec.") {
		return true
	}
	if strings.HasPrefix(base, "test_") || strings.Contains(p, "testdata") {
		return true
	}
	return strings.HasPrefix(p, "test/") || strings.Contains(p, "/tests/")
}
