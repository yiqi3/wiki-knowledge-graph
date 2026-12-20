package wikiexport

import (
	"go/ast"
	"go/types"
	"strings"
)

// 必须确认内建函数的绑定，避免把同名业务函数或清空长度误解为必然复用底层数组。
func resetsSlice(c *ast.CallExpr, info *types.Info) bool {
	if len(c.Args) < 2 || info.Uses[callIdent(c.Fun)] != types.Universe.Lookup("append") {
		return false
	}
	s, ok := ast.Unparen(c.Args[0]).(*ast.SliceExpr)
	if !ok || s.Low != nil || s.High == nil {
		return false
	}
	v, ok := ast.Unparen(s.High).(*ast.BasicLit)
	return ok && v.Value == "0"
}

func (m *unit) costEvidence() string {
	var refs []string
	for _, f := range m.Files {
		if f.production() && len(f.resets) > 0 {
			refs = append(refs, link(f.Path, f.resets[0]))
			if len(refs) == 3 {
				break
			}
		}
	}
	var note string
	if len(refs) > 0 {
		note = "**切片容量条件** 以下位置将切片长度重置为零后追加数据。追加量不超过重置后的容量时可以复用底层数组，超过容量时需要扩容。见 " + strings.Join(refs, "、") + "。\n\n"
	}
	return m.allocationEvidence() + note + "[本节为通用指导/总结性内容] 静态代码只能说明分支与操作。实际分配次数、栈或堆上的放置和耗时仍需编译器分析或测量。"
}
