package context

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

func TestQualifiedGoDeclarations(t *testing.T) {
	eng := qualifiedEngine(t)
	for _, tc := range []struct {
		query, scope, status string
		paths, symbols       []string
	}{
		{"Where is relay.Send defined?", "", "ok", []string{"impl/send.go"}, []string{"relay.Send"}},
		{"Where is relay.Send?", "", "ok", []string{"impl/send.go"}, []string{"relay.Send"}},
		{"Where is relay.Use defined?", "", "ok", []string{"impl/send.go"}, []string{"relay.Use"}},
		{"relay.Send 在哪里？", "", "ok", []string{"impl/send.go"}, []string{"relay.Send"}},
		{"Queue.Send 的实现在哪？", "", "ok", []string{"impl/queue.go"}, []string{"Queue.Send"}},
		{"relay.Queue.Send 的实现在哪？", "", "ok", []string{"impl/queue.go"}, []string{"relay.Queue.Send"}},
		{"relay.Send 和 direct.Send 分别在哪里定义？", "", "ok", []string{"impl/send.go", "relay/direct.go"}, []string{"relay.Send", "direct.Send"}},
		{"relay.Send 和 absent.Send 分别在哪里定义？", "", "partial", []string{"impl/send.go"}, []string{"relay.Send"}},
		{"relay.Send 定义在哪？", "relay", "blocked", nil, nil},
		{"absent.Send 在哪里实现？", "", "blocked", nil, nil},
		{"Relay.Send 定义在哪里？", "", "blocked", nil, nil},
	} {
		got, err := eng.Build(context.Background(), Request{Query: tc.query, Scope: tc.scope})
		if err != nil {
			t.Fatal(err)
		}
		var paths []string
		for _, item := range got.Knowledge {
			paths = append(paths, item.Path)
		}
		if !slices.Equal(paths, tc.paths) || !slices.Equal(got.Task.RelatedSymbols, tc.symbols) || got.Gaps.Status != tc.status {
			t.Errorf("%s %s: %v %v %+v", tc.query, tc.scope, paths, got.Task.RelatedSymbols, got.Gaps)
		}
		if tc.status == "partial" && (len(got.Gaps.Items) == 0 || got.Gaps.Items[0].Symbol != "absent.Send") {
			t.Errorf("未保留缺失的限定名: %+v", got.Gaps)
		}
	}
}

func qualifiedEngine(t *testing.T) *Engine {
	t.Helper()
	root, data := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	reg, err := storage.OpenRegistry(data)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	p, err := reg.RegisterProject(root)
	if err != nil {
		t.Fatal(err)
	}
	s, err := storage.OpenProjectStore(data, p.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	var docs []model.Doc
	var files []model.FileEntry
	for path, body := range map[string]string{
		"impl/send.go":    "package relay\nfunc Send(){}\nfunc Use(){}",
		"impl/queue.go":   "package relay\ntype Queue[T any] struct{}\nfunc (*Queue[T]) Send(){}",
		"relay/direct.go": "package direct\nfunc Send(){}\n// absent.Send 在哪里实现？",
	} {
		docs = append(docs, model.Doc{Key: "file:" + path, Kind: "file", Path: path, Body: body})
		files = append(files, model.FileEntry{Path: path, Language: "go"})
	}
	if err := s.UpsertFiles(files); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertDocs(docs); err != nil {
		t.Fatal(err)
	}
	return New(s, DefaultOptions())
}

func TestDeclarationIDsDoNotCaptureFilesOrReferences(t *testing.T) {
	for _, q := range []string{"Readme.md 在哪里？", "main.go 里定义了什么？", "谁调用 relay.Send？", "引用 relay.Send 的文件在哪里？"} {
		if ids := declarationIDs(q); len(ids) != 0 {
			t.Errorf("%s 被误判为声明: %v", q, ids)
		}
	}
}
