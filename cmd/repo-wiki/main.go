// repo-wiki 是 Repo Wiki 2.0 单程序入口；main 只做装配，业务在 internal 各包。
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"repo-wiki/internal/cmd"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "用法: repo-wiki <init|scan|index|check|sync|hook|migrate|usage|wiki|serve|web> [参数]")
		os.Exit(2)
	}
	if err := cmd.Run(context.Background(), os.Args[1], os.Args[2:], os.Stdout, os.Stderr); err != nil {
		slog.Error("命令执行失败", "err", err)
		os.Exit(1)
	}
}
