// same_module_test 验证两个仓库同名模块、同名知识卡片互不串库。
package isolation

import (
	"path/filepath"
	"strings"
	"testing"

	"repo-wiki/internal/migrate"
	"repo-wiki/internal/storage"
)

// writeLegacyWiki 写入最小旧知识库夹具：同名模块 core 与同名卡片 card.md。
func writeLegacyWiki(t *testing.T, repo, title, marker string) {
	t.Helper()
	index := "schema_version: 1\nlocale: zh-CN\nmodules:\n  core:\n    dir_name: internal/core\n    title: " + title + "\n    scope:\n      - internal/core/**\n    children: []\n    depends_on: []\n    related_to: []\n"
	card := "---\ntitle: " + title + "\nsource_files:\n  - src/shared.go\n---\n# " + title + "\n\n" + marker + " 模块说明\n"
	for rel, content := range map[string]string{
		"wiki/knowledge/zh/_index.yaml":       index,
		"wiki/knowledge/zh/core/card.md":      card,
		"wiki/zh/content/core/overview.md":    "# " + title + "\n\n" + marker + " 页面说明\n",
		"wiki/knowledge/zh/core/_module.yaml": "module_path: core\ntitle: " + title + "\nscope:\n  - internal/core/**\nsource_files:\n  - src/shared.go\n",
	} {
		writeFile(t, repo, rel, content)
	}
}

func TestSameModuleNameIsolated(t *testing.T) {
	f := newFixture(t)
	repoA := newRepoDir(t, "repo-a")
	repoB := newRepoDir(t, "repo-b")
	writeFile(t, repoA, "src/shared.go", alphaSrc)
	writeFile(t, repoB, "src/shared.go", betaSrc)
	writeLegacyWiki(t, repoA, "甲核心模块", "alphaonly")
	writeLegacyWiki(t, repoB, "乙核心模块", "betaonly")
	a := f.register(repoA)
	b := f.register(repoB)
	sa := f.openStore(a.ProjectID)
	sb := f.openStore(b.ProjectID)
	for _, p := range []struct {
		s      *storage.Store
		repo   string
		title  string
		marker string
		bad    string
	}{
		{sa, repoA, "甲核心模块", "alphaonly", "betaonly"},
		{sb, repoB, "乙核心模块", "betaonly", "alphaonly"},
	} {
		outDir := filepath.Join(t.TempDir(), "knowledge")
		if _, err := migrate.Import(p.s, migrate.Options{SourceRoot: p.repo, Lang: "zh", KnowledgeDir: outDir}); err != nil {
			t.Fatalf("迁移失败: %v", err)
		}
		meta, ok, err := p.s.GetModuleMeta("core")
		if err != nil || !ok {
			t.Fatalf("同名模块 core 应写入本项目库: %v %v", err, ok)
		}
		if meta.Title != p.title {
			t.Fatalf("同名模块标题串库: want %q got %q", p.title, meta.Title)
		}
		metas, err := p.s.ListModuleMetas()
		if err != nil {
			t.Fatal(err)
		}
		if len(metas) != 1 || metas[0].Title != p.title {
			t.Fatalf("模块列表串库: %+v", metas)
		}
		if hits := hitKeys(t, p.s, []string{p.marker}); len(hits) == 0 {
			t.Fatalf("应检索到自己的迁移卡片与页面: %v", hits)
		}
		if hits := hitKeys(t, p.s, []string{p.bad}); len(hits) != 0 {
			t.Fatalf("检索到对方同名模块的内容: %v", hits)
		}
		// 卡片与页面应各有一份，且全部属于同一项目。
		for key, body := range docBodies(t, p.s) {
			if !strings.HasPrefix(key, "card:") && !strings.HasPrefix(key, "page:") {
				continue
			}
			if !strings.Contains(body, p.marker) {
				t.Fatalf("知识文档 %s 不属于本项目: %s", key, body)
			}
		}
	}
}

func TestSameKnowledgePathIsolated(t *testing.T) {
	f := newFixture(t)
	repoA := newRepoDir(t, "repo-a")
	repoB := newRepoDir(t, "repo-b")
	a := f.register(repoA)
	b := f.register(repoB)
	sa := f.openStore(a.ProjectID)
	sb := f.openStore(b.ProjectID)
	writeCard(t, sa, "card:same.md", "same.md", "甲约定", "alphaonly 同名卡片内容")
	writeCard(t, sb, "card:same.md", "same.md", "乙约定", "betaonly 同名卡片内容")
	for _, tc := range []struct {
		name string
		s    *storage.Store
		want string
		bad  string
	}{
		{"A", sa, "alphaonly", "betaonly"},
		{"B", sb, "betaonly", "alphaonly"},
	} {
		bodies := docBodies(t, tc.s)
		body, ok := bodies["card:same.md"]
		if !ok {
			t.Fatalf("%s 项目缺少同名卡片", tc.name)
		}
		if !strings.Contains(body, tc.want) || strings.Contains(body, tc.bad) {
			t.Fatalf("%s 项目同名卡片正文串库: %s", tc.name, body)
		}
		if hits := hitKeys(t, tc.s, []string{tc.bad}); len(hits) != 0 {
			t.Fatalf("%s 项目检索到对方同名卡片: %v", tc.name, hits)
		}
	}
}
