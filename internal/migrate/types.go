// Package migrate 把旧版 wiki 知识库导入 Go 版项目存储，保留来源与模块关联，可重复执行。
package migrate

// Options 控制迁移来源与落盘目录。
type Options struct {
	SourceRoot   string `json:"source_root"`
	Lang         string `json:"lang,omitempty"`
	KnowledgeDir string `json:"knowledge_dir,omitempty"`
}

// Report 汇总一次迁移的结果；解析失败只记入 Errors，不中断整体。
type Report struct {
	Modules  int      `json:"modules"`
	Cards    int      `json:"cards"`
	Pages    int      `json:"pages"`
	Memories int      `json:"memories"`
	Skipped  int      `json:"skipped"`
	Errors   []string `json:"errors"`
	Warnings []string `json:"warnings"`
	Notes    []string `json:"notes"`
}

func (r *Report) fail(msg string) { r.Errors = append(r.Errors, msg) }
func (r *Report) warn(msg string) { r.Warnings = append(r.Warnings, msg) }
