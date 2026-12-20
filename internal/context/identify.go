// identify 负责任务类型自动识别与关键词提炼。
package context

import (
	"strings"

	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
)

const maxKeywords = 12

// identifyTask 按查询线索识别任务类型；识别不出时回落 code_explain。
func identifyTask(query string, explicit string) (model.TaskType, string) {
	if explicit != "" && explicit != string(model.TaskAuto) {
		t := model.TaskType(explicit)
		if model.ValidTaskTypes[t] {
			return t, "explicit"
		}
	}
	q := strings.ToLower(query)
	rules := []struct {
		keys []string
		task model.TaskType
	}{
		{[]string{"安全", "权限", "漏洞", "注入", "越权", "认证", "password", "security"}, model.TaskSecurityAnalysis},
		{[]string{"性能", "变慢", "耗时", "内存", "并发", "死锁", "卡顿", "优化"}, model.TaskPerfOptimization},
		{[]string{"数据库", "表结构", "字段", "迁移", "sql", "索引"}, model.TaskDBChange},
		{[]string{"接口", "路由", "api", "端点", "协议"}, model.TaskAPIChange},
		{[]string{"配置", "参数", "开关", "config", "yaml", "env"}, model.TaskConfigChange},
		{[]string{"影响", "调用方", "依赖", "改了哪些", "影响范围"}, model.TaskImpactAnalysis},
		{[]string{"架构", "模块划分", "设计", "分层", "依赖关系"}, model.TaskArchitecture},
		{[]string{"为什么", "怎么回事", "解释", "原理", "是什么", "如何工作"}, model.TaskCodeExplain},
		{[]string{"报错", "异常", "修复", "bug", "失败", "不生效"}, model.TaskBugFix},
		{[]string{"新增", "添加", "实现", "开发", "功能", "改造"}, model.TaskFeatureDev},
	}
	for _, r := range rules {
		for _, k := range r.keys {
			if strings.Contains(q, k) {
				return r.task, "auto"
			}
		}
	}
	return model.TaskCodeExplain, "fallback"
}

// extractKeywords 从原始需求提炼检索关键词，去掉单字与常见停用词。
func extractKeywords(query string) []string {
	raw := retrieval.NormalizeQuery(query)
	stop := map[string]bool{
		"的": true, "了": true, "是": true, "在": true, "和": true, "与": true,
		"把": true, "被": true, "这": true, "那": true, "吗": true, "呢": true,
		"会": true, "要": true, "有": true, "我": true, "你": true, "请": true,
		"the": true, "a": true, "an": true, "of": true, "to": true, "in": true, "is": true,
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, maxKeywords)
	for _, t := range raw {
		if seen[t] || stop[t] || len([]rune(t)) < 2 {
			continue
		}
		seen[t] = true
		out = append(out, t)
		if len(out) >= maxKeywords {
			break
		}
	}
	return out
}
