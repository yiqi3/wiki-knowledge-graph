// import 编排一次完整迁移：校验来源、导入模块/卡片/页面/记忆并汇总报告。
package migrate

import (
	"errors"
	"os"
	"strings"

	"repo-wiki/internal/security"
	"repo-wiki/internal/storage"
)

// Import 导入旧版 wiki 知识库；不删除旧数据，重复执行幂等。
func Import(store *storage.Store, opts Options) (Report, error) {
	rep := Report{Errors: []string{}, Warnings: []string{}, Notes: []string{}}
	if store == nil {
		return rep, errors.New("存储未打开")
	}
	if strings.TrimSpace(opts.SourceRoot) == "" {
		return rep, errors.New("缺少旧仓库根目录")
	}
	if err := security.IsRepoRoot(opts.SourceRoot); err != nil {
		// 旧仓库可能不是 Git 仓库；只要求目录存在，不强制 .git。
		if !dirExists(opts.SourceRoot) {
			return rep, errors.New("旧仓库根目录不存在")
		}
	}
	wikiDir, err := security.ResolveInside(opts.SourceRoot, "wiki")
	if err != nil {
		return rep, errors.New("旧知识库路径不合法")
	}
	if !dirExists(wikiDir) {
		return rep, errors.New("旧仓库下没有 wiki 目录，无法迁移")
	}
	if opts.KnowledgeDir != "" {
		if err := os.MkdirAll(opts.KnowledgeDir, 0o700); err != nil {
			return rep, errors.New("创建目标知识目录失败")
		}
		if _, err := security.ResolveForWrite(opts.KnowledgeDir, "placeholder"); err != nil {
			return rep, errors.New("目标知识目录不合法")
		}
	}
	lang := langOrDefault(opts.Lang)
	if dirExists(wikiDir + "/knowledge/" + lang) {
		modules, err := importModules(store, opts.SourceRoot, lang, &rep)
		if err != nil {
			rep.fail(err.Error())
		} else {
			importDocs(store, opts, modules, &rep, false)
		}
	} else {
		rep.warn("旧知识库没有 language=" + lang + " 的知识目录，跳过卡片与模块导入")
	}
	if dirExists(wikiDir + "/" + lang + "/content") {
		importDocs(store, opts, map[string]string{}, &rep, true)
	}
	if dirExists(wikiDir + "/memory") {
		importMemory(store, opts, &rep)
	}
	rep.Notes = append(rep.Notes, "旧版依赖关系（related_to）已并入模块 DependsOn；未做向量索引迁移")
	return rep, nil
}
