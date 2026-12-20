// Package model 定义跨模块共享的数据结构，避免各模块各自定义同义字段。
package model

// TaskType 是任务类型枚举；自动识别失败时回落为 code_explain。
type TaskType string

const (
	TaskAuto             TaskType = "auto"
	TaskFeatureDev       TaskType = "feature_dev"
	TaskBugFix           TaskType = "bug_fix"
	TaskArchitecture     TaskType = "architecture_analysis"
	TaskPerfOptimization TaskType = "perf_optimization"
	TaskSecurityAnalysis TaskType = "security_analysis"
	TaskConfigChange     TaskType = "config_change"
	TaskDBChange         TaskType = "db_change"
	TaskAPIChange        TaskType = "api_change"
	TaskCodeExplain      TaskType = "code_explain"
	TaskImpactAnalysis   TaskType = "impact_analysis"
)

// ValidTaskTypes 列出合法 task_type，供入口校验。
var ValidTaskTypes = map[TaskType]bool{
	TaskAuto: true, TaskFeatureDev: true, TaskBugFix: true, TaskArchitecture: true,
	TaskPerfOptimization: true, TaskSecurityAnalysis: true, TaskConfigChange: true,
	TaskDBChange: true, TaskAPIChange: true, TaskCodeExplain: true, TaskImpactAnalysis: true,
}

// Confidence 是检索置信度三态。
type Confidence string

const (
	ConfidenceHigh   Confidence = "high"
	ConfidenceMedium Confidence = "medium"
	ConfidenceLow    Confidence = "low"
)

// FileEntry 是扫描结果的一条源码文件记录。
type FileEntry struct {
	Path     string `json:"path"`
	Hash     string `json:"hash"`
	Size     int64  `json:"size"`
	ModTime  int64  `json:"mod_time"`
	Language string `json:"language"`
}

// Change 是一次 Git/文件变更。
type Change struct {
	Path    string `json:"path"`
	OldPath string `json:"old_path,omitempty"`
	Status  string `json:"status"`
	Staged  bool   `json:"staged"`
}

// SearchItem 是检索层返回的候选，由上下文引擎读取并裁剪。
type SearchItem struct {
	Kind       string     `json:"kind"`
	Path       string     `json:"path"`
	Title      string     `json:"title,omitempty"`
	Snippet    string     `json:"snippet,omitempty"`
	Content    string     `json:"content,omitempty"`
	Score      float64    `json:"score"`
	Confidence Confidence `json:"confidence"`
	ExactTier  string     `json:"exact_tier,omitempty"`
	Why        string     `json:"why,omitempty"`
	SourcePath string     `json:"source_path,omitempty"`
	Module     string     `json:"module,omitempty"`
	Tokens     int        `json:"tokens,omitempty"`
}

// Doc 是写入全文索引的一篇内容（源码、卡片、页面或记忆）。
type Doc struct {
	Key    string   `json:"key"`
	Kind   string   `json:"kind"`
	Path   string   `json:"path"`
	Title  string   `json:"title"`
	Body   string   `json:"body"`
	Tokens []string `json:"tokens,omitempty"`
}

// DocHit 是全文检索的一条命中，分数由存储层按字段权重算出。
type DocHit struct {
	Key     string  `json:"key"`
	Kind    string  `json:"kind"`
	Path    string  `json:"path"`
	Title   string  `json:"title"`
	Snippet string  `json:"snippet"`
	Score   float64 `json:"score"`
}
