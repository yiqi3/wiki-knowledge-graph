// types 定义检索质量测试集的题目、报告与指标结构。
package quality

// CardSpec 是测试集预置的知识卡，经公开写入接口落库。
type CardSpec struct {
	DocKey      string   `json:"doc_key"`
	Path        string   `json:"path"`
	Kind        string   `json:"kind"`
	Title       string   `json:"title"`
	Body        string   `json:"body"`
	Status      string   `json:"status"`
	Basis       string   `json:"basis"`
	Module      string   `json:"module"`
	SourceFiles []string `json:"source_files"`
	Symbols     []string `json:"symbols"`
}

// Question 是一道人工标注的真实问题。
type Question struct {
	ID              string   `json:"id"`
	Category        string   `json:"category"`
	Style           string   `json:"style"`
	Query           string   `json:"query"`
	ExpectedPaths   []string `json:"expected_paths"`
	ExpectedSymbols []string `json:"expected_symbols"`
	ExpectedCards   []string `json:"expected_cards"`
	Annotation      string   `json:"annotation"`
}

// RelationSpec 是一条人工标注的结构关系。
type RelationSpec struct {
	ID         string `json:"id"`
	FromSymbol string `json:"from_symbol"`
	ToSymbol   string `json:"to_symbol"`
	Type       string `json:"type"`
	SourcePath string `json:"source_path"`
	Annotation string `json:"annotation"`
}

// ContextRelationQuery 用于验证上下文关系段是否给出期望的边。
type ContextRelationQuery struct {
	ID                string   `json:"id"`
	Query             string   `json:"query"`
	ExpectRelationIDs []string `json:"expect_relation_ids"`
	Annotation        string   `json:"annotation"`
}

// QuestionSet 是一个项目档位的题目集。
type QuestionSet struct {
	Project                string                 `json:"project"`
	Source                 string                 `json:"source"`
	FixtureDir             string                 `json:"fixture_dir"`
	Cards                  []CardSpec             `json:"cards"`
	Questions              []Question             `json:"questions"`
	Relations              []RelationSpec         `json:"relations"`
	RelationContextQueries []ContextRelationQuery `json:"relation_context_queries"`
}

// QuestionResult 是单题明细，字段名与独立验收审计口径对齐。
type QuestionResult struct {
	Scope             string   `json:"scope,omitempty"`
	Project           string   `json:"project"`
	ID                string   `json:"id"`
	Category          string   `json:"category"`
	Style             string   `json:"style"`
	Query             string   `json:"query"`
	ExpectedPaths     []string `json:"expected_paths"`
	ExpectedSymbols   []string `json:"expected_symbols"`
	ExpectedCards     []string `json:"expected_cards"`
	ReturnedPaths     []string `json:"returned_paths"`
	RelevantPaths     []string `json:"relevant_paths"`
	FirstRelevantRank int      `json:"first_relevant_rank"`
	GapsStatus        string   `json:"gaps_status"`
	GapsReason        string   `json:"gaps_reason,omitempty"`
	Confidence        string   `json:"confidence,omitempty"`
	Recall            float64  `json:"recall_at_5"`
	PrecisionAt5      float64  `json:"precision_at_5"`
	PrecisionAtK      float64  `json:"precision_at_k"`
	MRR               float64  `json:"mrr"`
	SymbolHits        []string `json:"symbol_hits"`
	SymbolRecall      float64  `json:"symbol_recall"`
	CardHit           bool     `json:"card_hit"`
}

// ProjectInfo 汇总一个档位的索引规模。
type ProjectInfo struct {
	Project       string `json:"project"`
	Source        string `json:"source"`
	RepoRoot      string `json:"repo_root"`
	FilesIndexed  int    `json:"files_indexed"`
	DocsIndexed   int    `json:"docs_indexed"`
	CardsWritten  int    `json:"cards_written"`
	QuestionCount int    `json:"question_count"`
}

// RelationDetail 是单条结构关系的核对结果。
type RelationDetail struct {
	Project      string `json:"project"`
	ID           string `json:"id"`
	From         string `json:"from"`
	To           string `json:"to"`
	Type         string `json:"type"`
	SourcePath   string `json:"source_path"`
	Matched      bool   `json:"matched"`
	EvidenceType string `json:"evidence_type,omitempty"`
	Confidence   string `json:"confidence,omitempty"`
	Observed     string `json:"observed,omitempty"`
}

// RelationResult 是结构关系准确率汇总。
type RelationResult struct {
	TotalExpected                int              `json:"total_expected"`
	Matched                      int              `json:"matched"`
	Accuracy                     float64          `json:"accuracy"`
	NonStaticConfirmedViolations int              `json:"non_static_confirmed_violations"`
	Details                      []RelationDetail `json:"details"`
}

// ContextRelationDetail 是上下文关系段单次查询结果。
type ContextRelationDetail struct {
	Project  string   `json:"project"`
	ID       string   `json:"id"`
	Query    string   `json:"query"`
	Expected []string `json:"expected"`
	Returned []string `json:"returned"`
	Matched  int      `json:"matched"`
	Note     string   `json:"note,omitempty"`
}

// ContextRelationResult 是上下文关系段命中汇总。
type ContextRelationResult struct {
	TotalExpected int                     `json:"total_expected"`
	Matched       int                     `json:"matched"`
	HitRate       float64                 `json:"hit_rate"`
	Details       []ContextRelationDetail `json:"details"`
}

// IncrementalCheck 是增量索引正确率的一项检查。
type IncrementalCheck struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

// KnownLimitation 单列已知限制，不计入正确率分母。
type KnownLimitation struct {
	Name       string `json:"name"`
	Reproduced bool   `json:"reproduced"`
	Detail     string `json:"detail"`
}

// IncrementalResult 汇总增量索引正确率。
type IncrementalResult struct {
	Checks           []IncrementalCheck `json:"checks"`
	Passed           int                `json:"passed"`
	Total            int                `json:"total"`
	CorrectRate      float64            `json:"correct_rate"`
	KnownLimitations []KnownLimitation  `json:"known_limitations"`
}

// CrossProjectCheck 是跨项目专项检查。
type CrossProjectCheck struct {
	Name      string `json:"name"`
	Target    string `json:"target_project"`
	Query     string `json:"query"`
	Passed    bool   `json:"passed"`
	WrongHits int    `json:"wrong_hits"`
	Observed  string `json:"observed"`
}

// CrossProjectResult 汇总跨项目错误命中。
type CrossProjectResult struct {
	SharedProjects          []string            `json:"shared_datadir_projects"`
	SharedDataDirViolations []string            `json:"shared_datadir_violations"`
	DedicatedChecks         []CrossProjectCheck `json:"dedicated_checks"`
	DedicatedWrongHits      int                 `json:"dedicated_wrong_hits"`
	TotalWrongHits          int                 `json:"total_wrong_hits"`
}

// DefectCheck 刻画一个已知检索缺陷当前是否复现。
type DefectCheck struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Expected   string `json:"expected"`
	Observed   string `json:"observed"`
	Reproduced bool   `json:"reproduced"`
}

// Report 是写入 test/retrieval/out/report.json 的完整报告。
type Report struct {
	GeneratedAt       string                        `json:"generated_at"`
	RepoRoot          string                        `json:"repo_root"`
	Projects          []ProjectInfo                 `json:"projects"`
	Aggregate         map[string]float64            `json:"aggregate"`
	PerProject        map[string]map[string]float64 `json:"per_project"`
	PerStyle          map[string]map[string]float64 `json:"per_style"`
	PerQuestion       []QuestionResult              `json:"per_question"`
	AdditionalMetrics map[string]float64            `json:"additional_metrics"`
	CrossProject      CrossProjectResult            `json:"cross_project"`
	StructureRelation RelationResult                `json:"structure_relation"`
	ContextRelations  ContextRelationResult         `json:"context_relations"`
	Incremental       IncrementalResult             `json:"incremental"`
	KnownDefects      []DefectCheck                 `json:"known_defects"`
	CorpusLimitations []DefectCheck                 `json:"corpus_limitations"`
	Baseline          map[string]float64            `json:"baseline"`
	Targets           map[string]float64            `json:"targets"`
	Notes             []string                      `json:"notes"`
}
