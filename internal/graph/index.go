package graph

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"repo-wiki/internal/model"
	"repo-wiki/internal/security"
	"repo-wiki/internal/storage"
)

// MaxSourceBytes 是单文件解析上限，超过视为过大跳过。
const MaxSourceBytes = 1 << 20

// IndexSummary 汇总一次索引写入的结果与能力边界。
type IndexSummary struct {
	FilesAnalyzed   int              `json:"files_analyzed"`
	FilesSkipped    int              `json:"files_skipped"`
	Nodes           int              `json:"nodes"`
	Edges           int              `json:"edges"`
	CapabilityNotes []CapabilityNote `json:"capability_notes"`
}

// IndexProject 清空并重建项目图谱；单个文件失败只计数不中断整个流程。
func IndexProject(store *storage.Store, repoRoot string, files []model.FileEntry) (IndexSummary, error) {
	summary := IndexSummary{CapabilityNotes: CapabilityNotes()}
	if store == nil {
		return summary, errors.New("存储未初始化")
	}
	if strings.TrimSpace(repoRoot) == "" {
		return summary, errors.New("仓库根不能为空")
	}
	if err := store.ClearGraph(); err != nil {
		return summary, err
	}
	analyzer := NewAnalyzer()
	defer analyzer.Close()
	nodes := make([]model.GraphNode, 0)
	edges := make([]model.GraphEdge, 0)
	analyses := make([]*fileAnalysis, 0)
	for _, f := range files {
		fa, ok := analyzeUserFile(analyzer, repoRoot, f)
		if !ok {
			summary.FilesSkipped++
			continue
		}
		analyses = append(analyses, fa)
		nodes = append(nodes, fa.nodes...)
		edges = append(edges, fa.edges...)
		summary.FilesAnalyzed++
	}
	index := indexSymbols(nodes)
	for _, fa := range analyses {
		edges = append(edges, resolveCalls(fa.calls, fa.language, fa.path, index[fa.language])...)
	}
	nodes = dedupeNodes(nodes)
	edges = dedupeEdges(edges)
	if err := store.UpsertGraphNodes(nodes); err != nil {
		return summary, err
	}
	if err := store.UpsertGraphEdges(edges); err != nil {
		return summary, err
	}
	summary.Nodes = len(nodes)
	summary.Edges = len(edges)
	return summary, nil
}

// analyzeUserFile 做路径逃逸、大小、二进制与解析校验；任一不满足都返回 false 跳过。
func analyzeUserFile(analyzer *Analyzer, repoRoot string, f model.FileEntry) (*fileAnalysis, bool) {
	if lang, _ := normalizeLanguage(f.Path, f.Language); lang == "" {
		return nil, false
	}
	target, err := security.ResolveInside(repoRoot, filepath.FromSlash(f.Path))
	if err != nil {
		return nil, false
	}
	info, err := os.Stat(target)
	if err != nil || !info.Mode().IsRegular() || info.Size() > MaxSourceBytes {
		return nil, false
	}
	data, err := os.ReadFile(target)
	if err != nil || bytes.IndexByte(data, 0) >= 0 {
		return nil, false
	}
	rel := filepath.ToSlash(filepath.Clean(filepath.FromSlash(f.Path)))
	fa, err := analyzer.analyze(rel, data, f.Language)
	if err != nil {
		return nil, false
	}
	return fa, true
}
