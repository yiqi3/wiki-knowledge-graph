package wikiexport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
)

type correction struct {
	Section int    `json:"section"`
	Text    string `json:"text"`
	Refs    []int  `json:"refs"`
}

// 已逐节通过的稿件若新增单节风险，只对外提供该节及其引用，完整原稿留在本地校验。
func (p Prompt) ReviewInput() Prompt {
	if p.Focus < 1 || p.Focus > 7 {
		return p.reviewCosts()
	}
	doc := p.parseArticle(string(p.Candidate))
	if doc == nil {
		return Prompt{}
	}
	section := doc.Sections[p.Focus-1]
	selected, _ := json.Marshal(correction{p.Focus, section.Text, section.Refs})
	out := Prompt{Focus: p.Focus, Candidate: selected, Overview: p.Overview}
	for _, ex := range p.Excerpts {
		if slices.Contains(section.Refs, ex.ID) {
			if p.Overview && ex.module != nil && ex.module.article != nil {
				ex.Summary = ex.module.article.Sections[p.Focus-1].Text
			}
			out.Excerpts = append(out.Excerpts, ex)
		}
	}
	return out
}

// 复核只能逐节替换正文与引用。原稿与修订稿都按原始证据校验，不接收模型给出的路径。
func (p Prompt) Revise(raw string) (string, bool) {
	var reply struct {
		Checked []int        `json:"checked"`
		Changes []correction `json:"changes"`
	}
	doc := p.parseArticle(string(p.Candidate))
	if doc == nil || len(raw) > MaxArticleBytes {
		return "", false
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if p.Focus != 0 {
		var change correction
		if p.Focus < 1 || p.Focus > 7 || dec.Decode(&change) != nil || dec.Decode(new(any)) != io.EOF || change.Section != p.Focus {
			return "", false
		}
		for _, id := range change.Refs {
			if !slices.Contains(doc.Sections[p.Focus-1].Refs, id) {
				return "", false
			}
		}
		doc.Sections[p.Focus-1] = articleSection{Text: change.Text, Refs: change.Refs}
		return p.approved(doc)
	}
	if dec.Decode(&reply) != nil || dec.Decode(new(any)) != io.EOF || len(reply.Checked) != 7 || reply.Changes == nil {
		return "", false
	}
	for i, n := range reply.Checked {
		if n != i+1 {
			return "", false
		}
	}
	var changed [7]bool
	for _, fix := range reply.Changes {
		i := fix.Section - 1
		if i < 0 || i >= 7 || changed[i] {
			return "", false
		}
		changed[i] = true
		doc.Sections[i] = articleSection{Text: fix.Text, Refs: fix.Refs}
	}
	return p.approved(doc)
}

func (p Prompt) approved(doc *article) (string, bool) {
	data, err := json.Marshal(doc)
	check := doc
	if p.Focus > 0 {
		check = &article{Sections: doc.Sections[p.Focus-1 : p.Focus]}
	}
	if err != nil || p.flagged(check) != "" || !p.Valid(string(data)) {
		return "", false
	}
	return string(data), true
}

// 同篇稿件的局部补审串行合并，每节至多发起一个任务。所有命中项消除后才能更新复核记录。
func (p Prompt) repairAudited(ctx context.Context, peer Author) (string, bool) {
	doc := p.parseArticle(string(p.Candidate))
	if doc == nil {
		return "", false
	}
	for _, n := range strings.Split(p.flagged(doc), ",") {
		p.Focus, _ = strconv.Atoi(n)
		if p.Focus < 1 || ctx.Err() != nil {
			return "", false
		}
		reply, ok := peer(ctx, p)
		if !ok {
			return "", false
		}
		updated, ok := p.Revise(reply)
		if !ok {
			return "", false
		}
		p.Candidate = json.RawMessage(updated)
	}
	p.Focus = 0
	doc = p.parseArticle(string(p.Candidate))
	if doc == nil {
		return "", false
	}
	return p.approved(doc)
}

func stamp(d Draft, peer string) string {
	return digest([]byte(peer + "\x00" + d.Provider + "\x00" + d.Source + "\x00" + d.Text))
}

// 完成整批后才开放汇总。中断时保留首稿和已复核的结果，下一次只补缺口。
func reviewStage(ctx context.Context, units []*unit, next *manifest, o Options, r *Result) error {
	if o.Peer == nil || !next.SourceMode {
		return nil
	}
	var jobs []task
	for _, m := range units {
		d := next.Drafts[m.ID]
		if !d.Article {
			continue
		}

		p := Prompt{Excerpts: m.excerpts, Calls: m.sourcePairs()}
		if m.ID == "project" {
			p.Overview = true
			p.Calls = nil
			p.Links = m.bridges
		}
		doc := p.parseArticle(d.Text)
		if doc == nil {
			return errors.New("复核缺少有效的原稿引用")
		}
		issues := p.flagged(doc)
		if issues == "" && d.Audit == stamp(d, o.PeerID) {
			r.ReusedChecks++
			continue
		}
		if (!p.Overview || issues == "6") && issues != "" && d.Audit == stamp(d, o.PeerID) {
			p.Focus, _ = strconv.Atoi(issues[:1])
		} else if issues != "" {
			p.Format = "须修订的节号为 " + issues + "。删除无测量依据的性能定性、主次排序和栈堆放置断言，改写为可见操作和分支条件。"
			if p.Overview {
				for _, ex := range p.Excerpts {
					if internalPath(ex.file) {
						p.Format += " " + ex.Package + " 是内部包，不可推荐给外部使用者，快速上手或结论中删除对它的使用建议。"
					}
				}
			}
		}
		p.Candidate, _ = json.Marshal(doc)
		jobs = append(jobs, task{id: m.ID, key: d.Source, input: p})
	}
	err := parallelJobs(ctx, jobs, o.Workers, func(job task) (string, bool) {
		evidence := job.input
		if evidence.Focus != 0 {
			return evidence.repairAudited(ctx, o.Peer)
		}
		original := job.input
		// 已有首稿只缺复核时保留全部编号和尾部，避免再次提交相同的长请求。
		if prior, ok := o.pending[job.id]; ok && !evidence.Overview && prior.Source == job.key && prior.Provider == o.Provider {
			// 初稿从未通过整篇复核。局部修复后仍需单独审完七节才可签收。
			if evidence.Format != "" {
				revised, ok := evidence.repairAudited(ctx, o.Peer)
				if !ok {
					return "", false
				}
				evidence.Candidate = json.RawMessage(revised)
				evidence.Format = ""
				original = evidence
			}
			evidence = evidence.Compact()
		}
		reply, ok := o.Peer(ctx, evidence)
		if !ok {
			return "", false
		}
		return original.Revise(reply)
	}, func(job task, text string, ok bool) {
		if !ok {
			r.MissedChecks++
			return
		}
		d := next.Drafts[job.id]
		if text != string(job.input.Candidate) {
			r.Revised++
		}
		d.Text = text
		d.Audit = stamp(d, o.PeerID)
		next.Drafts[job.id] = d
		r.Checked++
	})
	if err != nil {
		return err
	}
	if r.MissedChecks > 0 || r.Failed > 0 {
		return errors.New("分析或交叉复核尚未齐备，保留合格进度，本次不发布")
	}
	return nil
}
