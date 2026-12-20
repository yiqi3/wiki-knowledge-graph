package quality

import (
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	ctxeng "repo-wiki/internal/context"
)

type RealProject struct {
	Docs    int    `json:"file_documents"`
	ID      string `json:"project"`
	Module  string `json:"module"`
	Version string `json:"version,omitempty"`
	Digest  string `json:"source_sha256"`
	Files   int    `json:"files_indexed"`
	Tests   int    `json:"test_files"`
}

type Rejection struct {
	Scope    string   `json:"scope,omitempty"`
	Reason   string   `json:"reason"`
	Project  string   `json:"project"`
	ID       string   `json:"id"`
	Query    string   `json:"query"`
	Returned []string `json:"returned_paths"`
	Blocked  bool     `json:"blocked"`
}

type RealReport struct {
	Suite       string                        `json:"suite"`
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
	r, err := evaluateCorpora(root, dir, "real", corpora)
	if err == nil {
		err = r.auditOriginal(root, dir)
	}
	return r, err
}

// 单独报告陌生项目的首测与复测，防止小项目上的好成绩掩盖平台实现中的遗漏。
func EvaluateHoldout(root, dir string) (RealReport, error) {
	return evaluateCorpora(root, dir, "holdout", []corpus{heldOut})
}

func EvaluateEncoding(root, dir string) (RealReport, error) {
	return evaluateCorpora(root, dir, "encoding", []corpus{encodingProject})
}

func evaluateCorpora(root, dir, suite string, projects []corpus) (RealReport, error) {
	r := RealReport{Suite: suite}
	dataDir, err := os.MkdirTemp("", "rw-real-*")
	if err != nil {
		return r, fmt.Errorf("创建隔离评测目录失败")
	}
	defer os.RemoveAll(dataDir)
	for _, p := range projects {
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
	return r, nil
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
	p.Files, p.Docs = env.Files, env.Docs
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
		blocked := len(paths) == 0 && resp.Gaps.Status == "blocked" && resp.Gaps.Reason == "not_found"
		r.Rejections = append(r.Rejections, Rejection{Scope: q.Scope, Reason: resp.Gaps.Reason, Project: env.Key, ID: q.ID, Query: q.Query, Returned: paths, Blocked: blocked})
		return nil
	}
	question := Question{ID: q.ID, Category: q.Kind, Query: q.Query, Style: "natural"}
	for _, anchor := range q.Evidence {
		path, _, _ := strings.Cut(anchor, "#")
		question.ExpectedPaths = append(question.ExpectedPaths, path)
	}
	score, _, _ := scoreQuestion(env.Key, question, paths)
	score.Scope = q.Scope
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
