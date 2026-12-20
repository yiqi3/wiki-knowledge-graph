// files 实现 init/scan/index/migrate 四个项目准备命令。
package cmd

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"time"

	"repo-wiki/internal/incremental"
	"repo-wiki/internal/migrate"
	"repo-wiki/internal/scanner"
	"repo-wiki/internal/storage"
)

func runInit(args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("init", stderr)
	var c commonFlags
	addCommonFlags(fs, &c)
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if c.repo == "" {
		return errors.New("init 必须通过 -repo 指定仓库根目录")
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
	p, err := reg.RegisterWorkspace(c.repo)
	if err != nil {
		return err
	}
	return printJSON(stdout, p)
}

// scanAndStore 扫描项目并增量同步：未变文件不重读、不重建文档、不重解析图谱。
func scanAndStore(ctx context.Context, cfgPath, projectID, repo string, stdout, stderr io.Writer) error {
	c := commonFlags{configPath: cfgPath, project: projectID, repo: repo}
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
	sc := scanner.New(scanner.Options{
		ExtraIgnoreDirs: cfg.Scan.ExtraIgnoreDirs,
		MaxFileBytes:    cfg.Scan.MaxFileBytes,
	})
	p, store, err := storage.OpenWorkspace(dataDir, p.ProjectID, p.WorkspaceID)
	if err != nil {
		return err
	}
	defer store.Close()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(cfg.TaskTimeoutSeconds)*time.Second)
	defer cancel()
	store = store.WithContext(ctx)
	previous, err := store.ListFiles()
	if err != nil {
		return err
	}
	entries, stats, err := sc.ScanIncremental(ctx, p.RepoRoot, previous)
	if err != nil {
		return err
	}
	result, err := incremental.Sync(store, p.RepoRoot, entries)
	if err != nil {
		return err
	}
	return printJSON(stdout, map[string]any{
		"workspace_id": p.WorkspaceID, "project_id": p.ProjectID, "sync": result, "scan": stats,
	})
}

func runScan(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("scan", stderr)
	var c commonFlags
	addCommonFlags(fs, &c)
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	return scanAndStore(ctx, c.configPath, c.project, c.repo, stdout, stderr)
}

func runIndex(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("index", stderr)
	var c commonFlags
	addCommonFlags(fs, &c)
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	return scanAndStore(ctx, c.configPath, c.project, c.repo, stdout, stderr)
}

func runMigrate(args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("migrate", stderr)
	var c commonFlags
	addCommonFlags(fs, &c)
	source := fs.String("source", "", "旧知识库所在仓库根目录")
	lang := fs.String("lang", "zh", "旧知识库语言目录")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if *source == "" {
		return errors.New("migrate 必须通过 -source 指定旧仓库根目录")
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
		return err
	}
	defer store.Close()
	knowledgeDir := filepath.Join(dataDir, "projects", p.ProjectID, "knowledge")
	report, err := migrate.Import(store, migrate.Options{SourceRoot: *source, Lang: *lang, KnowledgeDir: knowledgeDir})
	if err != nil {
		return err
	}
	return printJSON(stdout, map[string]any{"project_id": p.ProjectID, "report": report})
}
