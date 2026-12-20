package graph

import (
	"container/list"
	"crypto/sha256"
	"sync"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

// 语法树不保存路径。命中后仍按当前文件路径重新抽取符号和调用，避免移动文件留下旧节点。
type treeKey struct {
	namespace, grammar string
	digest             [32]byte
}

type cachedTree struct {
	key   treeKey
	tree  *sitter.Tree
	nodes int
}

type treeCache struct {
	mu                          sync.Mutex
	entries                     map[treeKey]*list.Element
	order                       list.List
	nodes, maxEntries, maxNodes int
}

var syntaxTrees = newTreeCache(128, 200000)

func newTreeCache(entries, nodes int) *treeCache {
	return &treeCache{entries: make(map[treeKey]*list.Element), maxEntries: entries, maxNodes: nodes}
}

// Tree-sitter 需要每个使用者独立持有树副本。淘汰时只释放缓存自己的引用。
func (c *treeCache) get(k treeKey) *sitter.Tree {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.entries[k]; e != nil {
		c.order.MoveToFront(e)
		return e.Value.(cachedTree).tree.Clone()
	}
	return nil
}

func (c *treeCache) put(k treeKey, tree *sitter.Tree) {
	n := int(tree.RootNode().DescendantCount())
	if n > c.maxNodes {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries[k] != nil {
		return
	}
	c.entries[k] = c.order.PushFront(cachedTree{k, tree.Clone(), n})
	c.nodes += n
	for c.order.Len() > c.maxEntries || c.nodes > c.maxNodes {
		v := c.order.Remove(c.order.Back()).(cachedTree)
		c.nodes -= v.nodes
		delete(c.entries, v.key)
		v.tree.Close()
	}
}

func (a *Analyzer) cachedParse(grammar string, source []byte) (*sitter.Tree, error) {
	if a.cache == nil {
		return a.parse(grammar, source)
	}
	if err := a.ctx.Err(); err != nil {
		return nil, err
	}
	key := treeKey{a.namespace, grammar, sha256.Sum256(source)}
	if tree := a.cache.get(key); tree != nil {
		a.hits++
		return tree, nil
	}
	tree, err := a.parse(grammar, source)
	if err == nil && tree.RootNode() != nil && !tree.RootNode().HasError() {
		a.cache.put(key, tree)
	}
	return tree, err
}
