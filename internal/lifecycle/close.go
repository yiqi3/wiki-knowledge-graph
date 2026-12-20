// close 实施任务结束维护：识别受影响知识、标记待复核并生成建议，不自动写入。
package lifecycle

import (
	"errors"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"repo-wiki/internal/gitdiff"
	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

// CloseSession 汇总本轮变更对知识的影响；只标记风险与给出建议，不自动写入未验证知识。
func CloseSession(store *storage.Store, repoRoot string, in CloseInput) (CloseOutcome, error) {
	if store == nil {
		return CloseOutcome{}, errors.New("存储未打开")
	}
	out := CloseOutcome{
		Changes: []model.Change{}, AffectedDocs: []CloseSuggestion{},
		StaleMarked: []string{}, SuggestedActions: []string{}, Gaps: []string{},
	}
	changes, err := resolveChanges(repoRoot, in)
	if err != nil {
		return out, err
	}
	out.Changes = changes
	changedPaths := make(map[string]bool, len(changes))
	for _, c := range changes {
		changedPaths[normalizePath(c.Path)] = true
	}
	if len(changedPaths) == 0 {
		out.Summary = "本轮没有检测到代码变更，无需维护知识"
		out.SuggestedActions = append(out.SuggestedActions, "如本轮有新的发现或决策，请用 kb_knowledge_write 补充并注明证据")
		return out, nil
	}
	docs, err := store.ListDocs()
	if err != nil {
		return out, err
	}
	metas, err := store.ListDocMetas()
	if err != nil {
		return out, err
	}
	metaByKey := make(map[string]model.DocMeta, len(metas))
	for _, m := range metas {
		metaByKey[m.Key] = m
	}
	staleKeys := make([]string, 0)
	reason := "本轮修改的源码文件与知识来源重叠"
	for _, d := range docs {
		meta := metaByKey[d.Key]
		hit, hitPath := docHit(d, meta, changedPaths)
		if !hit {
			continue
		}
		sug := CloseSuggestion{DocKey: d.Key, Path: d.Path, Kind: d.Kind, OldStatus: meta.Status,
			NewStatus: meta.Status, Reason: "来源文件 " + hitPath + " 在本轮被修改"}
		if metaMatchesAnySource(meta, changedPaths) && meta.Status != model.StatusDeprecated && meta.Status != model.StatusPossiblyStale {
			sug.NeedsReverify = true
			sug.NewStatus = model.StatusPossiblyStale
			staleKeys = append(staleKeys, d.Key)
		}
		out.AffectedDocs = append(out.AffectedDocs, sug)
	}
	sort.Slice(out.AffectedDocs, func(i, j int) bool { return out.AffectedDocs[i].DocKey < out.AffectedDocs[j].DocKey })
	if len(staleKeys) > 0 {
		if _, err := MarkPossiblyStale(store, staleKeys, reason); err != nil {
			return out, err
		}
		out.StaleMarked = append(out.StaleMarked, staleKeys...)
	}
	out.Gaps = unmatchedChanges(changedPaths, metas)
	out.SuggestedActions = buildActions(in, out)
	out.Summary = buildSummary(changes, out)
	return out, nil
}

func resolveChanges(repoRoot string, in CloseInput) ([]model.Change, error) {
	if len(in.ChangedFiles) > 0 {
		changes := make([]model.Change, 0, len(in.ChangedFiles))
		for _, p := range in.ChangedFiles {
			if strings.TrimSpace(p) == "" {
				continue
			}
			changes = append(changes, model.Change{Path: filepath.ToSlash(strings.TrimSpace(p)), Status: "modified"})
		}
		return changes, nil
	}
	if strings.TrimSpace(repoRoot) == "" {
		return nil, errors.New("缺少仓库根目录，无法获取 Git 差异")
	}
	changes, err := gitdiff.WorkingChanges(repoRoot)
	if err != nil {
		return nil, err
	}
	return changes, nil
}

// docHit 判断文档是否受本轮变更影响：先看元数据来源文件，再看文档路径。
func docHit(d model.Doc, meta model.DocMeta, changed map[string]bool) (bool, string) {
	if p, ok := firstHit(meta.SourceFiles, changed); ok {
		return true, p
	}
	if p, ok := firstHit([]string{d.Path}, changed); ok {
		return true, p
	}
	return false, ""
}

func firstHit(paths []string, changed map[string]bool) (string, bool) {
	for _, p := range paths {
		n := normalizePath(p)
		if n == "" {
			continue
		}
		if changed[n] {
			return n, true
		}
	}
	return "", false
}

func metaMatchesAnySource(meta model.DocMeta, changed map[string]bool) bool {
	_, ok := firstHit(meta.SourceFiles, changed)
	return ok
}

func normalizePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	p = filepath.ToSlash(p)
	return strings.TrimPrefix(p, "./")
}

// unmatchedChanges 列出没有对应知识来源的变更文件，提示需要补知识。
func unmatchedChanges(changed map[string]bool, metas []model.DocMeta) []string {
	covered := make(map[string]bool)
	for _, m := range metas {
		for _, s := range m.SourceFiles {
			covered[normalizePath(s)] = true
		}
	}
	gaps := make([]string, 0)
	for p := range changed {
		if !covered[p] {
			gaps = append(gaps, p)
		}
	}
	sort.Strings(gaps)
	return gaps
}

func buildActions(in CloseInput, out CloseOutcome) []string {
	actions := make([]string, 0)
	if len(out.StaleMarked) > 0 {
		actions = append(actions, "以下知识的来源文件已修改，已标记为可能过期，请用源码复核后更新状态："+strings.Join(out.StaleMarked, "、"))
	}
	if len(out.Gaps) > 0 {
		actions = append(actions, "以下变更文件没有对应的知识来源，如包含重要结论请补充知识与证据："+strings.Join(out.Gaps, "、"))
	}
	if len(in.Decisions) > 0 {
		actions = append(actions, "本轮决策需经你确认后再写入已验证知识："+strings.Join(in.Decisions, "；"))
	}
	if len(in.Findings) > 0 {
		actions = append(actions, "本轮发现建议先以待验证状态写入，补充源码依据后再升级为已验证："+strings.Join(in.Findings, "；"))
	}
	if len(in.Issues) > 0 {
		actions = append(actions, "本轮遇到的问题可记为待验证知识，避免下次重复排查："+strings.Join(in.Issues, "；"))
	}
	if len(in.VerifiedResults) > 0 {
		actions = append(actions, "以下已验证结果可升级为已验证知识并注明依据："+strings.Join(in.VerifiedResults, "；"))
	}
	return actions
}

func buildSummary(changes []model.Change, out CloseOutcome) string {
	return "本轮变更 " + strconv.Itoa(len(changes)) + " 个文件，受影响知识 " + strconv.Itoa(len(out.AffectedDocs)) +
		" 条，已标记可能过期 " + strconv.Itoa(len(out.StaleMarked)) + " 条，未覆盖变更 " + strconv.Itoa(len(out.Gaps)) + " 个"
}
