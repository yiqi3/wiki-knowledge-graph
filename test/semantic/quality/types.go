// Package quality 定义独立的语义声明—证据核对基准、评分与报告结构。
package quality

const (
	Supported   = "supported"
	Unsupported = "unsupported"
)

// Categories 是基准必须覆盖的八类声明，顺序固定用于报告分桶。
var Categories = []string{"用途", "输入输出", "边界条件", "零值", "错误处理", "内存分配", "性能断言", "跨章节矛盾"}

// Section 是跨章节核对时引用的其他章节正文，编号从 1 开始。
type Section struct {
	Index int    `json:"index"`
	Text  string `json:"text"`
}

// Evidence 是一条与源码位置绑定的证据片段及本地静态分析事实。
type Evidence struct {
	ID      int    `json:"id"`
	File    string `json:"file"`
	Line    int    `json:"line,omitempty"`
	Code    string `json:"code"`
	Effect  string `json:"effect,omitempty"`
	Package string `json:"package,omitempty"`
	Summary string `json:"summary,omitempty"`
	Entry   string `json:"entry,omitempty"`
	Test    bool   `json:"test,omitempty"`
}

// Case 是一条人工标注的生成声明及其对照证据。
type Case struct {
	ID        string     `json:"id"`
	Category  string     `json:"category"`
	Claim     string     `json:"claim"`
	Section   int        `json:"section"`
	Evidence  []Evidence `json:"evidence"`
	Context   []Section  `json:"context,omitempty"`
	Expected  string     `json:"expected"`
	Rationale string     `json:"rationale"`
}

// Metrics 是二分类命中/误判/漏判汇总；正类为“声明不被支持”。
type Metrics struct {
	Total           int     `json:"total"`
	Correct         int     `json:"correct"`
	Accuracy        float64 `json:"accuracy"`
	SupportedGold   int     `json:"supported_gold"`
	UnsupportedGold int     `json:"unsupported_gold"`
	TruePositives   int     `json:"true_positives"`
	FalsePositives  int     `json:"false_positives"`
	FalseNegatives  int     `json:"false_negatives"`
	TrueNegatives   int     `json:"true_negatives"`
	Precision       float64 `json:"precision"`
	Recall          float64 `json:"recall"`
	F1              float64 `json:"f1"`
}

// CaseResult 保留逐条判定与理由，便于复算和定位漏判。
type CaseResult struct {
	ID        string   `json:"id"`
	Category  string   `json:"category"`
	Section   int      `json:"section"`
	Claim     string   `json:"claim"`
	Expected  string   `json:"expected"`
	Predicted string   `json:"predicted"`
	Correct   bool     `json:"correct"`
	Reasons   []string `json:"reasons"`
}

// Report 是写入 out/report.json 的完整评测报告。
type Report struct {
	GeneratedAt   string             `json:"generated_at"`
	DatasetSHA256 string             `json:"dataset_sha256"`
	Metrics       Metrics            `json:"metrics"`
	PerCategory   map[string]Metrics `json:"per_category"`
	Cases         []CaseResult       `json:"cases"`
	Thresholds    map[string]float64 `json:"thresholds"`
	Notes         []string           `json:"notes"`
}
