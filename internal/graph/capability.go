package graph

// 图谱节点类型取值，限定在共享模型约定范围内。
const (
	KindFile   = "file"
	KindSymbol = "symbol"
)

// 图谱关系与证据取值，必须与 storage 的校验集合一致。
const (
	RelDefines             = "defines"
	RelCalls               = "calls"
	EvidenceStaticAnalysis = "static_analysis"
	ConfidenceStatic       = "static"
)

// CapabilityNote 描述一项静态分析能力边界。
type CapabilityNote struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// CapabilityNotes 返回固定的能力边界；动态调用与反射无法静态确认，不生成 confirmed 边。
func CapabilityNotes() []CapabilityNote {
	return []CapabilityNote{
		{Code: "dynamic_call", Detail: "eval、call_user_func、getattr 等动态调用不生成边"},
		{Code: "reflection", Detail: "反射与依赖注入目标无法静态确定，宁可不给边也不编造"},
		{Code: "import_alias", Detail: "Go 显式包调用按根模块和导入目录匹配，其余跨文件调用按同语言同名推断"},
		{Code: "cross_language", Detail: "调用只在同语言内解析，不生成跨语言边"},
		{Code: "syntax_error", Detail: "存在语法错误或二进制内容的文件被跳过并计入 files_skipped"},
	}
}
