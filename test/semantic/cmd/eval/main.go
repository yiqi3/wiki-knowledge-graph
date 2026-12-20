// eval 运行独立的声明—证据语义基准，输出准确率、误判/漏判与逐条结果。
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"repo-wiki/test/semantic/quality"
)

const (
	suiteDir  = "test/semantic"
	mainFloor = 0.95
	holdFloor = 0.90
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "语义评测失败:", err)
		os.Exit(1)
	}
}

func run() error {
	root, err := findRoot()
	if err != nil {
		return err
	}
	dir := filepath.Join(root, suiteDir)
	main, err := runSuite(filepath.Join(dir, "cases"), filepath.Join(dir, "out", "report.json"))
	if err != nil {
		return err
	}
	hold, err := runSuite(filepath.Join(dir, "holdout"), filepath.Join(dir, "out", "holdout.json"))
	if err != nil {
		return err
	}
	// 诊断集故意保留自然改写，不计入门槛，用来暴露尚未覆盖的漏判。
	if _, err := runSuite(filepath.Join(dir, "diagnostic"), filepath.Join(dir, "out", "diagnostic.json")); err != nil {
		return err
	}
	check := len(os.Args) > 1 && os.Args[1] == "-check"
	if check && (main.Metrics.Accuracy < mainFloor || hold.Metrics.Accuracy < holdFloor) {
		return fmt.Errorf("未达语义基准门槛: 主集 %.4f/%.2f 留出集 %.4f/%.2f", main.Metrics.Accuracy, mainFloor, hold.Metrics.Accuracy, holdFloor)
	}
	return nil
}

func runSuite(in, out string) (quality.Report, error) {
	cases, err := quality.LoadDir(in)
	if err != nil {
		return quality.Report{}, err
	}
	report, err := quality.Run(cases, time.Now().UTC())
	if err != nil {
		return quality.Report{}, err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o700); err != nil {
		return quality.Report{}, fmt.Errorf("创建语义评测输出目录失败")
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return quality.Report{}, err
	}
	if err := os.WriteFile(out, append(data, '\n'), 0o600); err != nil {
		return quality.Report{}, fmt.Errorf("写入语义评测报告失败")
	}
	fmt.Println("报告已写入", filepath.ToSlash(out))
	fmt.Println("主集", quality.FormatSummary(report.Metrics))
	for _, category := range quality.Categories {
		m := report.PerCategory[category]
		fmt.Printf("%s: 样本=%d 准确率=%.4f 误判=%d 漏判=%d\n", category, m.Total, m.Accuracy, m.FalsePositives, m.FalseNegatives)
	}
	for _, c := range report.Cases {
		if !c.Correct {
			fmt.Printf("未命中 %s [%s] 期望=%s 判定=%s 理由=%v\n", c.ID, c.Category, c.Expected, c.Predicted, c.Reasons)
		}
	}
	return report, nil
}

func findRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(cwd, suiteDir, "cases")); err == nil {
			return cwd, nil
		}
		parent := filepath.Dir(cwd)
		if parent == cwd {
			return "", fmt.Errorf("请在仓库根运行（找不到 test/semantic/cases）")
		}
		cwd = parent
	}
}
