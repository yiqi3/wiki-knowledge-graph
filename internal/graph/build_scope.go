package graph

import (
	"bytes"
	"go/build"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io"
	"path"
	"slices"
	"strings"

	"repo-wiki/internal/retrieval"
)

type BuildScope struct {
	Test, Active, Ignored, Selected bool
	Condition                       string
}

// 文件名后缀采用 Go 工具链的已知平台集合，不能将任意下划线后的词当作平台。
var systems = strings.Fields("aix android darwin dragonfly freebsd hurd illumos ios js linux nacl netbsd openbsd plan9 solaris wasip1 windows zos")
var arches = strings.Fields("386 amd64 amd64p32 arm armbe arm64 arm64be loong64 mips mipsle mips64 mips64le mips64p32 mips64p32le ppc ppc64 ppc64le riscv riscv64 s390 s390x sparc sparc64 wasm")

func filenameTags(base string) []string {
	stem, _, _ := strings.Cut(base, ".")
	_, suffix, ok := strings.Cut(strings.TrimSuffix(stem, "_test"), "_")
	if !ok {
		return nil
	}
	parts := strings.Split(suffix, "_")
	n := len(parts)
	if slices.Contains(arches, parts[n-1]) {
		if n > 1 && slices.Contains(systems, parts[n-2]) {
			return parts[n-2:]
		}
		return parts[n-1:]
	}
	if slices.Contains(systems, parts[n-1]) {
		return parts[n-1:]
	}
	return nil
}

// 只读已经校验的内存快照。默认构建由标准库决定，跨平台图谱另外保留约束。
func GoScope(name string, data []byte) BuildScope {
	s := BuildScope{Test: retrieval.IsTestPath(name)}
	if !strings.HasSuffix(name, ".go") {
		s.Selected, s.Active = true, !s.Test
		return s
	}
	base := path.Base(name)
	ctx := build.Default
	ctx.OpenFile = func(string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }
	match, err := ctx.MatchFile("", base)
	tags, cgo, ok := sourceTags(data)
	tags = append(tags, filenameTags(base)...)
	if cgo && !slices.Contains(tags, "cgo") {
		tags = append(tags, "cgo")
	}
	s.Condition = strings.Join(slices.Compact(tags), " && ")
	s.Ignored = err != nil || !ok || strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") || s.Condition == "ignore"
	if s.Ignored && s.Condition == "" {
		s.Condition = "ignore"
	}
	s.Selected = match && !s.Ignored && (!cgo || ctx.CgoEnabled)
	s.Active = s.Selected && !s.Test
	return s
}

// 只读取包声明前的构建指令，排除字符串、块注释、函数体和包文档中的旧式标签。
func sourceTags(data []byte) ([]string, bool, bool) {
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "", data, parser.ImportsOnly|parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, false, false
	}
	cgo := false
	for _, imp := range f.Imports {
		if imp.Path.Value == "\"C\"" || imp.Path.Value == "`C`" {
			cgo = true
		}
	}
	var legacy []string
	current := ""
	for _, group := range f.Comments {
		if group.Pos() >= f.Package {
			break
		}
		for _, comment := range group.List {
			line := comment.Text
			modern := constraint.IsGoBuild(line)
			if !modern && (group == f.Doc || !constraint.IsPlusBuild(line)) {
				continue
			}
			expr, err := constraint.Parse(line)
			if err != nil || (modern && current != "") {
				return nil, cgo, false
			}
			text := expr.String()
			if _, ok := expr.(*constraint.OrExpr); ok {
				text = "(" + text + ")"
			}
			if modern {
				current = text
			} else {
				legacy = append(legacy, text)
			}
		}
	}
	if current != "" {
		return []string{current}, cgo, true
	}
	return legacy, cgo, true
}
