package context

import (
	"context"
	"path"
	"regexp"
	"slices"
	"strings"

	"repo-wiki/internal/model"
)

var numbers = regexp.MustCompile(`[0-9]+`)
var relatedUses = regexp.MustCompile(`(?:并|还|和|及|也|或|、).{0,4}(?:使用|用|依赖|引用|调用)`)
var orderedTopics = regexp.MustCompile(`、|分别|各自|一并|一起看|同时检查`)

type topicFile struct {
	hit         model.DocHit
	score, peak int
	groups      int
}

func (e *Engine) topicHits(ctx context.Context, query string, ids []string, limit int) ([]model.DocHit, error) {
	groups := conceptGroups(query, ids)
	if len(groups) < 2 {
		return nil, nil
	}
	digits := numbers.FindAllString(query, 8)
	files := map[string]*topicFile{}
	matched := 0
	for _, words := range groups {
		group, err := e.searchConcept(ctx, words, digits, max(48, limit))
		if err != nil {
			return nil, err
		}
		if len(group) > 0 {
			matched++
		} else if strings.ToUpper(words[0]) == words[0] {
			// 未知缩写不能只凭旁边的通用概念作答。
			return nil, nil
		}
		for k, c := range group {
			current := files[k]
			if current == nil {
				current = &topicFile{}
				files[k] = current
			}
			current.groups++
			current.score += c.score
			if current.peak < c.score {
				current.hit = c.hit
				current.peak = c.score
			}
		}
	}
	if matched < 2 {
		return nil, nil
	}
	return rankConcepts(files, query), nil
}

func rankConcepts(files map[string]*topicFile, query string) []model.DocHit {
	var hits []model.DocHit
	single := !orderedTopics.MatchString(query)
	for _, f := range files {
		if single && f.groups < 2 {
			continue
		}
		if f.peak < 4 && (f.groups < 2 || f.score < 3) {
			continue
		}
		h := f.hit
		h.Score = float64(f.score+2*f.peak) / 3
		h.Coverage = min(1, h.Score/8)
		hits = append(hits, h)
	}
	hits = preferProduction(hits, query)
	if single {
		best := 0.0
		for _, h := range hits {
			best = max(best, h.Score)
		}
		// 定位单个实现时，分散在多个文件里的宽泛词不能相互作证。
		hits = slices.DeleteFunc(hits, func(h model.DocHit) bool { return h.Score < best })
	}
	return hits
}

type conceptStore interface {
	ConceptSymbols(string, int) ([]model.DocHit, error)
}

func (e *Engine) searchConcept(ctx context.Context, words, digits []string, limit int) (map[string]topicFile, error) {
	found := map[string]topicFile{}
	for _, term := range words {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		word := strings.ToLower(term)
		matches, err := e.termHits(word, nil, limit)
		if err != nil {
			return nil, err
		}
		for _, h := range matches {
			if h.Kind != "file" {
				continue
			}
			score := conceptScore(h, word, digits, term != word)
			// 只在一处正文出现的专有概念不能被四处分布的通用方法名淹没。
			if len(matches) == 1 && score > 0 && score < 4 && strings.Contains(strings.ToLower(h.Snippet), word) {
				score = 6
			}
			if found[h.Key].score < score {
				found[h.Key] = topicFile{hit: h, score: score}
			}
		}
		if s, ok := e.store.(conceptStore); ok && word == term {
			defs, err := s.ConceptSymbols(word, limit)
			if err != nil {
				return nil, err
			}
			for _, h := range defs {
				// 定义比注释直接。同一个概念的文件名和定义不重复计分。
				found[h.Key] = topicFile{hit: h, score: max(found[h.Key].score, 5)}
			}
		}
	}
	return found, nil
}

func conceptScore(h model.DocHit, word string, digits []string, acronym bool) int {
	base := strings.ToLower(path.Base(h.Path))
	stem := strings.TrimSuffix(base, path.Ext(base))
	// 全文索引中高频词的逆文档频率接近零。项目通用缩写不单独提升同名文件。
	if acronym && h.Score < 0.001 {
		return 1
	}
	switch {
	case stem == word:
		return 7
	case strings.HasPrefix(stem, word):
		if suffix := numbers.FindString(stem); suffix != "" && len(digits) > 0 {
			if !slices.Contains(digits, suffix) {
				return 0
			}
			return 8
		}
		return 6
	case h.Score < 0.001:
		return 0
	case h.Score >= 2 && strings.Contains(strings.ToLower(h.Snippet), word):
		return 3
	default:
		return 1
	}
}

func canTranslate(query string, ids []string) bool {
	if orderedTopics.MatchString(query) || !questions.MatchString(query) {
		return false
	}
	for _, id := range queryNames(query, ids) {
		if id != strings.ToUpper(id) || strings.Contains(id, "_") {
			return false
		}
	}
	return true
}
