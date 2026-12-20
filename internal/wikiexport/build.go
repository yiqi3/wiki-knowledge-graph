package wikiexport

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"repo-wiki/internal/incremental"
	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
	"repo-wiki/internal/scanner"
	"repo-wiki/internal/security"
	"repo-wiki/internal/storage"
)

type Options struct {
	Scan     scanner.Options
	Author   Author
	Peer     Author
	PeerID   string
	Source   bool
	Review   func(Prompt, string) bool
	Workers  int
	Provider string
	pending  map[string]Draft
}

func Plan(ctx context.Context, root string, opts scanner.Options) (Result, error) {
	return PlanWithOptions(ctx, root, Options{Scan: opts})
}

func PlanWithOptions(ctx context.Context, root string, o Options) (Result, error) {
	if security.IsRepoRoot(root) != nil {
		return Result{}, errors.New("请指定仓库根目录")
	}
	files, _, err := scanner.New(o.Scan).ScanIncremental(ctx, root, nil)
	if err != nil {
		return Result{}, errors.New("无法扫描工作区")
	}
	var sources []*source
	for _, f := range files {
		sources = append(sources, &source{FileEntry: f, Test: retrieval.IsTestPath(f.Path)})
	}
	units := group(sources)
	if o.Source {
		balance(units)
	}
	return outline(units), nil
}

func acquire(root string, check bool) (string, func(), error) {
	dir, err := safeTarget(root, "wiki")
	if err != nil {
		return "", nil, err
	}
	if !check && os.MkdirAll(dir, 0700) != nil {
		return "", nil, errOutput
	}
	if _, err = security.ResolveInside(root, "wiki"); err != nil {
		return "", nil, errors.New("尚未构建 Wiki")
	}
	if check {
		return dir, func() {}, nil
	}
	lock, err := safeTarget(dir, ".building")
	if err != nil || os.Mkdir(lock, 0700) != nil {
		return "", nil, errors.New("无法获取 wiki/.building 构建锁")
	}
	return dir, func() { _ = os.Remove(lock) }, nil
}

func collect(ctx context.Context, s *storage.Store, root string, opts scanner.Options, check, writing bool) (*catalog, error) {
	var prev []model.FileEntry
	var err error
	if !check {
		prev, err = s.ListFiles()
		if err != nil {
			return nil, errors.New("读取工作区文件清单失败")
		}
	}
	files, _, err := scanner.New(opts).ScanIncremental(ctx, root, prev)
	if err != nil {
		return nil, errors.New("工作区扫描失败")
	}
	if !check {
		if _, err = incremental.Sync(s, root, files); err != nil {
			return nil, errors.New("工作区增量索引失败")
		}
	}
	return snapshot(s, root, files, writing)
}

func Generate(ctx context.Context, root string, s *storage.Store, o Options, check bool) (Result, error) {
	var r Result
	real, err := filepath.EvalSymlinks(root)
	if err != nil || !filepath.IsAbs(real) || security.IsRepoRoot(real) != nil {
		return r, errors.New("仓库根目录不可用")
	}
	dir, release, err := acquire(real, check)
	if err != nil {
		return r, err
	}
	defer release()
	old, err := previous(dir)
	if err != nil {
		return r, err
	}
	writing := o.Source || (o.Author == nil && old.SourceMode)
	c, err := collect(ctx, s.WithContext(ctx), real, o.Scan, check, writing)
	if err != nil {
		return r, err
	}
	r = outline(c.Units)
	next := manifest{Version: 1, SourceMode: writing, Inputs: c.Inputs, lines: map[string]int{}}
	for _, f := range c.Whole.Files {
		next.lines[f.Path] = f.Lines
	}
	if check {
		o.Author = nil
	}
	if err = c.authorPages(ctx, dir, old, &next, o, &r); err != nil {
		return r, err
	}
	c.attach(&r, next.Drafts)
	out, err := c.render(&r, next.Drafts)
	if err != nil {
		return r, err
	}
	if err = ctx.Err(); err != nil {
		return r, err
	}
	err = out.publish(dir, old, next, &r, check)
	if err == nil && !check {
		err = finishProgress(dir, next.progress)
	}
	return r, err
}
