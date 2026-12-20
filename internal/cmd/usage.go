package cmd

import (
	"context"
	"errors"
	"io"

	"repo-wiki/internal/storage"
	"repo-wiki/internal/usage"
)

type usageOptions struct {
	commonFlags
	action, id, used, search, gap string
}

func runUsage(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("usage", stderr)
	var opt usageOptions
	addCommonFlags(fs, &opt.commonFlags)
	fs.StringVar(&opt.action, "action", "stats", "stats 查询累计统计，record 报告一项任务，export 以 CSV 导出")
	fs.StringVar(&opt.id, "task-id", "", "本项目内的匿名任务标识，重试使用同一标识")
	fs.StringVar(&opt.used, "used-context", "", "是否使用 kb_context，0 或 1")
	fs.StringVar(&opt.search, "source-search", "", "是否额外搜索源码，0 或 1")
	fs.StringVar(&opt.gap, "gap-found", "", "是否在搜索后发现上下文遗漏，0 或 1")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	record, err := opt.validate()
	if err != nil {
		return err
	}
	cfg, err := opt.load()
	if err != nil {
		return err
	}
	reg, err := openRegistry(cfg)
	if err != nil {
		return err
	}
	defer reg.Close()
	project, err := resolveProject(reg, opt.project, opt.repo)
	if err != nil {
		return err
	}
	s, err := storage.OpenProjectStore(cfg.DataDir, project.ProjectID)
	if err != nil {
		return errors.New("无法打开项目统计")
	}
	defer s.Close()
	return opt.run(s.WithContext(ctx), project.ProjectID, record, stdout)
}

func (opt usageOptions) validate() (usage.Record, error) {
	switch opt.action {
	case "record":
		return usage.Parse(opt.id, opt.used, opt.search, opt.gap)
	case "stats", "export":
		if opt.id != "" || opt.used != "" || opt.search != "" || opt.gap != "" {
			return usage.Record{}, errors.New("任务标记只用于 -action record")
		}
		return usage.Record{}, nil
	default:
		return usage.Record{}, errors.New("usage 的 action 须为 stats、record 或 export")
	}
}

func (opt usageOptions) run(s *storage.Store, projectID string, record usage.Record, w io.Writer) error {
	if opt.action == "export" {
		if err := s.ExportTaskUsage(w); err != nil {
			return errors.New("导出任务统计失败")
		}
		return nil
	}
	out := map[string]any{"project_id": projectID}
	if opt.action == "record" {
		inserted, err := s.RecordTaskUsage(record)
		if errors.Is(err, storage.ErrTaskConflict) {
			return err
		}
		if err != nil {
			return errors.New("记录任务统计失败")
		}
		out["inserted"] = inserted
	}
	summary, err := s.TaskUsage()
	if err != nil {
		return errors.New("读取任务统计失败")
	}
	out["task_usage"] = summary
	return printJSON(w, out)
}
