package retrieval

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"repo-wiki/internal/model"
)

// scoreK 是 BM25 正分的饱和归一常数：raw/(raw+6)，把无上界的原始分压到 0~1 且保持单调。
const scoreK = 6.0

// Weights 是第二阶段六个排序维度的相对权重；非正值按 0 处理，可用维度全为 0 时回落默认权重。
// Relation 与 Freshness 预留给图谱关系距离与更新时间信号，当前 DocHit 不携带这两项，故不参与分母。
type Weights struct {
	Exact     float64
	Title     float64
	Body      float64
	Relation  float64
	Authority float64
	Freshness float64
}

// DefaultWeights 返回默认权重：正文词法分占主导，精确命中、标题与来源可信度作补充。
func DefaultWeights() Weights {
	return Weights{Exact: 0.05, Title: 0.05, Body: 0.80, Relation: 0.05, Authority: 0.10, Freshness: 0.05}
}

// Rank 是两阶段检索的第二阶段：把候选命中换算成 0~1 相关度，过滤低分、合并同路径并截断。
// maxItems 为上限且不足不补齐；minScore 比较的是归一后的相关度；maxItems<=0 返回空。
func Rank(hits []model.DocHit, taskType model.TaskType, minScore float64, maxItems int) []model.SearchItem {
	return RankWithWeights(hits, taskType, DefaultWeights(), minScore, maxItems)
}

// RankWithWeights 与 Rank 相同，但允许调用方自定义六维权重。
func RankWithWeights(hits []model.DocHit, taskType model.TaskType, weights Weights, minScore float64, maxItems int) []model.SearchItem {
	if len(hits) == 0 || maxItems <= 0 {
		return nil
	}
	if math.IsNaN(minScore) || minScore < 0 {
		minScore = 0
	}
	weights = activeWeights(weights)
	byPath := make(map[string]int, len(hits))
	ranked := make([]rankedItem, 0, len(hits))
	for _, hit := range hits {
		sig, ok := scoreHit(hit, taskType, weights)
		if !ok || sig.score < minScore {
			continue
		}
		item := model.SearchItem{
			Key: hit.Key, Status: hit.Status, Kind: sig.kind, Path: hit.Path, Title: hit.Title, Snippet: hit.Snippet,
			Score: sig.score, Confidence: itemConfidence(sig.score),
			Why: buildWhy(sig, taskType),
		}
		if hit.SourceHint != "" {
			item.Why = fmt.Sprintf("%s，相关度 %.2f", hit.SourceHint, sig.score)
		}
		key := hit.Path
		if key == "" || (hit.Kind == "memory" && hit.Key != "") {
			key = "\x00key:" + hit.Key
		}
		if pos, seen := byPath[key]; seen {
			// 相同路径只保留相关度最高的一条，避免同一文件占多个名额。
			if item.Score > ranked[pos].item.Score {
				ranked[pos] = rankedItem{item: item, raw: sig.raw}
			}
			continue
		}
		byPath[key] = len(ranked)
		ranked = append(ranked, rankedItem{item: item, raw: sig.raw})
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		a, b := ranked[i], ranked[j]
		if a.item.Score != b.item.Score {
			return a.item.Score > b.item.Score
		}
		if a.raw != b.raw {
			return a.raw > b.raw
		}
		return a.item.Path < b.item.Path
	})
	if len(ranked) > maxItems {
		ranked = ranked[:maxItems]
	}
	out := make([]model.SearchItem, len(ranked))
	for i, r := range ranked {
		out[i] = r.item
	}
	return out
}

type rankedItem struct {
	item model.SearchItem
	raw  float64
}

type hitSignals struct {
	identifierUse bool
	coverage      float64
	staticCall    bool
	raw           float64
	body          float64
	exact         float64
	title         float64
	auth          float64
	kind          string
	kindF         float64
	pathF         float64
	score         float64
}

// scoreHit 计算单条命中的相关度：基础分是可用维度信号的加权平均，再按任务与路径因子做
// 1-(1-base)^factor 单调提升，避免乘法后截断到 1 造成同分。
func scoreHit(hit model.DocHit, task model.TaskType, weights Weights) (hitSignals, bool) {
	raw, ok := positiveScore(hit.Score)
	if !ok {
		return hitSignals{}, false
	}
	kind := canonicalKind(hit.Kind)
	sig := hitSignals{raw: raw, kind: kind, body: raw / (raw + scoreK)}
	if isExactKind(kind) || hit.ExactSymbol {
		sig.exact = 1
	}
	if strings.TrimSpace(hit.Title) != "" {
		sig.title = 1
	}
	sig.auth = kindAuthority[kind]
	denom := weights.Exact + weights.Title + weights.Body + weights.Authority
	base := (weights.Exact*sig.exact + weights.Title*sig.title + weights.Body*sig.body + weights.Authority*sig.auth) / denom
	// 小语料中高频词的 BM25 接近零，独立的结构证据仍然有效。
	if hit.ExactSymbol {
		base = max(base, 0.72)
	}
	if hit.IdentifierUse {
		sig.identifierUse = true
		base = max(base, 0.48)
	}
	if hit.StaticCall {
		sig.staticCall = true
		base = max(base, 0.42)
	}
	if hit.Coverage > 0 {
		sig.coverage = hit.Coverage
		base = max(base, 0.25+0.35*clamp01(hit.Coverage))
	}
	if hit.Status != "" {
		base = max(base, 0.22)
		if hit.Status == model.StatusPossiblyStale {
			base *= 0.8
		}
	}
	base = clamp01(base)
	sig.kindF = kindFactor(task, kind)
	sig.pathF = pathFactor(task, hit.Path)
	factor := clamp(sig.kindF*sig.pathF, 0.5, 2.0)
	sig.score = 1 - math.Pow(1-base, factor)
	return sig, true
}

func positiveScore(s float64) (float64, bool) {
	if math.IsNaN(s) || math.IsInf(s, 0) {
		return 0, false
	}
	if s < 0 {
		s = -s
	}
	return s, true
}

func activeWeights(w Weights) Weights {
	w.Exact = max(0, w.Exact)
	w.Title = max(0, w.Title)
	w.Body = max(0, w.Body)
	w.Authority = max(0, w.Authority)
	w.Relation = max(0, w.Relation)
	w.Freshness = max(0, w.Freshness)
	if w.Exact+w.Title+w.Body+w.Authority <= 0 {
		return DefaultWeights()
	}
	return w
}

func clamp01(v float64) float64 {
	return clamp(v, 0, 1)
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func buildWhy(sig hitSignals, task model.TaskType) string {
	var b strings.Builder
	fmt.Fprintf(&b, "词法分 %.2f 归一 %.2f；类型 %s", sig.raw, sig.body, kindLabel(sig.kind))
	if task != "" && sig.kindF != 1 {
		fmt.Fprintf(&b, "；任务 %s 加权 ×%.2f", task, sig.kindF)
	}
	if sig.pathF != 1 {
		fmt.Fprintf(&b, "；路径加权 ×%.2f", sig.pathF)
	}
	if sig.identifierUse {
		b.WriteString("，源码标识符引用")
	}
	if sig.staticCall {
		b.WriteString("；静态调用关联")
	}
	if sig.coverage > 0 {
		fmt.Fprintf(&b, "；词组覆盖率 %.0f%%", 100*sig.coverage)
	}
	if sig.exact > 0 {
		b.WriteString("；精确对象命中")
	}
	if sig.title > 0 {
		b.WriteString("；带标题")
	}
	if sig.exact == 0 && sig.title == 0 {
		b.WriteString("；正文词法命中")
	}
	fmt.Fprintf(&b, "；最终 %.2f", sig.score)
	return b.String()
}
