// rollback_test 覆盖版本保存与回滚。
package lifecycle

import (
	"strings"
	"testing"

	"repo-wiki/internal/model"
)

func TestWriteSavesVersionsAndRollback(t *testing.T) {
	s := newStore(t)
	if _, err := WriteKnowledge(s, WriteInput{DocKey: "card:v", Kind: "card", Title: "版本一", Body: "第一版正文", Status: model.StatusVerified, SourceFiles: []string{"a.go"}, Basis: "读源码"}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteKnowledge(s, WriteInput{DocKey: "card:v", Kind: "card", Title: "版本二", Body: "第二版正文", Status: model.StatusVerified, SourceFiles: []string{"a.go"}, Basis: "a.go 已更新，读新源码确认"}, ""); err != nil {
		t.Fatal(err)
	}
	versions, err := s.ListDocVersions("card:v")
	if err != nil || len(versions) < 2 {
		t.Fatalf("应保存两个历史版本: %v %+v", err, versions)
	}
	out, err := Rollback(s, "card:v", 1)
	if err != nil || !out.Written {
		t.Fatalf("回滚应成功: %v %+v", err, out)
	}
	docs, _ := s.ListDocs()
	if len(docs) != 1 || !strings.Contains(docs[0].Body, "第一版正文") {
		t.Fatalf("正文应恢复为第一版: %+v", docs)
	}
	logs, _ := s.ListLogs("card:v", 20)
	found := false
	for _, l := range logs {
		if l.Action == "rollback" {
			found = true
		}
	}
	if !found {
		t.Fatalf("回滚应记录贡献日志: %+v", logs)
	}
	if _, err := Rollback(s, "card:v", 99); err == nil {
		t.Fatal("不存在的版本必须报错")
	}
}
