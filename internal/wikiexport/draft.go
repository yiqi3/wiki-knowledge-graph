package wikiexport

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"repo-wiki/internal/retrieval"
)

type Prompt struct {
	Focus     int             `json:"focus,omitempty"`
	Candidate json.RawMessage `json:"candidate,omitempty"`
	Format    string          `json:"format,omitempty"`
	Excerpts  []snippet       `json:"excerpts,omitempty"`
	Links     []bridge        `json:"links,omitempty"`
	Overview  bool            `json:"overview,omitempty"`
	Symbols   []string        `json:"symbols"`
	Calls     [][2]string     `json:"calls"`
}
type Author func(context.Context, Prompt) (string, bool)
type Draft struct {
	Audit    string `json:"audit,omitempty"`
	Article  bool   `json:"article,omitempty"`
	Source   string `json:"source"`
	Provider string `json:"provider"`
	Text     string `json:"text"`
}
type task struct {
	id    string
	key   string
	input Prompt
}

// 不带路径、注释、正文、项目标识或历史记录。证据顺序与本地页面相同。
func (m *unit) prompt() Prompt {
	var p Prompt
	// 混合目录中只有测试辅助调用时，单独介绍生产定义，避免误作业务路径。
	examples := m.examples()
	for _, e := range m.sample(12) {
		if len(examples) > 0 && !retrieval.IsTestPath(examples[0].Path) && retrieval.IsTestPath(e.From.Path) {
			break
		}
		p.Calls = append(p.Calls, [2]string{e.From.Name, e.To.Name})
	}
	for _, n := range examples {
		p.Symbols = append(p.Symbols, n.Name)
	}
	return p
}

var reference = regexp.MustCompile(`[ES]([0-9]+)`)

func (p Prompt) Valid(text string) bool {
	if len(p.Excerpts) > 0 {
		return p.parseArticle(text) != nil
	}
	if len(text) > 8192 || strings.Contains(text, "<!--") || strings.Contains(text, "://") {
		return false
	}
	refs := reference.FindAllString(text, -1)
	for _, ref := range refs {
		n, err := strconv.Atoi(ref[1:])
		if err != nil || n < 1 || ref[0] == 'E' && n > len(p.Calls) || ref[0] == 'S' && n > len(p.Symbols) {
			return false
		}
	}
	return len(refs) > 0
}

func (m *unit) symbolList() string {
	var parts []string
	for _, n := range m.examples() {
		parts = append(parts, fmt.Sprintf("S%d %s %s", len(parts)+1, literal(n.Name), link(n.Path, n.StartLine)))
	}
	return strings.Join(parts, "、")
}

func (c *catalog) tasks(units []*unit, old manifest, next *manifest, o Options, r *Result) []task {
	var tasks []task
	for _, m := range units {
		p := m.prompt()
		if next.SourceMode && m == &c.Whole && c.overview != nil {
			if len(c.overview.modules) > 0 {
				p = c.overview.prompt()
			}
		} else if next.SourceMode {
			p.Excerpts = m.samples()
			if len(p.Excerpts) > 0 {
				p.Symbols = nil
				p.Calls = m.sourcePairs()
			}
		}
		if len(p.Symbols)+len(p.Calls)+len(p.Excerpts) == 0 {
			continue
		}
		m.excerpts = p.Excerpts
		data, _ := json.Marshal(p)
		for _, f := range m.Files {
			data = append(data, []byte(f.Hash)...)
		}
		key := digest(data)
		prev := old.Drafts[m.ID]
		if saved, ok := o.pending[m.ID]; ok && saved.Source == key && saved.Provider == o.Provider && saved.Article == (len(p.Excerpts) > 0) && p.Valid(saved.Text) && (o.Review == nil || o.Review(p, saved.Text)) {
			prev = saved
		}
		if prev.Article == (len(p.Excerpts) > 0) && prev.Source == key && p.Valid(prev.Text) && (o.Review == nil || o.Review(p, prev.Text)) && (o.Author == nil || prev.Provider == o.Provider) {
			next.Drafts[m.ID] = prev
			r.Cached++
		} else if o.Author != nil {
			tasks = append(tasks, task{m.ID, key, p})
		}
	}
	return tasks
}

// 单个模块失败只影响本模块的草稿，使用固定数量的工作协程限制并发与内存。
func (c *catalog) drafts(ctx context.Context, old manifest, next *manifest, o Options, r *Result) error {
	next.Drafts = map[string]Draft{}
	units := c.Units
	whole := len(units) > 1 && len(c.Whole.Files) >= 3
	if whole && !next.SourceMode {
		units = append([]*unit{&c.Whole}, units...)
	}
	if err := dispatchTasks(ctx, c.tasks(units, old, next, o, r), next, o, r); err != nil {
		return err
	}
	if err := reviewStage(ctx, units, next, o, r); err != nil {
		return err
	}
	if !whole || !next.SourceMode {
		return nil
	}
	c.overview = c.summarize(next.Drafts)
	c.Whole.bridges = c.overview.links
	for _, s := range c.overview.modules {
		if s.module.article != nil {
			r.Summarized++
		}
	}
	all := []*unit{&c.Whole}
	if err := dispatchTasks(ctx, c.tasks(all, old, next, o, r), next, o, r); err != nil {
		return err
	}
	return reviewStage(ctx, all, next, o, r)
}

func dispatchTasks(ctx context.Context, tasks []task, next *manifest, o Options, r *Result) error {
	return parallelJobs(ctx, tasks, o.Workers, func(job task) (string, bool) {
		// 续跑只补缺稿，优先用短输入保留编号和入口，复核仍使用原始片段。
		if len(o.pending) > 0 && o.Peer != nil && len(job.input.Excerpts) > 0 {
			if job.input.Overview {
				return o.Author(ctx, job.input.guidedStart())
			}
			return o.Author(ctx, job.input.Compact())
		}
		return o.Author(ctx, job.input)
	}, func(job task, text string, ok bool) {
		text = strings.TrimSpace(text)
		if !ok || !job.input.Valid(text) || o.Review != nil && !o.Review(job.input, text) || strings.IndexFunc(text, func(r rune) bool { return unicode.IsControl(r) && !unicode.IsSpace(r) }) >= 0 {
			r.Failed++
		} else {
			next.Drafts[job.id] = Draft{Article: len(job.input.Excerpts) > 0, Source: job.key, Provider: o.Provider, Text: text}
			r.Generated++
		}
	})
}

func parallelJobs(ctx context.Context, tasks []task, workers int, run func(task) (string, bool), save func(task, string, bool)) error {
	if len(tasks) == 0 {
		return ctx.Err()
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	jobs := make(chan task)
	for range min(max(1, workers), len(tasks), 8) {
		wg.Go(func() {
			for job := range jobs {
				if ctx.Err() != nil {
					continue
				}
				text, ok := run(job)
				mu.Lock()
				save(job, text, ok)
				mu.Unlock()
			}
		})
	}
send:
	for _, job := range tasks {
		select {
		case <-ctx.Done():
			break send
		case jobs <- job:
		}
	}
	close(jobs)
	wg.Wait()
	return ctx.Err()
}
