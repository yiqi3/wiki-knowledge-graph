package graph

import (
	"bufio"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path"
	"strconv"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"

	"repo-wiki/internal/model"
	"repo-wiki/internal/security"
	"repo-wiki/internal/storage"
)

const externalPackage = "\x00"

// 只依据仓库根模块做限定，不运行 go 命令、不追踪外部依赖。
func readModule(root string) string {
	p, err := security.ResolveInside(root, "go.mod")
	if err != nil {
		return ""
	}
	if info, err := os.Stat(p); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	scanner := bufio.NewScanner(io.LimitReader(f, 1<<20))
	for scanner.Scan() {
		line, _, _ := strings.Cut(scanner.Text(), "//")
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "module" {
			name := fields[1]
			if unquoted, err := strconv.Unquote(name); err == nil {
				name = unquoted
			}
			return name
		}
	}
	return ""
}

// 显式别名优先。默认导入名只能从目录推断，点导入没有包前缀。
func goImports(src []byte, module string) map[string]string {
	f, err := parser.ParseFile(token.NewFileSet(), "", src, parser.ImportsOnly|parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	dirs := map[string]string{}
	for _, spec := range f.Imports {
		value, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		alias := path.Base(value)
		if spec.Name != nil {
			alias = spec.Name.Name
		}
		if alias == "." || alias == "_" {
			continue
		}
		switch {
		case value == module:
			dirs[alias] = "."
		case strings.HasPrefix(value, module+"/"):
			dirs[alias] = strings.TrimPrefix(value, module+"/")
		default:
			dirs[alias] = externalPackage
		}
	}
	return dirs
}

func (e *extractor) importTarget(n *sitter.Node) string {
	if len(e.imports) == 0 {
		return ""
	}
	fn := n.ChildByFieldName("function")
	for fn != nil && (fn.Kind() == "index_expression" || fn.Kind() == "parenthesized_expression") {
		fn = fn.NamedChild(0)
	}
	if fn == nil || fn.Kind() != "selector_expression" {
		return ""
	}
	base := fn.ChildByFieldName("operand")
	if base == nil || base.Kind() != "identifier" {
		return ""
	}
	return e.imports[nodeText(base, e.source)]
}

func moduleChanges(s *storage.Store, module string, changed []model.FileEntry, removed []string) ([]model.FileEntry, error) {
	updated, err := s.UpdateGraphModule(module)
	if err != nil || !updated {
		return changed, err
	}
	files, err := s.ListFiles()
	if err != nil {
		return nil, err
	}
	skip := make(map[string]bool, len(changed)+len(removed))
	for _, f := range changed {
		skip[f.Path] = true
	}
	for _, p := range removed {
		skip[p] = true
	}
	for _, f := range files {
		if !skip[f.Path] && strings.HasSuffix(f.Path, ".go") {
			changed = append(changed, f)
		}
	}
	return changed, nil
}
