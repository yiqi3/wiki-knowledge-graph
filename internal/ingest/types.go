// Package ingest 将整库导出的待验证卡片审核后写入项目知识库：校验证据、预览、去重、版本与冲突保护。
package ingest

const (
	ActionInsert    = "insert"
	ActionUpdate    = "update"
	ActionUnchanged = "unchanged"
	ActionConflict  = "conflict"
	ActionSkip      = "skip"
)

// Options 控制本次入库的来源目录、知识落盘目录与预览开关。
type Options struct {
	WikiDir      string `json:"wiki_dir,omitempty"`
	Lang         string `json:"lang,omitempty"`
	DryRun       bool   `json:"dry_run,omitempty"`
	KnowledgeDir string `json:"knowledge_dir,omitempty"`
}

// Item 是单张卡片的审核与处理结果。
type Item struct {
	Path    string `json:"path"`
	Key     string `json:"key,omitempty"`
	Title   string `json:"title,omitempty"`
	Action  string `json:"action"`
	Version int    `json:"version,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// Report 汇总一次入库结果；预览与正式运行共用同一口径。
type Report struct {
	ProjectID string   `json:"project_id"`
	DryRun    bool     `json:"dry_run"`
	Scanned   int      `json:"scanned"`
	Inserted  int      `json:"inserted"`
	Updated   int      `json:"updated"`
	Unchanged int      `json:"unchanged"`
	Conflicts int      `json:"conflicts"`
	Skipped   int      `json:"skipped"`
	Items     []Item   `json:"items"`
	Notes     []string `json:"notes,omitempty"`
}

// card 是一张通过 front matter 解析出的待入库卡片。
type card struct {
	Path    string
	Key     string
	Title   string
	Body    string
	Module  string
	Basis   string
	Sources []string
}

func (c card) KindPath() string { return "card/" + c.Path }
