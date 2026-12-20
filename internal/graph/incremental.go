package graph

import (
	"errors"
	"strings"

	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

// IncrementalSummary 汇总一次增量图谱解析的结果；Nodes 与 Edges 是应用后的图谱总数。
type IncrementalSummary struct {
	FilesAnalyzed int `json:"files_analyzed"`
	FilesSkipped  int `json:"files_skipped"`
	FilesRemoved  int `json:"files_removed"`
	Nodes         int `json:"nodes"`
	Edges         int `json:"edges"`
}

// IncrementalIndex 只清理并重解析变化的文件，不清空整张图谱。
// 限制：未变文件里对被改符号的调用边不会重算，符号改名或删除后这些边可能过期。
func IncrementalIndex(store *storage.Store, repoRoot string, changed []model.FileEntry, removedPaths []string) (IncrementalSummary, error) {
	summary := IncrementalSummary{FilesRemoved: len(removedPaths)}
	if store == nil {
		return summary, errors.New("存储未初始化")
	}
	if strings.TrimSpace(repoRoot) == "" {
		return summary, errors.New("仓库根不能为空")
	}
	if len(changed) == 0 && len(removedPaths) == 0 {
		return IncrementalSummary{}, nil
	}
	paths := make([]string, 0, len(removedPaths)+len(changed))
	for _, p := range removedPaths {
		paths = append(paths, p)
	}
	for _, f := range changed {
		paths = append(paths, f.Path)
	}
	if err := store.DeleteGraphByPaths(paths); err != nil {
		return summary, err
	}
	// 清掉旧版本后再读取剩余节点，作为未变文件的符号索引。
	existing, err := store.ListGraphNodes()
	if err != nil {
		return summary, err
	}
	analyzer := NewAnalyzer()
	defer analyzer.Close()
	analyses, newNodes, newEdges, analyzed, skipped := analyzeChanged(analyzer, repoRoot, changed)
	summary.FilesAnalyzed = analyzed
	summary.FilesSkipped = skipped
	newEdges = append(newEdges, linkIncrementalCalls(analyses, existing, newNodes)...)
	newNodes = dedupeNodes(newNodes)
	newEdges = dedupeEdges(newEdges)
	if err := store.UpsertGraphNodes(newNodes); err != nil {
		return summary, err
	}
	if err := store.UpsertGraphEdges(newEdges); err != nil {
		return summary, err
	}
	nodes, err := store.ListGraphNodes()
	if err != nil {
		return summary, err
	}
	edges, err := store.ListGraphEdges()
	if err != nil {
		return summary, err
	}
	summary.Nodes = len(nodes)
	summary.Edges = len(edges)
	return summary, nil
}

// analyzeChanged 只解析变化文件，单文件失败只计数不中断。
func analyzeChanged(analyzer *Analyzer, repoRoot string, changed []model.FileEntry) ([]*fileAnalysis, []model.GraphNode, []model.GraphEdge, int, int) {
	analyses := make([]*fileAnalysis, 0, len(changed))
	nodes := make([]model.GraphNode, 0)
	edges := make([]model.GraphEdge, 0)
	analyzed, skipped := 0, 0
	for _, f := range changed {
		fa, ok := analyzeUserFile(analyzer, repoRoot, f)
		if !ok {
			skipped++
			continue
		}
		analyses = append(analyses, fa)
		nodes = append(nodes, fa.nodes...)
		edges = append(edges, fa.edges...)
		analyzed++
	}
	return analyses, nodes, edges, analyzed, skipped
}

// linkIncrementalCalls 用未变节点加新节点构成符号索引，只解析变化文件的调用边。
func linkIncrementalCalls(analyses []*fileAnalysis, existing, newNodes []model.GraphNode) []model.GraphEdge {
	if len(analyses) == 0 {
		return nil
	}
	all := make([]model.GraphNode, 0, len(existing)+len(newNodes))
	all = append(all, existing...)
	all = append(all, newNodes...)
	index := indexSymbols(dedupeNodes(all))
	edges := make([]model.GraphEdge, 0)
	for _, fa := range analyses {
		edges = append(edges, resolveCalls(fa.calls, fa.language, fa.path, index[fa.language])...)
	}
	return edges
}
