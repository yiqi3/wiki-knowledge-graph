// migrate_test 覆盖旧知识库导入：模块、卡片、页面、记忆、幂等与路径校验。
package migrate

import (
	"os"
	"path/filepath"
	"testing"

	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

func writeSample(t *testing.T, root string) {
	t.Helper()
	files := map[string]string{
		"wiki/knowledge/zh/_index.yaml":       "schema_version: 1\nlocale: zh-CN\nmodules:\n  core:\n    dir_name: internal/core\n    title: 核心模块\n    scope:\n      - internal/core/**\n    children: []\n    depends_on: [storage]\n    related_to: []\n",
		"wiki/knowledge/zh/core/_module.yaml": "module_path: core\ntitle: 核心\nscope:\n  - internal/core/**\nsource_files:\n  - internal/core/a.go\ndepends_on: [storage]\nrelated_to: []\n",
		"wiki/knowledge/zh/core/card1.md":     "---\ntitle: 登录实现\nsource_files:\n  - internal/core/auth.go\n---\n# 登录实现\n\n账号密码在 auth.go 校验。\n",
		"wiki/zh/content/overview.md":         "# 项目概述\n\n这是一个示例项目。\n",
		"wiki/memory/PROJECT.md":              "# 项目记忆\n\n## 端口约定\n- **结论**：只用项目专属端口\n- **依据**：用户口述\n- **文件**：run.sh\n",
		"wiki/memory/domains/data.md":         "## 数据口径\n- **结论**：过滤规则收紧要清理存量\n",
	}
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func newStore(t *testing.T) *storage.Store {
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
	return s
}

func TestImportLegacyKnowledge(t *testing.T) {
	src := t.TempDir()
	writeSample(t, src)
	s := newStore(t)
	outDir := t.TempDir()
	rep, err := Import(s, Options{SourceRoot: src, KnowledgeDir: outDir})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Modules != 1 || rep.Cards != 1 || rep.Pages != 1 || rep.Memories != 2 {
		t.Fatalf("迁移计数不对: %+v", rep)
	}
	if len(rep.Errors) != 0 {
		t.Fatalf("不应有错误: %+v", rep.Errors)
	}
	docs, err := s.ListDocs()
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[string]model.Doc{}
	for _, d := range docs {
		byKey[d.Key] = d
	}
	card, ok := byKey["card:wiki/knowledge/zh/core/card1.md"]
	if !ok || card.Title != "登录实现" || !containsStr(card.Body, "账号密码") {
		t.Fatalf("卡片应导入且标题来自 front matter: %+v", card)
	}
	if _, ok := byKey["page:wiki/zh/content/overview.md"]; !ok {
		t.Fatalf("页面应导入: %+v", byKey)
	}
	if _, ok := byKey["memory:端口约定"]; !ok {
		t.Fatalf("PROJECT.md 记忆应导入: %+v", byKey)
	}
	if _, ok := byKey["memory:数据口径"]; !ok {
		t.Fatalf("domains 记忆应导入: %+v", byKey)
	}
	m, ok, err := s.GetModuleMeta("core")
	if err != nil || !ok || m.Title != "核心" || len(m.DependsOn) == 0 || len(m.Cards) != 1 {
		t.Fatalf("模块元数据应写入并关联卡片: %v %+v", err, m)
	}
	meta, ok, err := s.GetDocMeta("card:wiki/knowledge/zh/core/card1.md")
	if err != nil || !ok || meta.Status != model.StatusPending || len(meta.SourceFiles) != 1 || meta.SourceFiles[0] != "internal/core/auth.go" {
		t.Fatalf("卡片元数据应保留来源与待验证状态: %v %+v", err, meta)
	}
	if _, err := os.Stat(filepath.Join(outDir, "card", "wiki/knowledge/zh/core/card1.md")); err != nil {
		t.Fatalf("卡片应落盘到目标目录: %v", err)
	}
}

func TestImportIdempotent(t *testing.T) {
	src := t.TempDir()
	writeSample(t, src)
	s := newStore(t)
	if _, err := Import(s, Options{SourceRoot: src}); err != nil {
		t.Fatal(err)
	}
	first, _ := s.ListDocs()
	if _, err := Import(s, Options{SourceRoot: src}); err != nil {
		t.Fatal(err)
	}
	second, _ := s.ListDocs()
	if len(first) != len(second) {
		t.Fatalf("重复导入不应增加文档: %d -> %d", len(first), len(second))
	}
	for _, d := range second {
		if d.Key == "card:wiki/knowledge/zh/core/card1.md" {
			meta, _, _ := s.GetDocMeta(d.Key)
			if meta.Version != 1 {
				t.Fatalf("重复导入不应提升版本: %+v", meta)
			}
		}
	}
}

func TestImportMissingWikiErrors(t *testing.T) {
	s := newStore(t)
	if _, err := Import(s, Options{SourceRoot: t.TempDir()}); err == nil {
		t.Fatal("没有 wiki 目录必须报错")
	}
	if _, err := Import(s, Options{SourceRoot: ""}); err == nil {
		t.Fatal("空来源必须报错")
	}
}

func TestImportRejectsTraversal(t *testing.T) {
	s := newStore(t)
	src := t.TempDir()
	if _, err := Import(s, Options{SourceRoot: src, KnowledgeDir: ""}); err == nil {
		t.Fatal("无 wiki 必须报错")
	}
	if _, err := Import(s, Options{SourceRoot: "../../etc"}); err == nil {
		t.Fatal("不存在路径必须报错")
	}
}

func containsStr(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
