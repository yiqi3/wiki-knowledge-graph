package context

import (
	"repo-wiki/internal/model"
	"testing"
)

func TestFocusKeepsExplicitUsages(t *testing.T) {
	hits := []model.DocHit{{Kind: "file", Path: "password.go", ExactSymbol: true}, {Kind: "file", Path: "login.go"}}
	e := New(nil, DefaultOptions())
	for q, want := range map[string]int{"checkPassword 密码校验": 1, "checkPassword 使用示例": 2, "checkPassword": 2, "checkPassword 调用链": 2} {
		got, err := e.focus(q, []string{"checkPassword"}, hits, 10)
		if err != nil || len(got) != want || got[0].Path != "password.go" {
			t.Fatalf("%s %v %+v", q, err, got)
		}
	}
	if got := declarationFiles("密码校验在哪里实现", hits); len(got) != 1 || got[0].Path != "password.go" {
		t.Fatal(got)
	}
	if got := declarationFiles("端口在哪里配置", hits); len(got) != 2 {
		t.Fatal("无声明文件时保留正文线索")
	}
}

type textStore struct{ fakeStore }

func (textStore) GetDoc(key string) (model.Doc, bool, error) { return model.Doc{Body: key}, true, nil }
func TestSameLineEvidence(t *testing.T) {
	e := New(textStore{}, DefaultOptions())
	hits := []model.DocHit{{Key: "连接超时后重试"}, {Key: "连接超时\n其他功能重试"}}
	got, err := e.nearTerms("超时 重试", hits)
	if err != nil || len(got) != 1 || got[0].Snippet != hits[0].Key {
		t.Fatalf("%v %+v", err, got)
	}
	if got, err := e.nearTerms("超时 熔断", hits); err != nil || len(got) != 2 {
		t.Fatal("无同一行证据时保留原结果")
	}
}
