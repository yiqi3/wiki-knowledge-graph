// changes 实现 check 与 sync 子命令：展示 Git 变更并同步索引。
package cmd

import (
	"io"
	"path/filepath"

	"repo-wiki/internal/gitdiff"
	"repo-wiki/internal/storage"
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
	dataDir, _ := filepath.Abs(cfg.DataDir)
	store, err := storage.OpenProjectStore(dataDir, p.ProjectID)
	if err != nil {
		return err
	}
	defer store.Close()
	deleted, renamed := 0, 0
	for _, ch := range changes {
		switch ch.Status {
		case "deleted":
			deleted++
			_ = store.DeleteFiles([]string{ch.Path})
			_ = store.DeleteDocs([]string{"file:" + ch.Path})
		case "renamed":
			if ch.OldPath != "" {
				renamed++
				_ = store.MoveFile(ch.OldPath, ch.Path)
			}
		}
	}
	// 修改/新增文件重新扫描并写入，保证索引与工作区一致
	if _, err := scanAndStore(c.configPath, p.ProjectID, "", true, io.Discard, stderr); err != nil {
		return err
	}
	return printJSON(stdout, map[string]any{"project_id": p.ProjectID, "changes": len(changes), "renamed": renamed, "deleted": deleted})
}
