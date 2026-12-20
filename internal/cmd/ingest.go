// ingest 实现知识卡片审核入库命令：预览新增/更新/冲突，确认后写入项目库。
package cmd

import (
	"context"
	"errors"
	"io"
	"path/filepath"

	"repo-wiki/internal/ingest"
	"repo-wiki/internal/storage"
)

func runIngest(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("ingest", stderr)
	var c commonFlags
	addCommonFlags(fs, &c)
	wikiDir := fs.String("wiki", "", "整库导出的 wiki 目录（含 knowledge 子目录）")
	lang := fs.String("lang", "zh", "知识语言目录")
	apply := fs.Bool("apply", false, "默认只预览，加上才真正写入并落盘")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if *wikiDir == "" {
		return errors.New("ingest 必须通过 -wiki 指定导出目录")
	}
	cfg, err := c.load()
	if err != nil {
		return err
	}
	reg, err := openRegistry(cfg)
	if err != nil {
		return err
	}
	defer reg.Close()
	p, err := resolveProject(reg, c.project, c.repo)
	if err != nil {
		return err
	}
	dataDir, err := filepath.Abs(cfg.DataDir)
	if err != nil {
		return err
	}
	store, err := storage.OpenProjectStore(dataDir, p.ProjectID)
	if err != nil {
		return errors.New("无法打开项目库")
	}
	defer store.Close()
	absWiki, err := filepath.Abs(*wikiDir)
	if err != nil {
		return errors.New("导出目录不合法")
	}
	knowledgeDir := filepath.Join(dataDir, "projects", p.ProjectID, "knowledge")
	opts := ingest.Options{WikiDir: absWiki, Lang: *lang, DryRun: !*apply, KnowledgeDir: knowledgeDir}
	rep, err := ingest.FromExport(store.WithContext(ctx), p.ProjectID, opts)
	if err != nil {
		return err
	}
	return printJSON(stdout, rep)
}
