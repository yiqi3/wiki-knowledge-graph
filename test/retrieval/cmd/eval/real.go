package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"repo-wiki/internal/security"
	"repo-wiki/test/retrieval/quality"
)

func runReal(suite string, args []string) error {
	if len(args) > 1 || len(args) == 1 && args[0] != "-check" {
		return fmt.Errorf("用法：eval (real | holdout | encoding) [-check]")
	}
	root, err := findRepoRoot()
	if err != nil {
		return err
	}
	dir, err := security.ResolveInside(root, filepath.Join("test", "retrieval"))
	if err != nil {
		return fmt.Errorf("评测目录不可用")
	}
	evaluate := quality.EvaluateReal
	if suite == "holdout" {
		evaluate = quality.EvaluateHoldout
	}
	if suite == "encoding" {
		evaluate = quality.EvaluateEncoding
	}
	report, err := evaluate(root, dir)
	if err != nil {
		return err
	}
	var data []byte
	if suite == "encoding" {
		data, err = json.Marshal(report)
	} else {
		data, err = json.MarshalIndent(report, "", "  ")
	}
	if err != nil {
		return err
	}
	out, err := security.ResolveForWrite(dir, filepath.Join("out", report.Suite+".json"))
	if err != nil || os.MkdirAll(filepath.Dir(out), 0700) != nil || os.WriteFile(out, append(data, '\n'), 0600) != nil {
		return fmt.Errorf("写入真实项目评测报告失败")
	}
	printMetrics("全部正例", len(report.PerQuestion), report.Aggregate)
	printMetrics("至少五个答案", int(report.Five["count"]), report.Five)
	for _, kind := range []string{"impact", "workflow", "lookup"} {
		m := report.Groups[kind]
		printMetrics(kind, int(m["count"]), m)
	}
	matched, blocked := 0, 0
	for _, c := range report.Chains {
		if c.Matched {
			matched++
		}
	}
	for _, q := range report.Rejections {
		if q.Blocked {
			blocked++
		}
	}
	fmt.Printf("拒答 %d/%d，调用链 %d/%d\n", blocked, len(report.Rejections), matched, len(report.Chains))
	if report.Original > 0 {
		fmt.Printf("原关系按当前源码复核 %d/%d\n", report.Current, report.Original)
	}
	if len(args) > 0 {
		return report.Check()
	}
	return nil
}

func printMetrics(label string, n int, m map[string]float64) {
	fmt.Printf("%s %d 题 R@5 %.4f P@5 %.4f (上限 %.4f) MRR %.4f 无关比例 %.4f\n", label, n, m["recall_at_5"], m["precision_at_5"], m["precision_at_5_ceiling"], m["mrr"], m["irrelevant_ratio"])
}
