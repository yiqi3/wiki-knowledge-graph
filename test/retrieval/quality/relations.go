// relations 核对结构关系准确率与上下文关系段命中率。
package quality

import (
	"fmt"
	"sort"

	"repo-wiki/internal/model"
)

// evalStructureRelations 对照题目集标注的 calls 边，核对证据字段是否齐全。
func evalStructureRelations(env *Env, qs QuestionSet) (RelationResult, error) {
	nodes, err := env.NodesByID()
	if err != nil {
		return RelationResult{}, err
	}
	edges, err := env.Store.ListGraphEdges()
	if err != nil {
		return RelationResult{}, err
	}
	res := RelationResult{TotalExpected: len(qs.Relations), Details: []RelationDetail{}}
	for _, spec := range qs.Relations {
		d := RelationDetail{Project: qs.Project, ID: spec.ID, From: spec.FromSymbol, To: spec.ToSymbol, Type: spec.Type, SourcePath: spec.SourcePath}
		for _, e := range edges {
			if edgeMatches(e, nodes, spec) {
				d.Matched = true
				d.EvidenceType = e.EvidenceType
				d.Confidence = e.Confidence
				d.Observed = EdgeKey(nodeName(nodes, e.Src), nodeName(nodes, e.Dst), e.RelType, e.SourcePath, e.StartLine)
				break
			}
		}
		if !d.Matched {
			d.Observed = "未匹配到 calls 边（可能目标符号未被索引或同名解析未命中）"
		}
		if d.Matched {
			res.Matched++
		}
		res.Details = append(res.Details, d)
	}
	for _, e := range edges {
		if e.RelType == "calls" && e.Confidence == "confirmed" && e.EvidenceType != "static_analysis" {
			res.NonStaticConfirmedViolations++
		}
	}
	if res.TotalExpected > 0 {
		res.Accuracy = float64(res.Matched) / float64(res.TotalExpected)
	}
	return res, nil
}

func edgeMatches(e model.GraphEdge, nodes map[string]model.GraphNode, spec RelationSpec) bool {
	return e.RelType == spec.Type && e.SourcePath == spec.SourcePath &&
		nodeName(nodes, e.Src) == spec.FromSymbol && nodeName(nodes, e.Dst) == spec.ToSymbol
}

func nodeName(nodes map[string]model.GraphNode, id string) string {
	if n, ok := nodes[id]; ok {
		return n.Name
	}
	return id
}

// evalContextRelations 核对上下文关系段是否给出标注期望的边。
func evalContextRelations(env *Env, qs QuestionSet) (ContextRelationResult, error) {
	nodes, err := env.NodesByID()
	if err != nil {
		return ContextRelationResult{}, err
	}
	res := ContextRelationResult{Details: []ContextRelationDetail{}}
	for _, q := range qs.RelationContextQueries {
		resp, err := env.Ask(q.Query, true)
		if err != nil {
			return ContextRelationResult{}, err
		}
		returned := make([]string, 0)
		for _, it := range resp.Relations.Items {
			id := matchRelationID(qs.Relations, nodeName(nodes, it.From), nodeName(nodes, it.To), it.Type, it.Source)
			if id != "" && !containsPath(returned, id) {
				returned = append(returned, id)
			}
		}
		sort.Strings(returned)
		d := ContextRelationDetail{Project: qs.Project, ID: q.ID, Query: q.Query, Expected: q.ExpectRelationIDs, Returned: returned}
		for _, want := range q.ExpectRelationIDs {
			res.TotalExpected++
			if containsPath(returned, want) {
				d.Matched++
				res.Matched++
			}
		}
		d.Note = fmt.Sprintf("关系段条目=%d gaps=%s", len(resp.Relations.Items), resp.Gaps.Status)
		res.Details = append(res.Details, d)
	}
	if res.TotalExpected > 0 {
		res.HitRate = float64(res.Matched) / float64(res.TotalExpected)
	}
	return res, nil
}

func matchRelationID(specs []RelationSpec, from, to, relType, sourcePath string) string {
	for _, s := range specs {
		if s.FromSymbol == from && s.ToSymbol == to && s.Type == relType && s.SourcePath == sourcePath {
			return s.ID
		}
	}
	return ""
}
