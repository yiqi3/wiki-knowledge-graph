package graph

import (
	"context"
	"errors"
	"strings"

	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

// IncrementalSummary 汇总一次增量图谱解析的结果；Nodes 与 Edges 是应用后的图谱总数。
type IncrementalSummary struct {
	ASTHits       int `json:"ast_hits"`
	FilesAnalyzed int `json:"files_analyzed"`
	FilesSkipped  int `json:"files_skipped"`
	FilesRemoved  int `json:"files_removed"`
	Nodes         int `json:"nodes"`
	Edges         int `json:"edges"`
}

// IncrementalIndex 只清理并重解析变化的文件，不清空整张图谱。
// 旧调用边被清理后，通过调用点缓存恢复未变文件对新增或移动定义的引用。
func IncrementalIndex(store *storage.Store, repoRoot string, changed []model.FileEntry, removedPaths []string) (IncrementalSummary, error) {
	summary := IncrementalSummary{FilesRemoved: len(removedPaths)}
	if store == nil {
		return summary, errors.New("存储未初始化")
	}
	if strings.TrimSpace(repoRoot) == "" {
		return summary, errors.New("仓库根不能为空")
	}
	err := store.Transaction(func(view *storage.Store) error {
		module := ReadModule(repoRoot)
		changed, err := moduleChanges(view, module, changed, removedPaths)
		if err != nil || len(changed)+len(removedPaths) == 0 {
			return err
		}
		return updateGraph(view, repoRoot, module, changed, removedPaths, &summary)
	})
	return summary, err
}

func updateGraph(store *storage.Store, repoRoot, module string, changed []model.FileEntry, removedPaths []string, summary *IncrementalSummary) error {
	paths := make([]string, 0, len(removedPaths)+len(changed))
	for _, p := range removedPaths {
		paths = append(paths, p)
	}
	for _, f := range changed {
		paths = append(paths, f.Path)
	}
	if err := store.DeleteGraphByPaths(paths); err != nil {
		return err
	}
	// 清掉旧版本后再读取剩余节点，作为未变文件的符号索引。
	existing, err := store.ListGraphNodes()
	if err != nil {
		return err
	}
	analyzer := NewAnalyzer()
	analyzer.module = module
	analyzer.cache, analyzer.ctx, analyzer.namespace = syntaxTrees, store.Context(), store.CacheNamespace()
	defer analyzer.Close()
	analyses, newNodes, newEdges, analyzed, skipped := analyzeChanged(store.Context(), analyzer, repoRoot, changed)
	if err := store.Context().Err(); err != nil {
		return err
	}
	summary.ASTHits = analyzer.hits
	summary.FilesAnalyzed = analyzed
	summary.FilesSkipped = skipped
	newNodes = dedupeNodes(newNodes)
	if len(existing) > 0 {
		cached, err := incomingCalls(store, existing, newNodes)
		if err != nil {
			return err
		}
		newEdges = append(newEdges, cached...)
	}
	newEdges = append(newEdges, linkIncrementalCalls(analyses, existing, newNodes)...)
	if err := store.UpsertGraphNodes(newNodes); err != nil {
		return err
	}
	newEdges, err = applyBuildScopes(store, analyses, existing, newNodes, newEdges)
	if err != nil {
		return err
	}
	if err := saveCalls(store, analyses); err != nil {
		return err
	}
	if err := store.UpsertGraphEdges(dedupeEdges(newEdges)); err != nil {
		return err
	}
	summary.Nodes, summary.Edges, err = store.GraphCounts()
	return err
}

// analyzeChanged 只解析变化文件，单文件失败只计数不中断。
func analyzeChanged(ctx context.Context, analyzer *Analyzer, repoRoot string, changed []model.FileEntry) ([]*fileAnalysis, []model.GraphNode, []model.GraphEdge, int, int) {
	analyses := make([]*fileAnalysis, 0, len(changed))
	nodes := make([]model.GraphNode, 0)
	edges := make([]model.GraphEdge, 0)
	analyzed, skipped := 0, 0
	for _, f := range changed {
		if ctx.Err() != nil {
			break
		}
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
