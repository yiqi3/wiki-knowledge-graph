package ingest

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	ctxeng "repo-wiki/internal/context"
	"repo-wiki/internal/lifecycle"
	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

func newStore(t *testing.T) (*storage.Store, string) {
	t.Helper()
	dataDir := t.TempDir()
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reg.Close() })
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	p, err := reg.RegisterProject(repo)
	if err != nil {
		t.Fatal(err)
	}
	s, err := storage.OpenProjectStore(dataDir, p.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, p.ProjectID
}

func writeCard(t *testing.T, root, rel, body, sources string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: " + body + "\nkind: overview\nstatus: pending_verification\nbasis: 工作区文件摘要与静态分析\nsource_files:\n" + sources + "---\n\n## " + body + "\n\n正文内容。\n"
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeCard(t, root, "knowledge/zh/m-1/概述.md", "订单模块概述", "  - order/order.go\n")
	writeCard(t, root, "knowledge/zh/m-1/架构设计.md", "订单模块架构", "  - order/order.go\n")
	if err := os.WriteFile(filepath.Join(root, "knowledge", "zh", "_index.yaml"), []byte("schema_version: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestFromExportDryRunAndApply(t *testing.T) {
	s, id := newStore(t)
	wiki := fixture(t)
	kd := filepath.Join(t.TempDir(), "knowledge")
	rep, err := FromExport(s, id, Options{WikiDir: wiki, KnowledgeDir: kd, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Scanned != 2 || rep.Inserted != 2 || rep.Updated != 0 || rep.Conflicts != 0 {
		t.Fatalf("dry-run 应只预览两张新增: %+v", rep)
	}
	metas, err := s.ListDocMetas()
	if err != nil || len(metas) != 0 {
		t.Fatalf("dry-run 不应写入: %v %+v", err, metas)
	}
	if _, err := os.Stat(kd); err == nil {
		t.Fatal("dry-run 不应创建知识目录")
	}
	rep, err = FromExport(s, id, Options{WikiDir: wiki, KnowledgeDir: kd})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Inserted != 2 || rep.Skipped != 0 {
		t.Fatalf("应写入两张卡片并跳过索引: %+v", rep)
	}
	metas, err = s.ListDocMetas()
	if err != nil || len(metas) != 2 {
		t.Fatalf("应有两条知识元数据: %v %+v", err, metas)
	}
	for _, m := range metas {
		if m.Status != model.StatusPending || len(m.SourceFiles) == 0 || m.Kind != "card" {
			t.Fatalf("导出卡片应以待验证状态入库并带来源: %+v", m)
		}
	}
	if _, err := os.Stat(filepath.Join(kd, "card", "knowledge", "zh", "m-1", "概述.md")); err != nil {
		t.Fatalf("卡片正文应落盘: %v", err)
	}
	eng := ctxeng.New(s, ctxeng.DefaultOptions())
	resp, err := eng.Build(context.Background(), ctxeng.Request{Query: "订单模块概述"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, k := range resp.Knowledge {
		if strings.Contains(k.Path, "概述.md") {
			found = true
		}
	}
	if !found {
		t.Fatalf("入库后应能被 kb_context 检索: %+v", resp.Knowledge)
	}
}

func TestFromExportDedupesAndUpdates(t *testing.T) {
	s, id := newStore(t)
	wiki := fixture(t)
	opts := Options{WikiDir: wiki}
	if _, err := FromExport(s, id, opts); err != nil {
		t.Fatal(err)
	}
	rep, err := FromExport(s, id, opts)
	if err != nil || rep.Unchanged != 2 || rep.Inserted != 0 {
		t.Fatalf("重复导入应保持不变: %v %+v", err, rep)
	}
	writeCard(t, wiki, "knowledge/zh/m-1/概述.md", "订单模块新概述", "  - order/order.go\n")
	rep, err = FromExport(s, id, opts)
	if err != nil || rep.Updated != 1 || rep.Unchanged != 1 {
		t.Fatalf("正文变化应只更新一张: %v %+v", err, rep)
	}
	for _, it := range rep.Items {
		if it.Action == ActionUpdate && it.Version != 2 {
			t.Fatalf("更新后版本应为 2: %+v", it)
		}
	}
}

func TestFromExportPreservesVerifiedConflict(t *testing.T) {
	s, id := newStore(t)
	wiki := fixture(t)
	key := "card:knowledge/zh/m-1/概述.md"
	if _, err := lifecycle.WriteKnowledge(s, lifecycle.WriteInput{DocKey: key, Path: "knowledge/zh/m-1/概述.md", Kind: "card",
		Title: "人工确认标题", Body: "人工确认正文", Status: model.StatusVerified, SourceFiles: []string{"order/order.go"}, Basis: "人工复核"}, ""); err != nil {
		t.Fatal(err)
	}
	rep, err := FromExport(s, id, Options{WikiDir: wiki})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Conflicts != 1 {
		t.Fatalf("与已验证知识冲突应保留原文并计数: %+v", rep)
	}
	doc, ok, err := s.GetDoc(key)
	if err != nil || !ok || doc.Body != "人工确认正文" {
		t.Fatalf("已验证知识不能被打包覆盖: %v %+v", err, doc)
	}
	meta, _, _ := s.GetDocMeta(key)
	if meta.Status != model.StatusVerified {
		t.Fatalf("状态应保持 verified: %+v", meta)
	}
}

func TestFromExportRejectsUnsafeAndIncomplete(t *testing.T) {
	s, id := newStore(t)
	if _, err := FromExport(s, id, Options{}); err == nil {
		t.Fatal("缺少目录应报错")
	}
	wiki := t.TempDir()
	bad := filepath.Join(wiki, "knowledge", "zh", "m-1", "坏卡.md")
	if err := os.MkdirAll(filepath.Dir(bad), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte("没有 front matter"), 0o600); err != nil {
		t.Fatal(err)
	}
	rep, err := FromExport(s, id, Options{WikiDir: wiki})
	if err != nil || rep.Skipped != 1 || rep.Inserted != 0 {
		t.Fatalf("缺元数据卡片应跳过: %v %+v", err, rep)
	}
}
