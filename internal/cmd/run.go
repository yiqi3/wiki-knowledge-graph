// Package cmd 实现 repo-wiki 各子命令的装配，具体业务在各 internal 包。
package cmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"repo-wiki/internal/config"
)

// Run 按子命令名分发；未知命令返回明确错误。
func Run(ctx context.Context, name string, args []string, stdout, stderr io.Writer) error {
	switch name {
	case "wiki":
		return runWiki(ctx, args, stdout, stderr)
	case "usage":
		return runUsage(ctx, args, stdout, stderr)
	case "ingest":
		return runIngest(ctx, args, stdout, stderr)
	case "init":
		return runInit(args, stdout, stderr)
	case "scan":
		return runScan(ctx, args, stdout, stderr)
	case "index":
		return runIndex(ctx, args, stdout, stderr)
	case "migrate":
		return runMigrate(args, stdout, stderr)
	case "check":
		return runCheck(args, stdout, stderr)
	case "sync":
		return runSync(ctx, args, stdout, stderr)
	case "hook":
		return runHook(args, stdout, stderr)
	case "serve":
		return runServe(ctx, args, stdout, stderr)
	case "web":
		return runServe(ctx, args, stdout, stderr)
	default:
		return fmt.Errorf("未知命令: %s", name)
	}
}

type commonFlags struct {
	configPath string
	repo       string
	project    string
}

func addCommonFlags(fs *flag.FlagSet, c *commonFlags) {
	fs.StringVar(&c.configPath, "config", "", "配置文件路径")
	fs.StringVar(&c.repo, "repo", "", "仓库根目录")
	fs.StringVar(&c.project, "project", "", "项目标识")
}

func (c commonFlags) load() (config.Config, error) {
	cfg, err := config.Load(c.configPath)
	if err != nil {
		return config.Config{}, err
	}
	return cfg, nil
}

func newFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

func parseFlags(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return errors.New("存在未识别的多余参数")
	}
	return nil
}
