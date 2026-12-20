// changes 实现 check 与 sync 子命令：展示 Git 变更并同步索引。
package cmd

import (
	"io"

	"repo-wiki/internal/gitdiff"
)

func runCheck(args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("check", stderr)
	var c commonFlags
	addCommonFlags(fs, &c)
	if err := parseFlags(fs, args); err != nil {
		return err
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
	changes, err := gitdiff.WorkingChanges(p.RepoRoot)
	if err != nil {
		return err
	}
	return printJSON(stdout, map[string]any{"project_id": p.ProjectID, "changes": changes})
}

func runSync(args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("sync", stderr)
	var c commonFlags
	addCommonFlags(fs, &c)
	if err := parseFlags(fs, args); err != nil {
		return err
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
	changes, err := gitdiff.WorkingChanges(p.RepoRoot)
	if err != nil {
		return err
	}
	if err := scanAndStore(c.configPath, p.ProjectID, "", stdout, stderr); err != nil {
		return err
	}
	return printJSON(stdout, map[string]any{"project_id": p.ProjectID, "changes": len(changes)})
}
