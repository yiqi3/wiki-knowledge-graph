package mcp

import (
	"container/list"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"repo-wiki/internal/storage"
)

// 每个服务有独立配置。完整请求保留符号大小写、任务类型、范围和预算，防止不同问题复用结果。
type contextKey struct {
	Project, Workspace string
	Input              contextInput
	Revision           storage.Revision
}
type cacheEntry struct {
	key  contextKey
	text string
}
type contextCache struct {
	mu    sync.Mutex
	items map[contextKey]*list.Element
	order list.List
	bytes int
	hits  int
}

func (c *contextCache) get(k contextKey) *mcp.CallToolResult {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.items[k]
	if e == nil {
		return nil
	}
	c.hits++
	c.order.MoveToFront(e)
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: e.Value.(cacheEntry).text}}}
}

func (c *contextCache) put(k contextKey, text string) {
	if c == nil || len(k.Input.Query)+len(k.Input.TaskType)+len(k.Input.Scope) > 4096 || len(text) > 128<<10 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.items == nil {
		c.items = map[contextKey]*list.Element{}
	}
	if c.items[k] != nil {
		return
	}
	c.bytes += len(text)
	c.items[k] = c.order.PushFront(cacheEntry{k, text})
	for len(c.items) > 128 || c.bytes > 8<<20 {
		old := c.order.Remove(c.order.Back()).(cacheEntry)
		c.bytes -= len(old.text)
		delete(c.items, old.key)
	}
}
