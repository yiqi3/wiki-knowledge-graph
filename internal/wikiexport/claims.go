package wikiexport

import (
	"regexp"
	"strconv"
	"strings"
)

// 静态片段没有逃逸分析或运行测量数据。只拦截明确的性能断言，保留否定和待核验的限定。
var unfoundedCost = regexp.MustCompile(`高性能|低依赖|零分配|零开销|在栈上|用栈上|栈上分配|分配在堆上|只分配|仅分配|(?:性能|耗时|开销|成本)(?:瓶颈|主要来自|主要在)|必然复用|不会扩容`)
var uncertainCost = regexp.MustCompile(`无法|未能|不能|不足以|不保证|待验证|未证明|不代表|是否|不确定|不能据此|有待|需验证`)

func (doc *article) flagged() string {
	var ids []string
	for i, s := range doc.Sections {
		for _, part := range strings.FieldsFunc(s.Text, func(r rune) bool { return strings.ContainsRune("。；，！？", r) }) {
			if unfoundedCost.MatchString(part) && !uncertainCost.MatchString(part) {
				ids = append(ids, strconv.Itoa(i+1))
				break
			}
		}
	}
	return strings.Join(ids, ",")
}
