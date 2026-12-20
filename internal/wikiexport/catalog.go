// Package wikiexport 从工作区快照生成离线文档，所有导出物与知识库状态分离。
package wikiexport

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"repo-wiki/internal/graph"
	"repo-wiki/internal/model"
	"repo-wiki/internal/security"
	"repo-wiki/internal/storage"
)

type source struct {
	facts  []allocationFact
	resets []int
	model.FileEntry
	Build   graph.BuildScope
	flow    *flowFile
	quick   quickFile
	Lines   int
	Test    bool
	Symbols []model.GraphNode
	Imports []string
	Summary string
	Guards  []string
	samples []snippet
}
type call struct {
	From, To model.GraphNode
	Line     int
}
type unit struct {
	directory       string
	architecture    string
	modulePath      string
	bridges         []bridge
	ID, Title       string
	Files           []*source
	Calls, Incoming []call
	Dependencies    []string
	article         *article
	excerpts        []snippet
}
type catalog struct {
	overview *overviewPlan
	Units    []*unit
	Whole    unit
	Inputs   map[string]string
	Graph    struct {
		Nodes []model.GraphNode `json:"nodes"`
		Edges []model.GraphEdge `json:"edges"`
	}
}

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func readSources(a *goAudit, root string, files []model.FileEntry) ([]*source, error) {
	out := make([]*source, 0, len(files))
	for _, f := range files {
		if !utf8.ValidString(f.Path) || strings.ContainsAny(f.Path, "\\:") || strings.IndexFunc(f.Path, unicode.IsControl) >= 0 {
			return nil, errors.New("源码路径不能安全表示")
		}
		data, ok := security.ReadSource(root, f.Path)
		if !ok || digest(data) != f.Hash {
			return nil, errors.New("源码已变化、不可读或过大，请检查扫描范围")
		}
		lines := bytes.Count(data, []byte{'\n'})
		if len(data) > 0 && data[len(data)-1] != '\n' {
			lines++
		}
		s := &source{FileEntry: f, Lines: lines, Build: graph.GoScope(f.Path, data)}
		s.Test = s.Build.Test
		s.prepareSource(a, data)
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil, errors.New("当前工作区没有可导出的文件")
	}
	return out, nil
}

// 在同一个短事务内读取文件和图谱，模型请求与磁盘输出不得占用数据库锁。
func snapshot(s *storage.Store, root string, files []model.FileEntry, writing bool) (*catalog, error) {
	c := &catalog{Inputs: map[string]string{}}
	err := s.Transaction(func(tx *storage.Store) error {
		indexed, err := tx.ListFiles()
		if err != nil || !slices.EqualFunc(files, indexed, func(a, b model.FileEntry) bool { return a.Path == b.Path && a.Hash == b.Hash }) {
			return errors.New("索引与源码不一致，请重新构建")
		}
		c.Graph.Nodes, err = tx.ListGraphNodes()
		if err != nil {
			return err
		}
		c.Graph.Edges, err = tx.ListGraphEdges()
		return err
	})
	if err != nil {
		return nil, errors.New("快照读取失败或源码与索引不一致，请重新构建")
	}
	a := newAudit(graph.ReadModule(root))
	sources, err := readSources(a, root, files)
	if err != nil {
		return nil, err
	}
	c.Whole = unit{ID: "project", Title: "项目概述", Files: sources, modulePath: a.module}
	c.Units = group(sources)
	if writing {
		a.prepare(c)
		balance(c.Units)
	}
	for _, f := range sources {
		c.Inputs[f.Path] = f.Hash
	}
	a.check()
	for _, f := range sources {
		f.resets = a.appendSites[f.Path]
	}
	a.prepareQuick(c)
	if err = c.link(a); err != nil {
		return nil, err
	}
	if writing {
		c.traceAllocations(a)
	}
	return c, nil
}

// 目录优先，过大的目录按有序清单均分，避免尾组只有一个文件。
func group(files []*source) []*unit {
	dirs := map[string][]*source{}
	for _, f := range files {
		dir := path.Dir(f.Path)
		dirs[dir] = append(dirs[dir], f)
	}
	var out []*unit
	for _, dir := range slices.Sorted(maps.Keys(dirs)) {
		list := dirs[dir]
		n := (len(list) + 11) / 12
		for i := 0; i < n; i++ {
			title := dir
			if dir == "." {
				title = "根目录"
			}
			if n > 1 {
				title += fmt.Sprintf(" · %d", i+1)
			}
			id := "m-" + digest([]byte(fmt.Sprintf("%s\x00%d", dir, i)))[:16]
			out = append(out, &unit{ID: id, Title: title, Files: list[i*len(list)/n : (i+1)*len(list)/n]})
		}
	}
	return out
}

func (c *catalog) link(audit *goAudit) error {
	byFile := map[string]*source{}
	owners := map[string]*unit{}
	for _, m := range c.Units {
		for _, f := range m.Files {
			byFile[f.Path] = f
			owners[f.Path] = m
		}
	}
	nodes := map[string]model.GraphNode{}
	for _, n := range c.Graph.Nodes {
		f := byFile[n.Path]
		if f == nil || n.StartLine < 1 || n.EndLine < n.StartLine || n.EndLine > f.Lines+1 {
			return errors.New("图谱节点与文件范围不一致")
		}
		if n.Kind == "symbol" {
			if n.StartLine > f.Lines {
				return errors.New("符号位置超出文件范围")
			}
			f.Symbols = append(f.Symbols, n)
		}
		nodes[n.ID] = n
	}
	for _, f := range c.Whole.Files {
		slices.SortStableFunc(f.Symbols, func(a, b model.GraphNode) int { return cmp.Compare(a.StartLine, b.StartLine) })
	}
	// 数据库自增编号和写入时间与关系本身无关，增量后统一按证据排序。
	slices.SortFunc(c.Graph.Edges, func(a, b model.GraphEdge) int {
		return cmp.Or(cmp.Compare(a.SourcePath, b.SourcePath), cmp.Compare(a.StartLine, b.StartLine), cmp.Compare(a.Src, b.Src), cmp.Compare(a.Dst, b.Dst), cmp.Compare(a.EndLine, b.EndLine))
	})
	edges := c.Graph.Edges[:0]
	for _, e := range c.Graph.Edges {
		if e.EvidenceType != "static_analysis" || e.Confidence != "static" || (e.RelType != "defines" && e.RelType != "calls") {
			continue
		}
		a, b := nodes[e.Src], nodes[e.Dst]
		if a.ID == "" || b.ID == "" || a.Path != e.SourcePath || e.StartLine < 1 || e.StartLine > byFile[a.Path].Lines {
			return errors.New("图谱边缺少有效来源")
		}
		if e.RelType == graph.RelCalls && !audit.permits(e, b) {
			continue
		}
		if f := byFile[a.Path].flow; e.RelType == graph.RelCalls && f != nil && f.site(&call{a, b, e.StartLine}) == nil {
			continue
		}
		e.ID = int64(len(edges) + 1)
		e.CreatedAt = ""
		edges = append(edges, e)
		if e.RelType == "calls" {
			c.record(owners, call{a, b, e.StartLine})
		}
	}
	c.Graph.Edges = edges
	for _, m := range c.Units {
		slices.Sort(m.Dependencies)
		m.Dependencies = slices.Compact(m.Dependencies)
	}
	return nil
}

func (c *catalog) record(owners map[string]*unit, edge call) {
	a, b := owners[edge.From.Path], owners[edge.To.Path]
	c.Whole.Calls = append(c.Whole.Calls, edge)
	a.Calls = append(a.Calls, edge)
	if a != b {
		a.Dependencies = append(a.Dependencies, b.ID)
		b.Incoming = append(b.Incoming, edge)
	}
}
