// api 导出评测入口和聚合辅助，供 cmd/eval 调用。
package quality

// EvaluateQuestions 对题目集逐题发起真实查询并计算指标。
func EvaluateQuestions(env *Env, qs QuestionSet) ([]QuestionResult, error) {
	return evalQuestions(env, qs)
}

// EvaluateStructureRelations 核对题目集标注的结构关系边与证据字段。
func EvaluateStructureRelations(env *Env, qs QuestionSet) (RelationResult, error) {
	return evalStructureRelations(env, qs)
}

// EvaluateContextRelations 核对上下文关系段的命中情况。
func EvaluateContextRelations(env *Env, qs QuestionSet) (ContextRelationResult, error) {
	return evalContextRelations(env, qs)
}

// ProbeDefects 复现四个已知检索缺陷并返回当前观察结果。
func ProbeDefects() []DefectCheck {
	return probeDefects()
}

// EvaluateIncremental 在独立临时仓库上执行增量索引正确率检查。
func EvaluateIncremental() (IncrementalResult, error) {
	return evalIncremental()
}

// EvaluateCrossProject 检查跨项目错误命中与同名路径隔离。
func EvaluateCrossProject() (CrossProjectResult, error) {
	return evalCrossProject()
}

// GroupBy 按给定键对逐题结果分组聚合。
func GroupBy(results []QuestionResult, key func(QuestionResult) string) map[string]map[string]float64 {
	return groupBy(results, key)
}
