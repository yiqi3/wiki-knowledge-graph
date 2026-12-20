package graph

import (
	"path"

	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
	"repo-wiki/internal/storage"
)

func applyBuildScopes(store *storage.Store, analyses []*fileAnalysis, existing, newNodes []model.GraphNode, edges []model.GraphEdge) ([]model.GraphEdge, error) {
	added := []storage.GraphBuild{}
	seen := map[string]bool{}
	for _, fa := range analyses {
		if fa.language == "go" && !seen[fa.path] && (fa.scope.Condition != "" || fa.scope.Ignored) {
			added = append(added, storage.GraphBuild{Path: fa.path, Condition: fa.scope.Condition, Ignored: fa.scope.Ignored})
			seen[fa.path] = true
		}
	}
	if err := store.SaveGraphBuilds(added); err != nil {
		return nil, err
	}
	m, err := store.GraphBuilds()
	if err != nil {
		return nil, err
	}
	return filterBuildCalls(edges, append(existing, newNodes...), m), nil
}

// 统一处理本轮新调用和由缓存恢复的旧调用，定义始终保留以支持跨平台检索。
func filterBuildCalls(edges []model.GraphEdge, nodes []model.GraphNode, scopes map[string]storage.GraphBuild) []model.GraphEdge {
	goFiles := map[string]string{}
	for _, n := range nodes {
		if n.Language == "go" {
			goFiles[n.ID] = n.Path
		}
	}
	compatible := map[[2]string]bool{}
	out := edges[:0]
	for _, edge := range edges {
		if dst := goFiles[edge.Dst]; edge.RelType == RelCalls && dst != "" {
			src := edge.SourcePath
			if retrieval.IsTestPath(dst) && (!retrieval.IsTestPath(src) || path.Dir(src) != path.Dir(dst)) {
				continue
			}
			a, b := scopes[src], scopes[dst]
			if a.Ignored || b.Ignored {
				continue
			}
			key := [2]string{a.Condition, b.Condition}
			ok, seen := compatible[key]
			if !seen {
				ok = overlap(key)
				compatible[key] = ok
			}
			if !ok {
				continue
			}
		}
		out = append(out, edge)
	}
	return out
}
