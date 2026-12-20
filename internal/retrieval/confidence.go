package retrieval

import (
	"math"

	"repo-wiki/internal/model"
)

// 三档阈值是置信度判定与单条 Confidence 的唯一来源，调参只改这里。
const (
	highThreshold   = 0.60
	mediumThreshold = 0.30
	highGap         = 0.10
)

// ConfidenceOf 按三条规则判定整体置信度：
// 无结果或最高分低于 0.30 为 low；最高分不低于 0.60 且与第二名拉开至少 0.10（或仅一条）为 high；
// 其余为 medium；多条高分并列视为存在歧义，不判 high。
func ConfidenceOf(items []model.SearchItem) model.Confidence {
	if len(items) == 0 {
		return model.ConfidenceLow
	}
	top, second := topTwoScores(items)
	if top < mediumThreshold {
		return model.ConfidenceLow
	}
	if top >= highThreshold && (len(items) == 1 || top-second >= highGap) {
		return model.ConfidenceHigh
	}
	return model.ConfidenceMedium
}

// IsLowConfidence 判断当前结果是否应明确返回「未找到足够相关信息」。
func IsLowConfidence(items []model.SearchItem) bool {
	return ConfidenceOf(items) == model.ConfidenceLow
}

func itemConfidence(score float64) model.Confidence {
	switch {
	case score >= highThreshold:
		return model.ConfidenceHigh
	case score >= mediumThreshold:
		return model.ConfidenceMedium
	default:
		return model.ConfidenceLow
	}
}

func topTwoScores(items []model.SearchItem) (float64, float64) {
	top, second := math.Inf(-1), math.Inf(-1)
	for _, it := range items {
		s := it.Score
		switch {
		case s > top:
			second = top
			top = s
		case s > second:
			second = s
		}
	}
	if len(items) == 1 {
		second = 0
	}
	return top, second
}
