// harness 定义评测环境类型及查询、读卡等公共辅助。
package quality

import (
	"context"
	"errors"

	ctxeng "repo-wiki/internal/context"
	"repo-wiki/internal/lifecycle"
	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

// Env 是一个已注册、已索引、可选写入测试知识卡的临时项目环境。
type Env struct {
	Key      string
	RepoRoot string
	DataDir  string
	Registry *storage.Registry
	Store    *storage.Store
	Project  storage.Project
	Files    int
	Docs     int
	Cards    int
	cleanups []func()
}

// Close 按逆序清理临时目录与数据库连接。
func (e *Env) Close() {
	for i := len(e.cleanups) - 1; i >= 0; i-- {
		e.cleanups[i]()
	}
}

// CountDocs 读取当前文档总数，供索引规模核对。
func (e *Env) CountDocs() (int, error) {
	docs, err := e.Store.ListDocs()
	if err != nil {
		return 0, err
	}
	return len(docs), nil
}

func writeCard(store *storage.Store, c CardSpec) error {
	if store == nil {
		return errors.New("存储未打开")
	}
	status := c.Status
	if status == "" {
		status = model.StatusPending
	}
	out, err := lifecycle.WriteKnowledge(store, lifecycle.WriteInput{
		DocKey: c.DocKey, Path: c.Path, Kind: c.Kind, Title: c.Title, Body: c.Body,
		Status: status, Basis: c.Basis, Module: c.Module, Symbols: c.Symbols,
		SourceFiles: c.SourceFiles, Actor: "evaluator",
	}, "")
	if err != nil {
		return err
	}
	if !out.Written {
		return errors.New("知识卡未写入：" + out.Note)
	}
	return nil
}

// Ask 走 kb_context 同款路径：上下文引擎 + 项目存储，默认最多 5 条。
func (e *Env) Ask(query string, relations bool) (ctxeng.Response, error) {
	eng := ctxeng.New(e.Store, ctxeng.DefaultOptions())
	return eng.Build(context.Background(), ctxeng.Request{Query: query, IncludeRelations: relations})
}

// DocByPath 返回项目的文档路径到文档映射，供符号命中核对。
func (e *Env) DocByPath() (map[string]model.Doc, error) {
	docs, err := e.Store.ListDocs()
	if err != nil {
		return nil, err
	}
	out := make(map[string]model.Doc, len(docs))
	for _, d := range docs {
		out[d.Path] = d
	}
	return out, nil
}

// NodesByID 返回节点 ID 到节点的映射，供关系边名称还原。
func (e *Env) NodesByID() (map[string]model.GraphNode, error) {
	nodes, err := e.Store.ListGraphNodes()
	if err != nil {
		return nil, err
	}
	out := make(map[string]model.GraphNode, len(nodes))
	for _, n := range nodes {
		out[n.ID] = n
	}
	return out, nil
}

// EdgeKey 把一条边转成便于比对的文本，供日志与明细展示。
func EdgeKey(from, to, relType, sourcePath string, line int) string {
	return from + "->" + to + "|" + relType + "|" + sourcePath + "|" + itoa(line)
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
