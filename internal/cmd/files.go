// files 实现 init/scan/index 三个项目准备命令。
package cmd

import (
	"errors"
	"io"
	"path/filepath"

	"repo-wiki/internal/graph"
	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
	"repo-wiki/internal/scanner"
	"repo-wiki/internal/security"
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
	p, err := reg.RegisterProject(c.repo)
	if err != nil {
		return err
	}
	return printJSON(stdout, p)
}

func scanAndStore(cfgPath, projectID, repo string, withDocs bool, stdout, stderr io.Writer) error {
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
	entries, err := sc.Scan(p.RepoRoot)
	if err != nil {
		return err
	}
	store, err := storage.OpenProjectStore(dataDir, p.ProjectID)
	if err != nil {
		return err
	}
	defer store.Close()
	if err := store.UpsertFiles(entries); err != nil {
		return err
	}
	indexed := 0
	graphNodes, graphEdges := 0, 0
	if withDocs {
		docs, err := buildDocs(p.RepoRoot, entries)
		if err != nil {
			return err
		}
		if err := store.UpsertDocs(docs); err != nil {
			return err
		}
		indexed = len(docs)
	}
	summary, err := graph.IndexProject(store, p.RepoRoot, entries)
	if err != nil {
		return err
	}
	graphNodes, graphEdges = summary.Nodes, summary.Edges
	return printJSON(stdout, map[string]any{
		"project_id":  p.ProjectID,
		"files":       len(entries),
		"docs":        indexed,
		"graph_nodes": graphNodes,
		"graph_edges": graphEdges,
	})
}

func buildDocs(repoRoot string, entries []model.FileEntry) ([]model.Doc, error) {
	docs := make([]model.Doc, 0, len(entries))
	for _, e := range entries {
		full, err := security.ResolveInside(repoRoot, e.Path)
		if err != nil {
			continue
		}
		body, err := readTextFile(full)
		if err != nil {
			continue
		}
		tokens := append(retrieval.NormalizeText(e.Path), retrieval.NormalizeText(body)...)
		if len(tokens) > 256 {
			tokens = tokens[:256]
		}
		docs = append(docs, model.Doc{
			Key:    "file:" + e.Path,
			Kind:   "file",
			Path:   e.Path,
			Title:  filepath.Base(e.Path),
			Body:   body,
			Tokens: tokens,
		})
	}
	return docs, nil
}

func runScan(args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("scan", stderr)
	var c commonFlags
	addCommonFlags(fs, &c)
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	return scanAndStore(c.configPath, c.project, c.repo, false, stdout, stderr)
}

func runIndex(args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("index", stderr)
	var c commonFlags
	addCommonFlags(fs, &c)
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	return scanAndStore(c.configPath, c.project, c.repo, true, stdout, stderr)
}
