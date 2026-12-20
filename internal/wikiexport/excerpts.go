package wikiexport

import (
	"cmp"
	"go/ast"
	"go/format"
	"go/token"
	"slices"
	"strings"
	"unicode/utf8"
)

// 文件位置仅用于本地回填，远端只接收编号与抽取的函数片段。
type snippet struct {
	trace     *allocationFact
	Effect    string `json:"effect,omitempty"`
	ID        int    `json:"id"`
	Code      string `json:"code,omitempty"`
	Tail      string `json:"tail,omitempty"`
	Package   string `json:"package,omitempty"`
	Condition string `json:"condition,omitempty"`
	Summary   string `json:"summary,omitempty"`
	Entry     string `json:"entry,omitempty"`
	module    *unit
	Test      bool `json:"test,omitempty"`
	Partial   bool `json:"partial,omitempty"`
	file      string
	line      int
}

type candidate struct {
	fn    *ast.FuncDecl
	score int
}

// 优先展示有控制流的公开入口。片段按源文件交替选取，避免被单个长文件占满。
func candidates(f *ast.File) []candidate {
	var list []candidate
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil || len(fn.Body.List) == 0 || fn.End()-fn.Pos() > 24000 {
			continue
		}
		score := min(8, len(fn.Body.List))
		if fn.Name.IsExported() {
			score += 5
		}
		if fn.Recv == nil && fn.Name.IsExported() {
			score += 3
		}
		if fn.Type.Results != nil {
			score += 2
		}
		list = append(list, candidate{fn, score})
	}
	slices.SortStableFunc(list, func(a, b candidate) int { return cmp.Compare(b.score, a.score) })
	return list[:min(6, len(list))]
}

// 省略注释和非空字符串常量。仍可能包含敏感代码，只有显式开启源码编写时才会发送。
func extractSnippet(fs *token.FileSet, fn *ast.FuncDecl, test bool) snippet {
	saved := map[*ast.BasicLit]string{}
	ast.Inspect(fn, func(n ast.Node) bool {
		if l, ok := n.(*ast.BasicLit); ok && l.Kind == token.STRING && l.Value != "\"\"" {
			saved[l] = l.Value
			l.Value = "\"…\""
		}
		return true
	})
	var buf strings.Builder
	err := format.Node(&buf, fs, fn)
	for l, value := range saved {
		l.Value = value
	}
	if err != nil {
		return snippet{}
	}
	pos := fs.PositionFor(fn.Pos(), false)
	s := snippet{Code: buf.String(), file: pos.Filename, line: pos.Line, Test: test}
	if len(s.Code) > 2000 {
		s.Partial = true
		// 末尾常有默认分支和错误返回，单独传递以免误当作连续代码。
		tail := s.Code[len(s.Code)-440:]
		if start := strings.IndexByte(tail, '\n'); start >= 0 {
			s.Tail = tail[start+1:]
		}
		s.Code = s.Code[:1550]
		for !utf8.ValidString(s.Code) {
			s.Code = s.Code[:len(s.Code)-1]
		}
		if end := strings.LastIndexByte(s.Code, '\n'); end > 300 {
			s.Code = s.Code[:end]
		}
	}
	return s
}

func (a *goAudit) prepare(c *catalog) {
	files := map[string]*source{}
	for _, s := range c.Whole.Files {
		files[s.Path] = s
	}
	for _, f := range a.alternates {
		if s := files[a.fs.PositionFor(f.Pos(), false).Filename]; s != nil {
			s.prepareSnippets(a.fs, f)
		}
	}
	for _, pkg := range a.files {
		for _, f := range pkg {
			s := files[a.fs.PositionFor(f.Pos(), false).Filename]
			if s == nil {
				continue
			}
			s.prepareSnippets(a.fs, f)
		}
	}
}

func (m *unit) samples() []snippet {
	var result []snippet
	left := 8500
	for _, test := range []bool{false, true} {
		for index := 0; index < 6; index++ {
			for _, s := range m.Files {
				if s.production() == test || len(s.samples) <= index {
					continue
				}
				ex := s.samples[index]
				if len(ex.Code)+len(ex.Tail) > left {
					continue
				}
				ex.ID = len(result) + 1
				result = append(result, ex)
				left -= len(ex.Code) + len(ex.Tail)
				if len(result) >= 9 {
					return result
				}
			}
		}
		if len(result) > 0 {
			break
		}
	}
	return result
}

// 网关拒绝较长输入后，只缩短已有片段并标记截断，保持模块内证据编号不变。
func (p Prompt) Compact() Prompt {
	p.Calls = nil
	if p.Overview {
		p.Format = "七项各约一百字，refs 选择最相关的1至5组。第四项仅选所引组的 package.entry 函数名，参数用中文。不得引用截断部分，不改变数值类型或扩大分支适用范围。"
	}
	p.Excerpts = slices.Clone(p.Excerpts)
	for i, s := range p.Excerpts {
		if p.Overview {
			p.Excerpts[i].Summary = shorten(s.Summary, 84)
			continue
		}
		if len(s.Code)+len(s.Tail) <= 640 {
			continue
		}
		limit := min(len(s.Code), 640-len(s.Tail))
		end := strings.LastIndexByte(s.Code[:limit], '\n')
		if end < 100 {
			end = limit
			for !utf8.ValidString(s.Code[:end]) {
				end--
			}
		}
		p.Excerpts[i].Code = s.Code[:end]
		p.Excerpts[i].Partial = true
	}
	return p
}
