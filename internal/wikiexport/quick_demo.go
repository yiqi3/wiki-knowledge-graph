package wikiexport

import (
	"fmt"
	"go/ast"
	"go/types"
	"path"
	"regexp"
	"strings"
)

type quickDemo struct {
	name, args         string
	fallible, typeOnly bool
}

// 仅为常见的值转换和判断函数合成入参。名称无法保证无副作用，生成时永不运行目标代码。
var quickValueFunc = regexp.MustCompile(`^(Marshal|Encode|Decode|Parse|Format|Valid|Validate|Equal|Compare|Contains|Has|Is|Count|Sum|Add|Convert|Escape|Unescape|Trim|Split|Join|Upper|Lower|To|From)([A-Z0-9_]|$)`)
var quickExternal = regexp.MustCompile(`(File|Path|Secret|Key|Token|Password|Env|User|Auth|Write|Read|Send|Delete|Exec|Command|Request|Network|Socket|Database|Disk|Server|Client|URL|HTTP)`)

func quickInvocation(pkg *types.Package, fn *ast.FuncDecl) quickDemo {
	if pkg == nil || !quickValueFunc.MatchString(fn.Name.Name) || quickExternal.MatchString(fn.Name.Name) {
		return quickDemo{}
	}
	obj, ok := pkg.Scope().Lookup(fn.Name.Name).(*types.Func)
	if !ok || obj.Pos() != fn.Name.Pos() {
		return quickDemo{}
	}
	sig := obj.Signature()
	n, r := sig.Params().Len(), sig.Results().Len()
	if sig.TypeParams().Len() > 0 || sig.Variadic() || n < 1 || n > 2 || r < 1 || r > 2 {
		return quickDemo{}
	}
	if r == 2 && !types.Identical(sig.Results().At(1).Type(), types.Universe.Lookup("error").Type()) {
		return quickDemo{}
	}
	result := sig.Results().At(0).Type()
	if types.Identical(result, types.Universe.Lookup("error").Type()) {
		return quickDemo{}
	}
	var args []string
	for i := range n {
		arg := quickArgument(sig.Params().At(i).Type())
		if arg == "" {
			return quickDemo{}
		}
		args = append(args, arg)
	}
	return quickDemo{fn.Name.Name, strings.Join(args, ", "), r == 2, !quickPrintable(result)}
}

func quickArgument(t types.Type) string {
	switch v := types.Unalias(t).(type) {
	case *types.Interface:
		if v.Empty() {
			return `"demo"`
		}
	case *types.Basic:
		switch {
		case v.Kind() == types.String:
			return `"42"`
		case v.Kind() == types.Bool:
			return "true"
		case v.Info()&(types.IsInteger|types.IsFloat) != 0:
			return "1"
		}
	case *types.Slice:
		if types.Identical(v.Elem(), types.Typ[types.Byte]) {
			return `[]byte("42")`
		}
	}
	return ""
}

func quickPrintable(t types.Type) bool {
	switch v := types.Unalias(t).(type) {
	case *types.Basic:
		return v.Kind() != types.Invalid && v.Kind() != types.UnsafePointer
	case *types.Slice:
		return types.Identical(v.Elem(), types.Typ[types.Byte])
	}
	return false
}

var quickImportPath = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*(/[a-zA-Z0-9][a-zA-Z0-9_.-]*)*$`)

func (e quickFile) renderDemo(module string) string {
	if e.demo.name == "" {
		return "本范围缺少适合用简单输入演示的公开函数。请先核对上列声明和调用点，确认参数构造方式与副作用。"
	}
	dir := path.Dir(e.file)
	imp := path.Join(module, dir)
	name := e.demo.name
	var b strings.Builder
	fmt.Fprintf(&b, "以 %s 为例，声明见 %s。下列输入为演示值，未执行。", literal(e.pkg+"."+name), link(e.file, e.line))
	if quickImportPath.MatchString(module) && (dir == "." || quickImportPath.MatchString(dir)) && !strings.Contains("/"+imp+"/", "/internal/") && imp != "fmt" {
		b.WriteString("确认源码及依赖可信后，将代码保存到该 Go 模块的新子目录，命名为 `main.go`，在该目录运行 `go run .`。\n\n")
		fmt.Fprintf(&b, "```go\npackage main\n\nimport \"fmt\"\nimport api %q\n\nfunc main() {\n", imp)
		name = "api." + name
	} else {
		b.WriteString("导入路径或可见性受限，下面只展示同包写法。\n\n")
		fmt.Fprintf(&b, "```go\npackage %s\n\nimport \"fmt\"\n\nfunc demoUsage() {\n", e.pkg)
	}
	extra, onErr := "", ""
	if e.demo.fallible {
		extra, onErr = ", err", "若返回错误，打印错误并提前结束。"
	}
	fmt.Fprintf(&b, "\tvalue%s := %s(%s)\n", extra, name, e.demo.args)
	if e.demo.fallible {
		b.WriteString("\tif err != nil {\n\t\tfmt.Println(err)\n\t\treturn\n\t}\n")
	}
	if e.demo.typeOnly {
		b.WriteString("\tfmt.Printf(\"%T\\n\", value)\n}\n```\n\n")
		return b.String() + onErr + "正常返回时只打印结果的动态类型，避免展开对象内容。"
	}
	b.WriteString("\tfmt.Println(value)\n}\n```\n\n")
	return b.String() + onErr + "正常返回时打印结果，具体值以实际实现为准。"
}
