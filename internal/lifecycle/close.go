// close 实施任务结束维护：识别受影响知识、标记待复核并生成建议，不自动写入。
package lifecycle

import (
	"context"
	"errors"
	"path/filepath"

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
	changes, err := resolveChanges(store.Context(), repoRoot, in)
	if err != nil {
		return out, err
	}
	out.Changes = changes
	if len(changes) == 0 {
		out.Summary = "本轮没有检测到代码变更，无需维护知识"
		out.SuggestedActions = append(out.SuggestedActions, "如本轮有新的发现或决策，请用 kb_knowledge_write 补充并注明证据")
		return out, nil
	}
	impacts, gaps, err := AnalyzeImpact(store, changes)
	if err != nil {
		return out, err
	}
	out.Gaps = gaps
	out.AffectedDocs, out.StaleMarked = closeSuggestions(impacts)
	if len(out.StaleMarked) > 0 {
		if _, err := MarkPossiblyStale(store.Shared(), out.StaleMarked, "本轮修改的源码文件与知识来源重叠"); err != nil {
			return CloseOutcome{}, err
		}
	}
	out.SuggestedActions = buildActions(in, out)
	out.Summary = buildSummary(changes, out)
	return out, nil
}

func resolveChanges(ctx context.Context, repoRoot string, in CloseInput) ([]model.Change, error) {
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
	changes, err := gitdiff.WorkingChangesContext(ctx, repoRoot)
	if err != nil {
		return nil, err
	}
	return changes, nil
}

func closeSuggestions(impacts []Impact) ([]CloseSuggestion, []string) {
	affected := []CloseSuggestion{}
	stale := []string{}
	positions := map[string]int{}
	for _, hit := range impacts {
		pos, exists := positions[hit.DocKey]
		if exists && (!hit.Source || affected[pos].NeedsReverify) {
			continue
		}
		status := hit.KnowledgeStatus
		sug := CloseSuggestion{DocKey: hit.DocKey, Path: hit.DocPath, Kind: hit.DocKind, OldStatus: status, NewStatus: status, Reason: hit.Basis + " " + hit.MatchedPath}
		if hit.Source && (status == model.StatusVerified || status == model.StatusPending) {
			sug.NeedsReverify = true
			sug.NewStatus = model.StatusPossiblyStale
			stale = append(stale, hit.DocKey)
		}
		if exists {
			affected[pos] = sug
		} else {
			positions[hit.DocKey] = len(affected)
			affected = append(affected, sug)
		}
	}
	return affected, stale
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
