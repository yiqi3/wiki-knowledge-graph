package context

import (
	"context"
	"testing"

	"repo-wiki/internal/model"
)

// 口语多词查空后应能回落到覆盖过半个词的文件；只有通用词的查询不能命中。
func TestRelaxedQueryFallback(t *testing.T) {
	e := New(queryTestStore(), DefaultOptions())
	resp, err := e.Build(context.Background(), Request{Query: "支付签名参数排序拼接怎么做"})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Knowledge) == 0 {
		t.Fatal("口语多词查询应回落到相关知识")
	}
	found := false
	for _, item := range resp.Knowledge {
		if item.Path == "internal/payment/sign.go" {
			found = true
		}
	}
	if !found {
		t.Fatalf("应命中签名实现，实际 %v", pathsOf(resp))
	}
}

// 带混合大小写或下划线的标识符在回退里必须命中，不能凭泛词凑结果。
func TestRelaxedQueryRequiresIdentifier(t *testing.T) {
	e := New(queryTestStore(), DefaultOptions())
	resp, err := e.Build(context.Background(), Request{Query: "支付签名 MissingSymbolXYZ 在哪儿"})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Knowledge) != 0 {
		t.Fatalf("不存在的符号不应命中: %v", pathsOf(resp))
	}
}

// queryTestStore 按 AND 语义模拟全文检索，供通用回退测试使用。
func queryTestStore() tokenStore {
	doc := func(path string, tokens ...string) tokenDoc {
		return tokenDoc{hit: model.DocHit{Key: "file:" + path, Kind: "file", Path: path, Title: path, Snippet: "片段", Score: 5}, tokens: tokens}
	}
	return tokenStore{docs: []tokenDoc{
		doc("internal/payment/sign.go", "支付", "签名", "sign", "参数", "排序", "拼接", "hmac"),
		doc("internal/payment/notify.go", "支付", "回调", "notify"),
		doc("docs/notes.md", "签名", "说明"),
	}}
}
