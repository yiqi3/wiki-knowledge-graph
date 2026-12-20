package graph

import (
	"bytes"
	"context"
	"errors"
	pathpkg "path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_go "github.com/tree-sitter/tree-sitter-go/bindings/go"
	tree_sitter_javascript "github.com/tree-sitter/tree-sitter-javascript/bindings/go"
	tree_sitter_php "github.com/tree-sitter/tree-sitter-php/bindings/go"
	tree_sitter_python "github.com/tree-sitter/tree-sitter-python/bindings/go"
	tree_sitter_typescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"

	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

// Analyzer 复用每种语法的 Tree-sitter 解析器；Close 后不可再用。
type Analyzer struct {
	module    string
	cache     *treeCache
	namespace string
	ctx       context.Context
	hits      int
	mu        sync.Mutex
	parsers   map[string]*sitter.Parser
}

// NewAnalyzer 创建解析器集合，语法解析器在首次使用时初始化。
func NewAnalyzer() *Analyzer {
	return &Analyzer{parsers: make(map[string]*sitter.Parser)}
}

// Close 释放全部解析器；重复调用安全。
func (a *Analyzer) Close() {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for k, p := range a.parsers {
		p.Close()
		delete(a.parsers, k)
	}
}

// AnalyzeFile 解析单个源码并返回节点与边；语法错误或语言不支持时返回错误。
func (a *Analyzer) AnalyzeFile(path string, source []byte, language string) ([]model.GraphNode, []model.GraphEdge, error) {
	fa, err := a.analyze(path, source, language)
	if err != nil {
		return nil, nil, err
	}
	edges := append([]model.GraphEdge{}, fa.edges...)
	index := indexSymbols(fa.nodes)
	edges = append(edges, resolveCalls(fa.calls, fa.language, fa.path, index[fa.language])...)
	if fa.language == "go" {
		edges = filterBuildCalls(edges, fa.nodes, map[string]storage.GraphBuild{fa.path: {Condition: fa.scope.Condition, Ignored: fa.scope.Ignored}})
	}
	return fa.nodes, edges, nil
}

// analyze 只做解析与局部抽取，调用解析延迟到节点汇总后统一按名称匹配。
func (a *Analyzer) analyze(path string, source []byte, language string) (*fileAnalysis, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("源码路径不能为空")
	}
	lang, grammar := normalizeLanguage(path, language)
	if lang == "" {
		return nil, errors.New("不支持的解析语言")
	}
	tree, err := a.cachedParse(grammar, source)
	if err != nil {
		return nil, err
	}
	defer tree.Close()
	root := tree.RootNode()
	if root == nil {
		return nil, errors.New("源码解析失败")
	}
	if root.HasError() {
		return nil, errors.New("源码存在语法错误")
	}
	clean := pathpkg.Clean(filepath.ToSlash(path))
	ex := &extractor{path: clean, language: lang, source: source, fileID: "file:" + clean}
	if lang == "go" && a.module != "" {
		ex.imports = goImports(source, a.module)
	}
	ex.nodes = append(ex.nodes, model.GraphNode{
		ID: ex.fileID, Kind: KindFile, Name: pathpkg.Base(clean), Path: clean,
		Language: lang, StartLine: 1, EndLine: lineCount(source),
	})
	ex.walk(root)
	result := &fileAnalysis{path: clean, language: lang, nodes: ex.nodes, edges: ex.edges, calls: ex.calls}
	if lang == "go" {
		result.scope = GoScope(clean, source)
	}
	return result, nil
}

func (a *Analyzer) parse(grammar string, source []byte) (*sitter.Tree, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.parsers == nil {
		a.parsers = make(map[string]*sitter.Parser)
	}
	p := a.parsers[grammar]
	if p == nil {
		lang := grammarLanguage(grammar)
		if lang == nil {
			return nil, errors.New("不支持的解析语言")
		}
		p = sitter.NewParser()
		if err := p.SetLanguage(lang); err != nil {
			p.Close()
			return nil, errors.New("解析语言版本不兼容")
		}
		a.parsers[grammar] = p
	}
	// 短时间片结束后可用相同输入继续。放弃时重置解析器，防止把上次进度带到下个文件。
	p.SetTimeoutMicros(100000)
	deadline := time.Now().Add(10 * time.Second)
	for {
		if a.ctx != nil && a.ctx.Err() != nil {
			p.Reset()
			return nil, a.ctx.Err()
		}
		if tree := p.Parse(source, nil); tree != nil {
			return tree, nil
		}
		if time.Now().After(deadline) {
			p.Reset()
			return nil, errors.New("源码解析超时")
		}
	}
}

func grammarLanguage(key string) *sitter.Language {
	switch key {
	case "go":
		return sitter.NewLanguage(tree_sitter_go.Language())
	case "javascript":
		return sitter.NewLanguage(tree_sitter_javascript.Language())
	case "typescript":
		return sitter.NewLanguage(tree_sitter_typescript.LanguageTypescript())
	case "tsx":
		return sitter.NewLanguage(tree_sitter_typescript.LanguageTSX())
	case "python":
		return sitter.NewLanguage(tree_sitter_python.Language())
	case "php":
		return sitter.NewLanguage(tree_sitter_php.LanguagePHP())
	}
	return nil
}

func normalizeLanguage(path, language string) (string, string) {
	lang := strings.ToLower(strings.TrimSpace(language))
	if lang == "" {
		lang = inferLanguage(path)
	}
	switch lang {
	case "go":
		return "go", "go"
	case "javascript":
		return "javascript", "javascript"
	case "typescript":
		if strings.EqualFold(filepath.Ext(path), ".tsx") {
			return "typescript", "tsx"
		}
		return "typescript", "typescript"
	case "python":
		return "python", "python"
	case "php":
		return "php", "php"
	}
	return "", ""
}

func inferLanguage(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".go":
		return "go"
	case ".js", ".mjs", ".cjs", ".jsx":
		return "javascript"
	case ".ts", ".tsx":
		return "typescript"
	case ".py":
		return "python"
	case ".php":
		return "php"
	}
	return ""
}

func lineCount(source []byte) int {
	if len(source) == 0 {
		return 1
	}
	n := bytes.Count(source, []byte{'\n'})
	if source[len(source)-1] != '\n' {
		n++
	}
	if n == 0 {
		n = 1
	}
	return n
}
