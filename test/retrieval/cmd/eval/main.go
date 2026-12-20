// eval 读取 test/retrieval/questions 的题目集，按真实索引与查询生成 out/report.json。
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"repo-wiki/test/retrieval/quality"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "评测失败:", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) >= 2 && (os.Args[1] == "real" || os.Args[1] == "holdout" || os.Args[1] == "encoding") {
		return runReal(os.Args[1], os.Args[2:])
	}
	if len(os.Args) > 1 {
		if len(os.Args) != 2 || os.Args[1] != "tasks" {
			return fmt.Errorf("用法：eval [tasks | real [-check] | holdout [-check] | encoding [-check]]")
		}
		report, err := quality.SummarizeTasks(os.Stdin)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(report)
	}
	root, err := findRepoRoot()
	if err != nil {
		return err
	}
	retrievalDir := filepath.Join(root, "test", "retrieval")
	sets, err := quality.LoadQuestionSets(filepath.Join(retrievalDir, "questions"))
	if err != nil {
		return err
	}
	report := quality.Report{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		RepoRoot:    ".",
		Projects:    make([]quality.ProjectInfo, 0, len(sets)),
		PerQuestion: make([]quality.QuestionResult, 0),
		Notes:       []string{},
	}
	var all []quality.QuestionResult
	corpus := []quality.DefectCheck{}
	relTotal := quality.RelationResult{Details: []quality.RelationDetail{}}
	ctxTotal := quality.ContextRelationResult{Details: []quality.ContextRelationDetail{}}
	for _, qs := range sets {
		env, err := quality.OpenEnv(root, retrievalDir, qs)
		if err != nil {
			return fmt.Errorf("准备项目 %s 失败: %w", qs.Project, err)
		}
		info := quality.ProjectInfo{Project: qs.Project, Source: qs.Source, RepoRoot: qs.FixtureDir,
			FilesIndexed: env.Files, DocsIndexed: env.Docs, CardsWritten: env.Cards, QuestionCount: len(qs.Questions)}
		if info.RepoRoot == "" {
			info.RepoRoot = "."
		}
		results, err := quality.EvaluateQuestions(env, qs)
		if err != nil {
			env.Close()
			return err
		}
		rels, err := quality.EvaluateStructureRelations(env, qs)
		if err != nil {
			env.Close()
			return err
		}
		if qs.Project == "large" {
			corpus = quality.ProbeLargeCorpus(env)
		}
		ctx, err := quality.EvaluateContextRelations(env, qs)
		if err != nil {
			env.Close()
			return err
		}
		relTotal.TotalExpected += rels.TotalExpected
		relTotal.Matched += rels.Matched
		relTotal.NonStaticConfirmedViolations += rels.NonStaticConfirmedViolations
		relTotal.Details = append(relTotal.Details, rels.Details...)
		ctxTotal.TotalExpected += ctx.TotalExpected
		ctxTotal.Matched += ctx.Matched
		ctxTotal.Details = append(ctxTotal.Details, ctx.Details...)
		env.Close()
		report.Projects = append(report.Projects, info)
		all = append(all, results...)
		report.PerQuestion = append(report.PerQuestion, results...)
	}
	if relTotal.TotalExpected > 0 {
		relTotal.Accuracy = float64(relTotal.Matched) / float64(relTotal.TotalExpected)
	}
	if ctxTotal.TotalExpected > 0 {
		ctxTotal.HitRate = float64(ctxTotal.Matched) / float64(ctxTotal.TotalExpected)
	}
	report.StructureRelation = relTotal
	report.ContextRelations = ctxTotal
	report.Aggregate = quality.Aggregate(all)
	report.PerProject = quality.GroupBy(all, func(r quality.QuestionResult) string { return r.Project })
	report.PerStyle = quality.GroupBy(all, func(r quality.QuestionResult) string { return r.Style })
	inc, err := quality.EvaluateIncremental()
	if err != nil {
		return err
	}
	report.Incremental = inc
	cross, err := quality.EvaluateCrossProject()
	if err != nil {
		return err
	}
	report.CrossProject = cross
	report.KnownDefects = quality.ProbeDefects()
	report.CorpusLimitations = corpus
	report.AdditionalMetrics = additional(all, report)
	report.Baseline = map[string]float64{
		"recall_at_5": 0.500, "precision_at_5": 0.100, "precision_at_k": 0.450,
		"mrr": 0.500, "irrelevant_ratio": 1.0 / 6.0,
	}
	report.Targets = map[string]float64{
		"recall_at_5": 0.90, "precision_at_5": 0.85, "mrr": 0.85, "irrelevant_ratio": 0.10,
	}
	report.Notes = notes(report)
	outDir := filepath.Join(retrievalDir, "out")
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(filepath.Join(outDir, "report.json"), data, 0o600); err != nil {
		return err
	}
	fmt.Printf("报告已写入 %s\n", filepath.Join(outDir, "report.json"))
	fmt.Printf("题目数=%d 总体: recall@5=%.4f precision@5=%.4f mrr=%.4f irrelevant=%.4f\n",
		len(all), report.Aggregate["recall_at_5"], report.Aggregate["precision_at_5"],
		report.Aggregate["mrr"], report.Aggregate["irrelevant_ratio"])
	return nil
}

func findRepoRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(cwd, "test", "retrieval", "questions")); err == nil {
		return cwd, nil
	}
	return "", fmt.Errorf("请在仓库根运行（当前目录 %s 下没有 test/retrieval/questions）", cwd)
}

func additional(all []quality.QuestionResult, report quality.Report) map[string]float64 {
	out := map[string]float64{
		"question_count":                 float64(len(all)),
		"structure_relation_accuracy":    report.StructureRelation.Accuracy,
		"context_relation_hit_rate":      report.ContextRelations.HitRate,
		"incremental_correct_rate":       report.Incremental.CorrectRate,
		"cross_project_total_wrong_hits": float64(report.CrossProject.TotalWrongHits),
	}
	var symSum, symCnt, cardHit, cardCnt float64
	var blocked, empty, anyHit float64
	var returned float64
	for _, r := range all {
		if len(r.ExpectedSymbols) > 0 {
			symSum += r.SymbolRecall
			symCnt++
		}
		if len(r.ExpectedCards) > 0 {
			cardCnt++
			if r.CardHit {
				cardHit++
			}
		}
		if r.GapsStatus == "blocked" {
			blocked++
		}
		if len(r.ReturnedPaths) == 0 {
			empty++
		}
		if len(r.RelevantPaths) > 0 {
			anyHit++
		}
		returned += float64(len(r.ReturnedPaths))
	}
	if symCnt > 0 {
		out["symbol_recall_macro"] = symSum / symCnt
	}
	if cardCnt > 0 {
		out["card_hit_rate"] = cardHit / cardCnt
	}
	if len(all) > 0 {
		n := float64(len(all))
		out["blocked_ratio"] = blocked / n
		out["empty_return_ratio"] = empty / n
		out["answer_hit_rate"] = anyHit / n
		out["mean_returned_per_question"] = returned / n
	}
	if returned > 0 {
		out["return_coverage"] = returned / (5 * float64(len(all)))
	}
	return out
}

func notes(report quality.Report) []string {
	notes := []string{
		"Precision@5 固定分母 5，重复路径只计一次命中。按标注数量分别计算精度和召回的理论上限。",
		"Recall@5、Precision@5、Precision@k、MRR 为逐题等权宏平均；无关结果比例按全部题的返回条数 micro 汇总。",
		"Baseline 取自 docs/verification/quality.md 的独立小库基线（6 文件 10 题），与本题集规模不同，仅作同口径对照。",
		"大仓库档复制仓库到临时目录后索引：排除 .git、bin、.qoder、test/retrieval、docs/quality、docs/verification（题目与报告原文自命中）。",
	}
	var notMet []string
	for _, k := range []string{"recall_at_5", "precision_at_5", "mrr"} {
		if report.Aggregate[k] < report.Targets[k] {
			notMet = append(notMet, fmt.Sprintf("%s %.4f < %.2f", k, report.Aggregate[k], report.Targets[k]))
		}
	}
	if report.Aggregate["irrelevant_ratio"] > report.Targets["irrelevant_ratio"] {
		notMet = append(notMet, fmt.Sprintf("irrelevant_ratio %.4f > %.2f", report.Aggregate["irrelevant_ratio"], report.Targets["irrelevant_ratio"]))
	}
	if len(notMet) > 0 {
		notes = append(notes, "未达目标: "+strings.Join(notMet, "；"))
	}
	for _, d := range append(append([]quality.DefectCheck{}, report.KnownDefects...), report.CorpusLimitations...) {
		if d.Reproduced {
			notes = append(notes, fmt.Sprintf("已知缺陷复现 %s: %s", d.ID, d.Observed))
		}
	}
	return notes
}
