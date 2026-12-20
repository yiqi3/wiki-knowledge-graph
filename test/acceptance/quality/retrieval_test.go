// retrieval_test 独立复算检索质量指标：不读取实现者的标注与脚本。
package qualityaccept

import (
	"testing"
)

// question 的 relevant 是人工标注的答案文件；style 区分自然语言与关键词查询。
type question struct {
	id       string
	query    string
	style    string
	relevant []string
}

func sampleRepo() map[string]string {
	return map[string]string{
		"config/config.go": `package config
// Config 是服务配置，包含端口与数据目录。
type Config struct { Port int; DataDir string }
// Default 返回默认配置值。
func Default() Config { return Config{Port: 8080, DataDir: ".data"} }
`,
		"auth/password.go": `package auth
// verifyPassword 校验账号密码哈希是否匹配。
func verifyPassword(hash, plain string) bool { return hash == plain }
`,
		"auth/login.go": `package auth
// Login 校验账号密码并创建登录会话。
func Login(user, pass string) bool {
	return verifyPassword(user, pass)
}
`,
		"order/discount.go": `package order
// discount 计算满减折扣金额。
func discount(total int) int {
	if total > 100 { return 20 }
	return 0
}
`,
		"order/price.go": `package order
// CalcTotal 计算订单总金额并应用折扣。
func CalcTotal(total int) int {
	return total - discount(total)
}
`,
		"README.md": "# 示例项目\n配置在 config/config.go 定义，登录在 auth/login.go 实现。\n",
	}
}

func sampleQuestions() []question {
	return []question{
		{"q1", "Config 配置在哪里定义", "natural", []string{"config/config.go"}},
		{"q2", "默认配置值 Default", "keyword", []string{"config/config.go"}},
		{"q3", "verifyPassword 校验账号密码", "keyword", []string{"auth/password.go"}},
		{"q4", "谁调用 verifyPassword", "natural", []string{"auth/login.go"}},
		{"q5", "Login 登录会话", "keyword", []string{"auth/login.go"}},
		{"q6", "CalcTotal 订单总金额", "keyword", []string{"order/price.go"}},
		{"q7", "discount 满减折扣", "keyword", []string{"order/discount.go"}},
		{"q8", "登录流程怎么实现", "natural", []string{"auth/login.go"}},
		{"q9", "订单金额怎么计算", "natural", []string{"order/price.go"}},
		{"q10", "配置默认值是多少", "natural", []string{"config/config.go"}},
	}
}

// TestIndependentRetrievalMetrics 独立复算：Recall@5、Precision@5 的两种分母、MRR、无关结果比例。
func TestIndependentRetrievalMetrics(t *testing.T) {
	env := newProject(t, sampleRepo())
	qs := sampleQuestions()
	var recallSum, precision5Sum, precisionKSum, mrrSum float64
	var totalReturned, totalIrrelevant, totalRelevant, totalHits int
	for _, q := range qs {
		resp := ask(t, env.store, q.query, false)
		paths := pathsOf(resp)
		relSet := make(map[string]bool, len(q.relevant))
		for _, r := range q.relevant {
			relSet[r] = true
		}
		hits, firstRel := 0, 0
		for i, p := range paths {
			if relSet[p] {
				hits++
				if firstRel == 0 {
					firstRel = i + 1
				}
			}
		}
		totalReturned += len(paths)
		totalIrrelevant += len(paths) - hits
		totalRelevant += len(q.relevant)
		totalHits += hits
		precision5 := float64(hits) / 5.0
		precisionK := 0.0
		if len(paths) > 0 {
			precisionK = float64(hits) / float64(len(paths))
		}
		mrr := 0.0
		if firstRel > 0 {
			mrr = 1.0 / float64(firstRel)
		}
		if len(q.relevant) > 0 {
			recallSum += float64(hits) / float64(len(q.relevant))
		}
		precision5Sum += precision5
		precisionKSum += precisionK
		mrrSum += mrr
		t.Logf("%s [%s] %q -> paths=%v hits=%d recall=%.2f p@5=%.2f p@k=%.2f mrr=%.2f gaps=%s",
			q.id, q.style, q.query, paths, hits, float64(hits)/float64(len(q.relevant)), precision5, precisionK, mrr, resp.Gaps.Status)
	}
	n := float64(len(qs))
	irrelevantRatio := 0.0
	if totalReturned > 0 {
		irrelevantRatio = float64(totalIrrelevant) / float64(totalReturned)
	}
	microRecall := 0.0
	if totalRelevant > 0 {
		microRecall = float64(totalHits) / float64(totalRelevant)
	}
	t.Logf("独立汇总: n=%d Recall@5(macro)=%.3f Recall(micro)=%.3f Precision@5(/5)=%.3f Precision@k(/返回数)=%.3f MRR=%.3f 无关结果比例=%d/%d=%.3f",
		len(qs), recallSum/n, microRecall, precision5Sum/n, precisionKSum/n, mrrSum/n, totalIrrelevant, totalReturned, irrelevantRatio)
	if totalReturned == 0 {
		t.Fatal("所有问题都无命中，指标分母为 0，不能宣称达标")
	}
}

// TestEmptyQueryNoResults 验证无相关查询不返回结果、不伪造置信度。
func TestEmptyQueryNoResults(t *testing.T) {
	env := newProject(t, sampleRepo())
	resp := ask(t, env.store, "不存在的能力", false)
	if len(resp.Knowledge) != 0 {
		t.Fatalf("无关问题不应返回结果: %v", pathsOf(resp))
	}
	if resp.Gaps.Status != "blocked" {
		t.Fatalf("无命中应标 blocked: %+v", resp.Gaps)
	}
}

