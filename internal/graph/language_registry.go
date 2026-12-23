package graph

import (
	"path/filepath"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

// languageSpec 描述一种可解析语言：语法、调用名抽取与额外符号识别。
// 各语言在独立文件的 init 中注册，避免并行新增语言时改同一处派发。
type languageSpec struct {
	grammar string
	callee  func(*sitter.Node, []byte) string
	define  func(*sitter.Node, string, []byte) string
}

var languageSpecs = map[string]languageSpec{}
var grammars = map[string]func() *sitter.Language{}

// registerGrammar 注册一个语法名到语法函数的映射；tsx 与 typescript 共用语言名。
func registerGrammar(name string, language func() *sitter.Language) {
	grammars[name] = language
}

// registerLanguage 注册语言；callee/define 可为 nil，nil 时使用通用识别。
func registerLanguage(name, grammar string, callee func(*sitter.Node, []byte) string, define func(*sitter.Node, string, []byte) string) {
	languageSpecs[name] = languageSpec{grammar: grammar, callee: callee, define: define}
}

func grammarLanguage(key string) *sitter.Language {
	if fn, ok := grammars[key]; ok && fn != nil {
		return fn()
	}
	return nil
}

func normalizeLanguage(path, language string) (string, string) {
	lang := strings.ToLower(strings.TrimSpace(language))
	if lang == "" {
		lang = inferLanguage(path)
	}
	if lang == "typescript" && strings.EqualFold(filepath.Ext(path), ".tsx") {
		return "typescript", "tsx"
	}
	if spec, ok := languageSpecs[lang]; ok {
		return lang, spec.grammar
	}
	return "", ""
}

func inferLanguage(path string) string {
	return extensionLanguage[strings.ToLower(filepath.Ext(path))]
}

// extensionLanguage 由各语言注册文件维护；未列出的扩展名视为不支持。
var extensionLanguage = map[string]string{}

func registerExtensions(language string, exts ...string) {
	for _, ext := range exts {
		extensionLanguage[ext] = language
	}
}
