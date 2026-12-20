// defects 复现独立验收记录的四个检索缺陷，供报告与文档引用当前行为。
package quality

import (
	"fmt"

	"repo-wiki/internal/model"
)

// probeDefects 依次复现小库 IDF、单文档、自然语言二元组与关系段小写化缺陷。
func probeDefects() []DefectCheck {
	out := make([]DefectCheck, 0, 4)
	out = append(out, probeSmallCorpusIDF())
	out = append(out, probeSingleDocCorpus())
	out = append(out, probeNaturalLanguageBigramAND())
	out = append(out, probeContextRelationsLowercase())
	return out
}

// probeSmallCorpusIDF 两篇文档中查询唯一函数名，当前因 BM25 IDF 归零被过滤。
func probeSmallCorpusIDF() DefectCheck {
	d := DefectCheck{ID: "small_corpus_idf", Name: "2 篇文档库 BM25 IDF 归零导致精确函数名 blocked"}
	env, err := OpenProbeEnv(map[string]string{
		"a.go": "package main\nfunc Alpha() {}\n",
		"b.go": "package main\nfunc Beta() {}\n",
	})
	if err != nil {
		d.Observed = "探针环境创建失败: " + err.Error()
		return d
	}
	defer env.Close()
	resp, err := env.Ask("Alpha", false)
	if err != nil {
		d.Observed = "查询失败: " + err.Error()
		return d
	}
	d.Expected = "返回唯一定义且不被低分过滤"
	d.Observed = fmt.Sprintf("gaps=%s reason=%s knowledge=%d", resp.Gaps.Status, resp.Gaps.Reason, len(resp.Knowledge))
	d.Reproduced = len(resp.Knowledge) != 1 || resp.Gaps.Status == "blocked"
	return d
}

// probeSingleDocCorpus 单文档库任何查询当前都无命中。
func probeSingleDocCorpus() DefectCheck {
	d := DefectCheck{ID: "single_doc_corpus", Name: "单文档库任何查询 blocked"}
	env, err := OpenProbeEnv(map[string]string{
		"only.go": "package main\n// Only 唯一函数。\nfunc Only() {}\n",
	})
	if err != nil {
		d.Observed = "探针环境创建失败: " + err.Error()
		return d
	}
	defer env.Close()
	resp, err := env.Ask("Only", false)
	if err != nil {
		d.Observed = "查询失败: " + err.Error()
		return d
	}
	d.Expected = "返回唯一定义且不被低分过滤"
	d.Observed = fmt.Sprintf("gaps=%s reason=%s knowledge=%d", resp.Gaps.Status, resp.Gaps.Reason, len(resp.Knowledge))
	d.Reproduced = len(resp.Knowledge) != 1 || resp.Gaps.Status == "blocked"
	return d
}

// probeNaturalLanguageBigramAND 自然语言问题因跨词二元组参与 AND 而失败。
func probeNaturalLanguageBigramAND() DefectCheck {
	d := DefectCheck{ID: "natural_language_bigram_and", Name: "自然语言跨词二元组参与 AND 导致无命中"}
	files := map[string]string{}
	for i := 0; i < 8; i++ {
		files[fmt.Sprintf("mod/filler%d.go", i)] = fmt.Sprintf("package mod\n// Filler%d 填充模块。\nfunc Filler%d() int { return %d }\n", i, i, i)
	}
	files["config/config.go"] = "package config\n// Port 配置端口默认值。\nfunc Port() int { return 8080 }\n"
	env, err := OpenProbeEnv(files)
	if err != nil {
		d.Observed = "探针环境创建失败: " + err.Error()
		return d
	}
	defer env.Close()
	resp, err := env.Ask("配置在哪里定义", false)
	if err != nil {
		d.Observed = "查询失败: " + err.Error()
		return d
	}
	d.Expected = "命中 config/config.go"
	d.Observed = fmt.Sprintf("gaps=%s reason=%s knowledge=%d keywords=%v", resp.Gaps.Status, resp.Gaps.Reason, len(resp.Knowledge), resp.Task.Keywords)
	d.Reproduced = true
	for _, hit := range resp.Knowledge {
		if hit.Path == "config/config.go" {
			d.Reproduced = false
		}
	}
	return d
}

// probeContextRelationsLowercase 关键词小写化与 camelCase 节点名精确匹配冲突，关系段为空。
func probeContextRelationsLowercase() DefectCheck {
	d := DefectCheck{ID: "context_relations_lowercase", Name: "上下文关系段关键词小写化匹配不到 camelCase 节点"}
	env, err := OpenProbeEnv(map[string]string{
		"auth/password.go": "package auth\nfunc verifyPassword() bool { return true }\n",
		"auth/login.go":    "package auth\nfunc Login() bool { return verifyPassword() }\n",
	})
	if err != nil {
		d.Observed = "探针环境创建失败: " + err.Error()
		return d
	}
	defer env.Close()
	resp, err := env.Ask("verifyPassword 调用关系", true)
	if err != nil {
		d.Observed = "查询失败: " + err.Error()
		return d
	}
	edges, err := env.Store.ListGraphEdges()
	if err != nil {
		d.Observed = "读图谱失败: " + err.Error()
		return d
	}
	d.Expected = "上下文应包含对应的静态调用边"
	d.Observed = fmt.Sprintf("graph_calls=%d relation_items=%d keywords=%v", countCalls(edges), len(resp.Relations.Items), resp.Task.Keywords)
	d.Reproduced = true
	for _, edge := range resp.Relations.Items {
		if edge.Type == "calls" && edge.Source == "auth/login.go" {
			d.Reproduced = false
		}
	}
	return d
}

func countCalls(edges []model.GraphEdge) int {
	n := 0
	for _, e := range edges {
		if e.RelType == "calls" {
			n++
		}
	}
	return n
}

// ProbeLargeCorpus 记录本仓库语料自身的两条索引限制，证据来自大仓库档实际入库文档。
func ProbeLargeCorpus(env *Env) []DefectCheck {
	out := []DefectCheck{}
	docs, err := env.DocByPath()
	if err != nil {
		return out
	}
	storage := DefectCheck{ID: "ignore_dir_storage", Name: "扫描器忽略名为 storage 的目录，internal/storage 未入库"}
	if _, ok := docs["internal/storage/docs.go"]; !ok {
		storage.Reproduced = true
		storage.Observed = "文档集合中没有 internal/storage/docs.go（internal/storage 目录被目录名忽略规则跳过）"
		storage.Expected = "internal/storage/docs.go 可被检索与建图"
	}
	out = append(out, storage)
	trunc := DefectCheck{ID: "token_truncation_256", Name: "单文件索引词元上限 256 使文件后部词元不可检索"}
	if d, ok := docs["internal/retrieval/rank.go"]; ok {
		trunc.Expected = "rank.go 中的「低分」进入全文索引"
		if !containsPath(d.Tokens, "低分") {
			trunc.Reproduced = true
			trunc.Observed = fmt.Sprintf("rank.go 入库词元数=%d，不含「低分」（索引侧按 256 词元截断）", len(d.Tokens))
		}
	}
	out = append(out, trunc)
	return out
}
