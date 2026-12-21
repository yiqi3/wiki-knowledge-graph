package context

import (
	"context"
	"strings"
	"testing"

	"repo-wiki/internal/model"
)

// tokenStore 按 AND 语义模拟全文检索，用来验证界面回退的排序与拒答。
type tokenStore struct {
	docs []tokenDoc
}

type tokenDoc struct {
	hit    model.DocHit
	tokens []string
}

func (s tokenStore) SearchDocs(tokens []string, limit int) ([]model.DocHit, error) {
	var out []model.DocHit
	for _, doc := range s.docs {
		if hasAll(doc.tokens, tokens) {
			out = append(out, doc.hit)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s tokenStore) GetFile(string) (model.FileEntry, bool, error) {
	return model.FileEntry{}, false, nil
}

func hasAll(doc, want []string) bool {
	for _, token := range want {
		found := false
		for _, have := range doc {
			if strings.EqualFold(have, token) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func uiTestStore() tokenStore {
	doc := func(path string, tokens ...string) tokenDoc {
		return tokenDoc{hit: model.DocHit{Key: "file:" + path, Kind: "file", Path: path, Title: path, Snippet: "片段", Score: 5}, tokens: tokens}
	}
	return tokenStore{docs: []tokenDoc{
		doc("user/login.html", "登录", "login", "注册", "页面"),
		doc("static/js/user-login-logs.js", "登录", "login"),
		doc("yqapi/menu.html", "管理", "后台", "菜单", "menu"),
		doc("static/css/admin-menu-layout.css", "管理", "后台", "菜单", "menu"),
		doc("user/register.html", "注册", "register", "按钮", "button", "页面"),
		doc("static/js/user-register.js", "注册", "register"),
		doc("internal/app/config.go", "配置", "config"),
	}}
}

func pathsOf(resp Response) []string {
	out := make([]string, 0, len(resp.Knowledge))
	for _, item := range resp.Knowledge {
		out = append(out, item.Path)
	}
	return out
}

func TestRelaxedUIRanksFrontendForColloquialQuery(t *testing.T) {
	e := New(uiTestStore(), DefaultOptions())
	for _, tc := range []struct {
		query string
		want  string
	}{
		{"登录页面不好看", "user/login.html"},
		{"管理后台菜单太乱", "menu.html"},
		{"注册页面按钮位置不对", "user/register.html"},
	} {
		resp, err := e.Build(context.Background(), Request{Query: tc.query, MaxItems: 5})
		if err != nil {
			t.Fatal(err)
		}
		paths := pathsOf(resp)
		if len(paths) == 0 || !strings.HasSuffix(paths[0], tc.want) {
			t.Fatalf("%s 应优先返回 %s，实际 %v", tc.query, tc.want, paths)
		}
	}
}

func TestRelaxedUIKeepsRefusal(t *testing.T) {
	e := New(uiTestStore(), DefaultOptions())
	for _, query := range []string{"登录页面不存在", "登录页面 MissingOnly", "页面样式 未提供"} {
		resp, err := e.Build(context.Background(), Request{Query: query, MaxItems: 5})
		if err != nil {
			t.Fatal(err)
		}
		if len(resp.Knowledge) != 0 || resp.Gaps.Status != "blocked" {
			t.Fatalf("%s 不应误召回泛词文件: %v %+v", query, pathsOf(resp), resp.Gaps)
		}
	}
}

func TestUIIntentOnlyMatchesInterfaceWording(t *testing.T) {
	for _, query := range []string{"登录页面不好看", "按钮位置不对", "菜单太乱", "首页样式"} {
		if !uiIntent.MatchString(query) {
			t.Errorf("应识别界面意图: %s", query)
		}
	}
	for _, query := range []string{"配置在哪里定义", "谁调用 Login", "连接超时重试"} {
		if uiIntent.MatchString(query) {
			t.Errorf("非界面问句不应识别为界面意图: %s", query)
		}
	}
}
