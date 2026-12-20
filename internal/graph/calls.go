package graph

import (
	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

func saveCalls(store *storage.Store, analyses []*fileAnalysis) error {
	var sites []storage.CallSite
	for _, fa := range analyses {
		for _, c := range fa.calls {
			sites = append(sites, storage.CallSite{Mode: c.mode, Caller: c.callerID, Callee: c.callee, Line: c.line, EndLine: c.endLine, TargetDir: c.targetDir})
		}
	}
	return store.SaveCallSites(sites)
}

// 旧调用点只需连接新节点。若调用方文件已有同名定义，全量解析也会优先采用本地定义。
func incomingCalls(store *storage.Store, existing, added []model.GraphNode) ([]model.GraphEdge, error) {
	local := make(map[[3]string]bool)
	for _, n := range existing {
		if n.Kind == KindSymbol {
			local[[3]string{n.Language, n.Path, n.Name}] = true
		}
	}
	index := indexSymbols(added)
	seen := make(map[[2]string]bool)
	var edges []model.GraphEdge
	for _, n := range added {
		key := [2]string{n.Language, n.Name}
		if n.Kind != KindSymbol || seen[key] {
			continue
		}
		seen[key] = true
		calls, err := store.CallSitesFor(n.Name, n.Language)
		if err != nil {
			return nil, err
		}
		for _, site := range calls {
			if site.TargetDir == "" && local[[3]string{site.Language, site.Path, site.Callee}] {
				continue
			}
			ref := callRef{mode: site.Mode, callerID: site.Caller, callee: site.Callee, line: site.Line, endLine: site.EndLine, targetDir: site.TargetDir}
			edges = append(edges, resolveCalls([]callRef{ref}, site.Language, site.Path, index[site.Language])...)
		}
	}
	return edges, nil
}
