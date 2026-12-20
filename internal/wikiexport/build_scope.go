package wikiexport

import (
	"go/ast"
	"go/parser"
	"go/token"
)

func (s *source) production() bool {
	return !s.Test && !s.Build.Ignored && (s.Build.Active || s.Build.Condition == "")
}

func (s *source) prepareSource(a *goAudit, data []byte) {
	if !s.Build.Selected {
		// 异平台或忽略文件不送入生产包的类型检查，避免同名声明抢占绑定。
		if f, err := parser.ParseFile(a.fs, s.Path, data, parser.SkipObjectResolution); err == nil {
			a.alternates = append(a.alternates, f)
		}
		return
	}
	f := a.add(s.Path, data)
	s.flow = newFlowFile(a.fs, f)
	s.Guards, s.Imports, s.Summary = guards(a.fs, f), goImports(f), fileSummary(data)
}

func (s *source) prepareSnippets(fs *token.FileSet, f *ast.File) {
	for _, v := range candidates(f) {
		ex := extractSnippet(fs, v.fn, !s.production())
		ex.Package = f.Name.Name
		ex.Condition = s.Build.Condition
		if len(ex.Condition) > 256 {
			continue
		}
		if ex.Code != "" {
			s.samples = append(s.samples, ex)
		}
	}
}
