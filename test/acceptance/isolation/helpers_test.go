// helpers_test 提供并发验收中安全写知识、读取图谱节点名的辅助函数。
package isolationaccept

import (
	"testing"

	"repo-wiki/internal/lifecycle"
	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

// writeCardErr 与 writeCard 同语义，但返回 error 供并发协程收集。
func writeCardErr(s *storage.Store, key, path, title, body string) error {
	out, err := lifecycle.WriteKnowledge(s, lifecycle.WriteInput{
		DocKey: key, Path: path, Kind: "card", Title: title, Body: body, Status: model.StatusPending,
	}, "")
	if err != nil {
		return err
	}
	if !out.Written {
		return errNotWritten
	}
	return nil
}

type staticErr string

func (e staticErr) Error() string { return string(e) }

const errNotWritten = staticErr("知识未写入")

func graphNames(t *testing.T, s *storage.Store) map[string]bool {
	t.Helper()
	nodes, err := s.ListGraphNodes()
	if err != nil {
		t.Fatal(err)
	}
	return nodeNames(nodes)
}
