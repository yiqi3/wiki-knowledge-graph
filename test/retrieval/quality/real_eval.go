package quality

import (
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	ctxeng "repo-wiki/internal/context"
)

type RealProject struct {
	ID      string `json:"project"`
	Module  string `json:"module"`
	Version string `json:"version,omitempty"`
	Digest  string `json:"source_sha256"`
	Files   int    `json:"files_indexed"`
	Tests   int    `json:"test_files"`
}

type Rejection struct {
	Project  string   `json:"project"`
	ID       string   `json:"id"`
	Query    string   `json:"query"`
	Returned []string `json:"returned_paths"`
	Blocked  bool     `json:"blocked"`
}

type RealReport struct {
	Projects    []RealProject                 `json:"projects"`
	Aggregate   map[string]float64            `json:"aggregate"`
	Five        map[string]float64            `json:"five_or_more"`
	Groups      map[string]map[string]float64 `json:"per_kind"`
	PerProject  map[string]map[string]float64 `json:"per_project"`
	PerQuestion []QuestionResult              `json:"per_question"`
	Rejections  []Rejection                   `json:"negative_controls"`
	Chains      []ChainCheck                  `json:"chains"`
	Current     int                           `json:"current_relations_matched"`
	Original    int                           `json:"original_relation_count"`
}

func EvaluateReal(root, dir string) (RealReport, error) {
	var r RealReport
	dataDir, err := os.MkdirTemp("", "rw-real-*")
	if err != nil {
		return r, fmt.Errorf("创建隔离评测目录失败")
	}
	defer os.RemoveAll(dataDir)
	for _, p := range corpora {
		set, err := loadReal(dir, p.ID)
		if err != nil {
			return r, err
		}
		var files map[string]string
		if p.Version == "" {
			files, err = wikiCorpus(root)
		} else {
			files, err = moduleCorpus(root, p.Module, p.Version)
		}
		if err != nil {
			return r, err
		}
		info := RealProject{ID: p.ID, Module: p.Module, Version: p.Version}
		if err := r.evaluateProject(dataDir, info, set, files); err != nil {
			return r, fmt.Errorf("%s: %w", p.ID, err)
		}
	}
	r.aggregate()
	err = r.auditOriginal(root, dir)
	return r, err
}

func (r *RealReport) evaluateProject(data string, p RealProject, set realSet, files map[string]string) error {
	if err := set.validate(files); err != nil {
		return err
	}
	calls, err := indexCalls(files, set.Chains)
	if err != nil {
		return err
	}
	digest := sha256.New()
	for _, path := range slices.Sorted(maps.Keys(files)) {
		fmt.Fprintf(digest, "%x  %s\n", sha256.Sum256([]byte(files[path])), path)
		if strings.HasSuffix(path, "_test.go") {
			p.Tests++
		}
	}
	p.Digest = fmt.Sprintf("%x", digest.Sum(nil))
	env, err := OpenProjectFiles(data, p.ID, files)
	if err != nil {
		return err
	}
	defer env.Close()
	p.Files = env.Files
	r.Projects = append(r.Projects, p)
	for _, q := range set.Questions {
		if err := r.evaluateQuestion(env, q); err != nil {
			return err
		}
	}
	for _, c := range set.Chains {
		check, err := checkChain(env, c, calls)
		if err != nil {
			return err
		}
		r.Chains = append(r.Chains, check)
	}
	return nil
}

func (r *RealReport) evaluateQuestion(env *Env, q realQuestion) error {
	engine := ctxeng.New(env.Store, ctxeng.DefaultOptions())
	resp, err := engine.Build(context.Background(), ctxeng.Request{Query: q.Query, Scope: q.Scope, MaxItems: 5})
	if err != nil {
		return fmt.Errorf("%s 查询失败: %w", q.ID, err)
	}
	paths := []string{}
	for _, k := range resp.Knowledge {
		paths = append(paths, k.Path)
	}
	if len(paths) > 5 {
		return fmt.Errorf("%s 超过五条", q.ID)
	}
	if q.Kind == "reject" {
		blocked := len(paths) == 0 && resp.Gaps.Status == "blocked"
		r.Rejections = append(r.Rejections, Rejection{env.Key, q.ID, q.Query, paths, blocked})
		return nil
	}
	question := Question{ID: q.ID, Category: q.Kind, Query: q.Query, Style: "natural"}
	for _, anchor := range q.Evidence {
		path, _, _ := strings.Cut(anchor, "#")
		question.ExpectedPaths = append(question.ExpectedPaths, path)
	}
	score, _, _ := scoreQuestion(env.Key, question, paths)
	score.Confidence = string(resp.Confidence)
	score.GapsReason, score.GapsStatus = resp.Gaps.Reason, resp.Gaps.Status
	r.PerQuestion = append(r.PerQuestion, score)
	return nil
}

func (r *RealReport) aggregate() {
	r.Groups = groupBy(r.PerQuestion, func(q QuestionResult) string { return q.Category })
	r.PerProject = groupBy(r.PerQuestion, func(q QuestionResult) string { return q.Project })
	r.Aggregate = Aggregate(r.PerQuestion)
	var wide []QuestionResult
	for _, q := range r.PerQuestion {
		if len(q.ExpectedPaths) >= 5 {
			wide = append(wide, q)
		}
	}
	r.Five = Aggregate(wide)
	r.Five["count"] = float64(len(wide))
}

// 原题只更新直接调用与间接调用的解释，保留原符号和起始文件，并单独报告旧版分数。
func (r *RealReport) auditOriginal(root, dir string) error {
	sets, err := LoadQuestionSets(filepath.Join(dir, "questions"))
	if err != nil {
		return err
	}
	for _, s := range sets {
		r.Original += len(s.Relations)
		if s.Source != "repo" {
			env, err := OpenEnv(root, dir, s)
			if err != nil {
				return err
			}
			res, err := EvaluateStructureRelations(env, s)
			env.Close()
			if err != nil {
				return err
			}
			r.Current += res.Matched
			continue
		}
		for _, old := range s.Relations {
			found := false
			for _, c := range r.Chains {
				if c.Project != "wiki" || c.ID != old.ID {
					continue
				}
				_, end, _ := strings.Cut(c.Nodes[len(c.Nodes)-1], "#")
				if c.Nodes[0] != old.SourcePath+"#"+old.FromSymbol || end != old.ToSymbol {
					return fmt.Errorf("%s 改写了原题端点", old.ID)
				}
				if c.Matched {
					r.Current++
				}
				found = true
			}
			if !found {
				return fmt.Errorf("%s 没有对应的当前源码调用链", old.ID)
			}
		}
	}
	return nil
}

// 复测门槛保留原固定分母，少答案题仍报告原值和理论上限。
func (r RealReport) Check() error {
	if r.Five["count"] == 0 || r.Five["precision_at_5"] < 0.85 {
		return fmt.Errorf("多答案精度未达到 85%%")
	}
	for _, m := range []map[string]float64{r.Aggregate, r.Five, r.Groups["lookup"]} {
		if m["recall_at_5"] < 0.90 || m["mrr"] < 0.85 || m["irrelevant_ratio"] > 0.10 {
			return fmt.Errorf("召回、首条排序或无关比例未达标")
		}
	}
	if len(r.Chains) == 0 || len(r.Rejections) == 0 || r.Current == 0 || r.Current != r.Original {
		return fmt.Errorf("缺少对照或原关系复核失败")
	}
	for _, c := range r.Chains {
		if !c.Matched || c.Extra > 0 {
			return fmt.Errorf("调用链 %s 未命中或出现同名歧义", c.ID)
		}
	}
	for _, q := range r.Rejections {
		if !q.Blocked {
			return fmt.Errorf("反例 %s 误命中", q.ID)
		}
	}
	return nil
}
