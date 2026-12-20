package qualityaccept

import (
	"context"
	"slices"
	"testing"

	ctxeng "repo-wiki/internal/context"
	"repo-wiki/internal/lifecycle"
	"repo-wiki/internal/model"
)

// 依据实际修复记录整理独立知识卡。问句和期望结果不写入待索引的源码及知识正文。
type repair struct {
	commit, topic, source, summary string
	symbolQuestion, issueQuestion  string
}

var repairs = []repair{
	{"a9b5395", "增量图谱丢失引用", "internal/graph/calls.go",
		"移动函数后调用方没有修改，仍需从缓存的调用点恢复到新定义的连接。",
		"incomingCalls 的实现在哪里？当时为什么需要补连未改动的文件？",
		"以前移动函数后，为什么调用方没有修改也能恢复引用？"},
	{"3d7f002", "并发首次初始化数据库", "internal/storage/dsn.go",
		"新库切换预写日志时遇到忙锁，只有限重试可重复的初始化操作。用户写入不能自动重放。",
		"initializeSQLite 在哪里实现？当时为什么要限制重试？",
		"之前新库切换预写日志遇到忙锁，为什么不能自动重放用户写入？"},
	{"a7c655a", "大文件出现在清单却没有正文", "internal/security/source.go",
		"扫描、全文和图谱的默认上限统一为两兆字节。打开文件后仍要限制实际读取量。",
		"ReadSource 在哪里定义？当时为什么要限制实际读取量？",
		"以前大文件出现在清单却没有正文，后来如何统一默认上限？"},
	{"9425bf5", "回滚知识文件的发布范围", "internal/mcp/rollback.go",
		"回滚时同步发布服务管理的知识文件。迁移导入的历史路径不能用于回写原仓库。",
		"rollbackKnowledge 在哪里实现？为什么不能使用迁移的历史路径？",
		"回滚知识文件时，为什么迁移导入的历史路径不能回写原仓库？"},
}

func (r repair) key() string { return "card:card/history-" + r.commit + ".md" }

func addDecision(t *testing.T, env projectEnv, r repair) {
	t.Helper()
	in := lifecycle.WriteInput{DocKey: r.key(), Path: "card/history-" + r.commit + ".md", Kind: "card",
		Title: "决策记录 " + r.topic, Body: r.summary, Summary: r.summary, Status: model.StatusVerified,
		Basis: "修复提交 " + r.commit, SourceFiles: []string{r.source}}
	out, err := lifecycle.WriteKnowledge(env.store, in, r.commit)
	if err != nil || !out.Written || out.Version != 1 {
		t.Fatal(out, err)
	}
}

func TestDecisionEvidenceFromRealRepairs(t *testing.T) {
	src := operationSources(t)
	env := newProject(t, src)
	e := ctxeng.New(env.store, ctxeng.DefaultOptions())
	query := func(q string) ctxeng.Response {
		t.Helper()
		reply, err := e.Build(context.Background(), ctxeng.Request{Query: q, IncludeHistory: true})
		if err != nil {
			t.Fatal(err)
		}
		return reply
	}
	if h := query(repairs[0].symbolQuestion).History; len(h.Items) > 0 || h.Note == "" {
		t.Fatal("没有记录时误报历史", h)
	}
	for _, r := range repairs {
		if src[r.source] == "" {
			t.Fatal("来源未入库", r.source)
		}
		addDecision(t, env, r)
	}
	for _, r := range repairs {
		for _, q := range []string{r.symbolQuestion, r.issueQuestion} {
			response := query(q)
			if q == r.symbolQuestion && !slices.Contains(pathsOf(response), r.source) {
				t.Errorf("%s 缺少实际实现 %v", q, pathsOf(response))
			}
			if len(response.History.Items) != 1 || response.History.Items[0].DocKey != r.key() {
				t.Errorf("%s 命中 %v，历史记录 %+v", q, pathsOf(response), response.History.Items)
				continue
			}
			h := response.History.Items[0]
			if !slices.Equal(h.SourceFiles, []string{r.source}) || h.Version != 1 || h.Basis != "修复提交 "+r.commit || h.Summary != r.summary || h.Status != model.StatusVerified {
				t.Errorf("记录不完整 %+v", h)
			}
		}
	}
	old := repairs[0]
	if n, err := lifecycle.MarkPossiblyStale(env.store, []string{old.key()}, "移动来源文件待复核"); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	r := query(old.symbolQuestion)
	if len(r.History.Items) != 1 || r.History.Items[0].Status != model.StatusPossiblyStale || r.Gaps.Status != "partial" {
		t.Error("缺少待复核提示", r.History, r.Gaps)
	}
	if err := lifecycle.Deprecate(env.store, old.key(), "旧方案已失效"); err != nil {
		t.Fatal(err)
	}
	if h := query(old.symbolQuestion).History; len(h.Items) > 0 || h.Note == "" {
		t.Fatal(h)
	}
	if h := ask(t, env.store, repairs[1].symbolQuestion, false).History; h.Enabled || len(h.Items) > 0 {
		t.Fatal(h)
	}
}
