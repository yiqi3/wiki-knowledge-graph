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
	GitOID   string `json:"-"`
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
	Key        string     `json:"-"`
	Status     string     `json:"-"`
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
	PackageFunc   bool    `json:"-"`
	SourceHint    string  `json:"-"`
	IdentifierUse bool    `json:"-"`
	Status        string  `json:"-"`
	StaticCall    bool    `json:"-"`
	ExactSymbol   bool    `json:"-"`
	Coverage      float64 `json:"-"`
	Key           string  `json:"key"`
	Kind          string  `json:"kind"`
	Path          string  `json:"path"`
	Title         string  `json:"title"`
	Snippet       string  `json:"snippet"`
	Score         float64 `json:"score"`
}

// DocMeta 是知识文档的生命周期元数据：状态、证据、版本与时间。
type DocMeta struct {
	Key            string   `json:"key"`
	Name           string   `json:"name,omitempty"`
	Kind           string   `json:"kind,omitempty"`
	Status         string   `json:"status"`
	SourceFiles    []string `json:"source_files"`
	Symbols        []string `json:"symbols,omitempty"`
	Summary        string   `json:"summary,omitempty"`
	SourceVersion  string   `json:"source_version,omitempty"`
	Basis          string   `json:"basis"`
	Module         string   `json:"module,omitempty"`
	Version        int      `json:"version"`
	CreatedAt      string   `json:"created_at"`
	UpdatedAt      string   `json:"updated_at"`
	LastVerifiedAt string   `json:"last_verified_at,omitempty"`
}

// DocVersion 是知识文档的一个历史版本，供回滚与追溯。
type DocVersion struct {
	Key       string `json:"key"`
	Version   int    `json:"version"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Path      string `json:"path"`
	Kind      string `json:"kind"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

// ModuleMeta 是模块索引元数据：职责、目录、关键文件、符号、依赖与关联知识。
type ModuleMeta struct {
	ModuleID   string   `json:"module_id"`
	Title      string   `json:"title"`
	Scope      []string `json:"scope"`
	DirName    string   `json:"dir_name,omitempty"`
	KeyFiles   []string `json:"key_files"`
	Symbols    []string `json:"symbols"`
	DependsOn  []string `json:"depends_on"`
	DependedBy []string `json:"depended_by"`
	Cards      []string `json:"cards"`
	Pages      []string `json:"pages"`
	LastChange string   `json:"last_change,omitempty"`
	UpdatedAt  string   `json:"updated_at"`
}

// 知识状态的四种取值。
const (
	StatusVerified      = "verified"
	StatusPending       = "pending_verification"
	StatusPossiblyStale = "possibly_stale"
	StatusDeprecated    = "deprecated"
)

// KnowledgeLog 是一次知识更新记录，用于追溯贡献。
type KnowledgeLog struct {
	ID         int64  `json:"id"`
	DocKey     string `json:"doc_key"`
	Action     string `json:"action"`
	OldVersion int    `json:"old_version"`
	NewVersion int    `json:"new_version"`
	Source     string `json:"source"`
	CommitHash string `json:"commit_hash,omitempty"`
	Reason     string `json:"reason,omitempty"`
	Status     string `json:"status,omitempty"`
	Actor      string `json:"actor,omitempty"`
	CreatedAt  string `json:"created_at"`
}

// GraphNode 是知识图谱节点：模块、文件、符号、配置、数据表或知识对象。
type GraphNode struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	Language  string `json:"language,omitempty"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
}

// GraphEdge 是一条带证据来源与置信状态的关系。
type GraphEdge struct {
	CallMode     string `json:"call_mode,omitempty"`
	ID           int64  `json:"id"`
	Src          string `json:"src"`
	Dst          string `json:"dst"`
	RelType      string `json:"rel_type"`
	SourcePath   string `json:"source_path"`
	StartLine    int    `json:"start_line"`
	EndLine      int    `json:"end_line"`
	EvidenceType string `json:"evidence_type"`
	Confidence   string `json:"confidence"`
	CreatedAt    string `json:"created_at,omitempty"`
}
