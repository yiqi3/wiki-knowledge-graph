package quality

import (
	"fmt"
	"path/filepath"
	"strings"
)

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
	if err := r.checkComplete(); err != nil {
		return err
	}
	if r.Five["count"] == 0 || r.Five["precision_at_5"] < 0.85 {
		return fmt.Errorf("多答案精度未达到 85%%")
	}
	for _, m := range []map[string]float64{r.Aggregate, r.Five, r.Groups["lookup"]} {
		// 答案多于返回上限时可达召回低于 0.90，按理论上限判定，避免整组因一题恒不可达。
		floor := 0.90
		if ceiling := m["recall_at_5_ceiling"]; ceiling > 0 && ceiling < floor {
			floor = ceiling
		}
		if m["recall_at_5"] < floor || m["mrr"] < 0.85 || m["irrelevant_ratio"] > 0.10 {
			return fmt.Errorf("召回、首条排序或无关比例未达标")
		}
	}
	switch r.Suite {
	case "real":
		if len(r.Projects) != 4 || len(r.PerQuestion) != 80 || len(r.Rejections) != 12 || len(r.Chains) != 24 || r.Current != 11 || r.Original != 11 {
			return fmt.Errorf("四项目复测不完整或原关系复核失败")
		}
	case "encoding":
		if len(r.Projects) != 1 || r.Projects[0].ID != encodingProject.ID || len(r.PerQuestion) != 10 || len(r.Rejections) != 4 || len(r.Chains) != 3 {
			return fmt.Errorf("编码项目复测不完整")
		}
	case "holdout":
		if len(r.Projects) != 1 || r.Projects[0].ID != heldOut.ID || len(r.PerQuestion) != 40 || len(r.Rejections) != 8 || len(r.Chains) != 10 {
			return fmt.Errorf("独立项目复测不完整")
		}
		if r.Aggregate["precision_at_5"] < 0.85 {
			return fmt.Errorf("独立项目全部正例的固定分母精度未达到 85%%")
		}
	default:
		return fmt.Errorf("未知项目题集")
	}
	for _, c := range r.Chains {
		if !c.Matched || c.Extra != 0 || c.Shortcut || len(c.Lines) != len(c.Nodes)-1 || len(c.Lines) == 0 {
			return fmt.Errorf("调用链 %s 未命中或出现同名歧义", c.ID)
		}
	}
	for _, q := range r.Rejections {
		if !q.Blocked || q.Reason != "not_found" || len(q.Returned) > 0 {
			return fmt.Errorf("反例 %s 误命中", q.ID)
		}
	}
	return nil
}

func (r RealReport) checkComplete() error {
	for _, p := range r.Projects {
		if p.Files <= 0 || p.Files != p.Docs || p.Tests <= 0 || len(p.Digest) != 64 {
			return fmt.Errorf("%s 的索引、测试文件或源码摘要不完整", p.ID)
		}
	}
	seen := map[string]bool{}
	for _, q := range r.PerQuestion {
		if q.GapsStatus == "blocked" || len(q.ReturnedPaths) > 5 || len(q.ExpectedPaths) == 0 || seen[q.ID] {
			return fmt.Errorf("正例 %s 被阻断、缺少标注、重复或超过上限", q.ID)
		}
		if len(toSet(q.ReturnedPaths)) != len(q.ReturnedPaths) {
			return fmt.Errorf("%s 存在重复结果", q.ID)
		}
		seen[q.ID] = true
	}
	for _, c := range r.Chains {
		for _, line := range c.Lines {
			if line <= 0 {
				return fmt.Errorf("调用链 %s 缺少行号", c.ID)
			}
		}
	}
	return nil
}
