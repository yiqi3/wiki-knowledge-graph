package context

import (
	"context"
	"path"
	"regexp"
	"slices"
	"strings"

	"repo-wiki/internal/model"
)

// 并列子问题可能分布在不同文件。只对列举型问题扩展常见技术概念，同义词共用一次命中。
var concepts = []struct{ zh, en string }{
	{"解析", "parse parser"}, {"十六进制", "hex hexadecimal"}, {"二进制", "binary"}, {"字符串", "string"},
	{"文本", "text"}, {"编码|编解码|序列化", "encode marshal"}, {"解码|编解码|反序列化", "decode unmarshal"},
	{"空值|可空", "null nullable"}, {"数据库", "database sql"}, {"扫描", "scan scanner"}, {"驱动", "driver"},
	{"时间", "time"}, {"时钟", "clock"}, {"节点", "node"}, {"接口", "interface"}, {"版本", "version"},
	{"随机", "random rand"}, {"散列|哈希", "hash"}, {"生成器|构造器|生成方式", "new generate"},
	{"文件", "file"}, {"网址|链接", "url"}, {"可执行", "executable exec"}, {"回调", "callback programmatic"},
	{"服务端|服务器", "server"}, {"客户端", "client"}, {"会话", "session"}, {"传输", "transport"},
	{"配置", "config settings"}, {"缓存", "cache"}, {"日志", "log logging"}, {"权限", "permissions"},
	{"路由", "router routes"}, {"中间件", "middleware"}, {"请求", "request"}, {"响应", "response"},
	{"导入", "import"}, {"导出", "export"}, {"读取", "read reader"}, {"写入", "write writer"},
}

var numbers = regexp.MustCompile(`[0-9]+`)
var relatedUses = regexp.MustCompile(`(?:并|还|和|及|也|或|、).{0,4}(?:使用|用|依赖|引用|调用)`)
var orderedTopics = regexp.MustCompile(`、|分别|各自|一并|一起看|同时检查`)

func conceptGroups(query string, ids []string) [][]string {
	var out [][]string
	for _, pair := range concepts {
		for _, key := range strings.Split(pair.zh, "|") {
			if strings.Contains(query, key) {
				out = append(out, strings.Fields(pair.en))
				break
			}
		}
	}
	seen := map[string]bool{}
	for _, group := range out {
		for _, term := range group {
			seen[term] = true
		}
	}
	for _, id := range ids {
		word := strings.ToLower(id)
		if strings.ToUpper(id) == id && len(id) > 1 && !seen[word] {
			out = append(out, []string{id})
			seen[word] = true
		}
	}
	return out[:min(16, len(out))]
}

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
	var hits []model.DocHit
	for _, f := range files {
		if f.peak < 4 && (f.groups < 2 || f.score < 3) {
			continue
		}
		h := f.hit
		h.Score = float64(f.score+2*f.peak) / 3
		h.Coverage = min(1, h.Score/8)
		hits = append(hits, h)
	}
	return preferProduction(hits, query), nil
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
			if len(matches) == 1 && score == 3 {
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
