package wikiexport

import (
	"fmt"
	"go/ast"
	"go/types"
	"maps"
	"path"
	"slices"
	"strings"
)

type quickFile struct {
	pkg, file, decl, usage string
	line, score            int
	demo                   quickDemo
	example                string
}

// 全部生产声明都参与选择，避免取决于模型的函数抽样、章节引用和请求顺序。
func (a *goAudit) prepareQuick(c *catalog) {
	for _, m := range c.Units {
		m.modulePath = a.module
	}
	byFile := map[string]*source{}
	for _, f := range c.Whole.Files {
		if f.production() && !internalPath(f.Path) && !slices.ContainsFunc(strings.Split(path.Dir(f.Path), "/"), func(part string) bool {
			switch strings.ToLower(part) {
			case "vendor", "third_party", "third-party", "thirdparty":
				return true
			}
			return false
		}) {
			byFile[f.Path] = f
		}
	}
	examples := a.quickExamples()
	for pkg, files := range a.files {
		for _, f := range files {
			pos := a.fs.PositionFor(f.Pos(), false)
			src := byFile[pos.Filename]
			if src == nil || f.Name.Name == "_" {
				continue
			}
			best := quickFile{pkg: f.Name.Name, file: pos.Filename, line: pos.Line}
			for _, d := range f.Decls {
				e := quickFile{pkg: best.pkg, file: best.file, line: a.fs.PositionFor(d.Pos(), false).Line}
				if !a.quickDecl(&e, a.checked[pkg], d, examples) {
					continue
				}
				if e.score > best.score {
					best = e
				}
			}
			src.quick = best
		}
	}
}

func (a *goAudit) quickDecl(e *quickFile, pkg *types.Package, d ast.Decl, examples map[quickTarget]string) bool {
	fn, ok := d.(*ast.FuncDecl)
	if !ok {
		decl, ok := d.(*ast.GenDecl)
		if !ok || e.pkg == "main" {
			return false
		}
		for _, spec := range decl.Specs {
			if t, ok := spec.(*ast.TypeSpec); ok && t.Name.IsExported() {
				e.decl, e.score = "type "+t.Name.Name, 1
				e.line = a.fs.PositionFor(t.Pos(), false).Line
				return true
			}
		}
		return false
	}
	if fn.Recv != nil || fn.Body == nil {
		return false
	}
	if e.pkg == "main" && fn.Name.Name == "main" && fn.Type.Params.NumFields() == 0 && fn.Type.Results == nil && fn.Type.TypeParams == nil {
		e.decl, e.score = "func main()", 5
		return true
	}
	if e.pkg == "main" || !fn.Name.IsExported() {
		return false
	}
	head := *fn
	head.Body, head.Doc = nil, nil
	e.decl, e.score = excerpt(a.fs, &head), 2
	if e.decl == "" {
		e.decl = "func " + fn.Name.Name
	}
	e.example = examples[quickTarget{e.file, e.line, fn.Name.Name}]
	if e.example != "" {
		e.score += 2
	}
	if e.demo = quickInvocation(pkg, fn); e.demo.name != "" {
		e.score += 4
		if !e.demo.typeOnly {
			e.score++
		}
		if e.demo.fallible {
			e.score += 3
		}
	}
	e.usage = usageLine(a.fs, e.pkg, fn, e.demo)
	return true
}

type quickTarget struct {
	file string
	line int
	name string
}

// 只链接类型复核过的调用点。测试里的字符串、注释、初始化和辅助函数可能含敏感数据。
func (a *goAudit) quickExamples() map[quickTarget]string {
	calls := map[string][]goSite{}
	for s := range a.calls {
		if strings.HasSuffix(s.file, "_test.go") && path.Dir(s.file) == path.Dir(s.target) {
			calls[s.file] = append(calls[s.file], s)
		}
	}
	out := map[quickTarget]string{}
	for _, files := range a.files {
		for _, f := range files {
			file := a.fs.PositionFor(f.Pos(), false).Filename
			if len(calls[file]) == 0 {
				continue
			}
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Recv != nil || fn.Body == nil || fn.Type.Params.NumFields() != 0 || fn.Type.Results != nil || fn.Type.TypeParams != nil {
					continue
				}
				name, ok := strings.CutPrefix(fn.Name.Name, "Example")
				if !ok || name != "" && !ast.IsExported(name) && name[0] != '_' {
					continue
				}
				start := a.fs.PositionFor(fn.Body.Pos(), false).Line
				end := a.fs.PositionFor(fn.Body.End(), false).Line
				for _, s := range calls[file] {
					if s.line >= start && s.line <= end {
						k := quickTarget{s.target, s.definition, s.name}
						l := link(file, s.line)
						if out[k] == "" || l < out[k] {
							out[k] = l
						}
					}
				}
			}
		}
	}
	return out
}

func (m *unit) quickStart() string {
	all := map[string]quickFile{}
	for _, f := range m.Files {
		e := f.quick
		if e.pkg == "" {
			continue
		}
		k := path.Dir(e.file) + "/" + e.pkg
		if prev, ok := all[k]; !ok || e.score > prev.score || e.score == prev.score && e.file < prev.file {
			all[k] = e
		}
	}
	if len(all) == 0 {
		return ""
	}
	var items []string
	var demo quickFile
	for _, k := range slices.Sorted(maps.Keys(all)) {
		e := all[k]
		decl := literal(e.decl)
		if e.decl == "" {
			decl = "未找到公开包级函数或导出类型"
		}
		item := fmt.Sprintf("%s（%s） %s · %s", literal(e.pkg), literal(path.Dir(e.file)), decl, link(e.file, e.line))
		if e.usage != "" {
			item += "。" + e.usage
		}
		if e.example != "" {
			item += " · Example 调用 " + e.example
		}
		items = append(items, item)
		if e.demo.name != "" && e.score > demo.score {
			demo = e
		}
	}
	rows := 1
	if m.ID == "project" {
		rows = 21
	}
	stride := (len(items) + rows - 1) / rows
	var b strings.Builder
	b.WriteString("### 生产入口与示例\n\n表中的形参需由调用方按声明准备。示例值只演示调用形式，可能触发输入校验。\n")
	for chunk := range slices.Chunk(items, stride) {
		b.WriteString("\n- " + strings.Join(chunk, "；"))
	}
	return b.String() + "\n\n" + demo.renderDemo(m.modulePath)
}
