// ingest 编排入库：校验来源、按状态与去重规则预览，再经生命周期写入。
package ingest

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"repo-wiki/internal/lifecycle"
	"repo-wiki/internal/model"
	"repo-wiki/internal/security"
	"repo-wiki/internal/storage"
)

// FromExport 将导出目录中的卡片写入项目库；导出一律以待验证状态入库，不自动标为 verified。
func FromExport(store *storage.Store, projectID string, opts Options) (Report, error) {
	rep := Report{ProjectID: projectID, DryRun: opts.DryRun, Items: []Item{}}
	if store == nil {
		return rep, errors.New("存储未打开")
	}
	if strings.TrimSpace(opts.WikiDir) == "" {
		return rep, errors.New("缺少导出 wiki 目录")
	}
	if _, err := os.Stat(opts.WikiDir); err != nil {
		return rep, errors.New("导出目录不存在")
	}
	lang := strings.TrimSpace(opts.Lang)
	if lang == "" {
		lang = "zh"
	}
	if opts.KnowledgeDir != "" {
		if !opts.DryRun {
			if err := os.MkdirAll(opts.KnowledgeDir, 0o700); err != nil {
				return rep, errors.New("创建目标知识目录失败")
			}
			if err := security.EnsureInside(opts.KnowledgeDir, opts.KnowledgeDir); err != nil {
				return rep, errors.New("目标知识目录不合法")
			}
		}
	}
	c, skipped, err := loadCards(opts.WikiDir, lang)
	if err != nil {
		return rep, err
	}
	rep.Scanned = len(c) + len(skipped)
	rep.Items = append(rep.Items, skipped...)
	rep.Skipped += len(skipped)
	docs, err := store.ListDocs()
	if err != nil {
		return rep, err
	}
	existingDoc := make(map[string]model.Doc, len(docs))
	for _, d := range docs {
		existingDoc[d.Key] = d
	}
	metas, err := store.ListDocMetas()
	if err != nil {
		return rep, err
	}
	existingMeta := make(map[string]model.DocMeta, len(metas))
	for _, m := range metas {
		existingMeta[m.Key] = m
	}
	seen := map[string]bool{}
	for _, item := range c {
		if seen[item.Path] {
			rep.Skipped++
			rep.Items = append(rep.Items, Item{Path: item.Path, Action: ActionSkip, Reason: "导出路径重复，已跳过"})
			continue
		}
		seen[item.Path] = true
		itemOut, err := processCard(store, item, opts, existingDoc[item.Key], existingMeta[item.Key])
		if err != nil {
			return rep, err
		}
		count(&rep, itemOut)
		rep.Items = append(rep.Items, itemOut)
	}
	rep.Notes = append(rep.Notes, "导出卡片一律以 pending_verification 入库；审核确认后可经现有写入流程标记为 verified")
	return rep, nil
}

func processCard(store *storage.Store, c card, opts Options, oldDoc model.Doc, oldMeta model.DocMeta) (Item, error) {
	in := lifecycle.WriteInput{
		DocKey: c.Key, Path: c.Path, Kind: "card", Title: c.Title, Body: c.Body,
		Status: model.StatusPending, Basis: c.Basis, Module: c.Module, SourceFiles: c.Sources, Actor: "ai",
	}
	hasOld := oldDoc.Key != ""
	hasMeta := oldMeta.Key != ""
	if hasOld && hasMeta && oldDoc.Body == in.Body && oldDoc.Title == in.Title &&
		oldMeta.Status == model.StatusPending &&
		strings.Join(oldMeta.SourceFiles, "\n") == strings.Join(in.SourceFiles, "\n") &&
		oldMeta.Basis == in.Basis {
		return Item{Path: c.Path, Key: c.Key, Title: c.Title, Action: ActionUnchanged, Version: oldMeta.Version}, nil
	}
	if hasOld && hasMeta && oldMeta.Status == model.StatusVerified && !lifecycle.CanOverrideVerified(in, oldMeta) {
		return Item{Path: c.Path, Key: c.Key, Title: c.Title, Action: ActionConflict, Version: oldMeta.Version, Reason: "与已验证知识冲突且证据不足"}, nil
	}
	action := ActionInsert
	if hasMeta {
		action = ActionUpdate
	}
	if opts.DryRun {
		return Item{Path: c.Path, Key: c.Key, Title: c.Title, Action: action, Version: oldMeta.Version}, nil
	}
	var out lifecycle.WriteOutcome
	var err error
	if opts.KnowledgeDir != "" {
		target, terr := security.ResolveForWrite(opts.KnowledgeDir, filepath.FromSlash(c.KindPath()))
		if terr != nil {
			return Item{}, errors.New("知识目标路径不合法")
		}
		out, err = lifecycle.WriteKnowledgeFile(store, in, target, []byte(c.Body))
	} else {
		out, err = lifecycle.WriteKnowledge(store, in, "")
	}
	if err != nil {
		return Item{}, err
	}
	if !out.Written {
		return Item{Path: c.Path, Key: c.Key, Title: c.Title, Action: ActionConflict, Version: out.Version, Reason: out.Note}, nil
	}
	return Item{Path: c.Path, Key: c.Key, Title: c.Title, Action: action, Version: out.Version}, nil
}

func count(rep *Report, item Item) {
	switch item.Action {
	case ActionInsert:
		rep.Inserted++
	case ActionUpdate:
		rep.Updated++
	case ActionUnchanged:
		rep.Unchanged++
	case ActionConflict:
		rep.Conflicts++
	case ActionSkip:
		rep.Skipped++
	}
}
