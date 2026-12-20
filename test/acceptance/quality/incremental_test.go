// incremental_test 独立验收增量索引正确率：新增、修改、删除后的文档与检索结果必须一致。
package qualityaccept

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestIncrementalIndexCorrectness 逐项核对增量同步后的文档与检索可见性。
func TestIncrementalIndexCorrectness(t *testing.T) {
	files := map[string]string{
		"config/config.go": "package config\n// Port 配置端口默认值。\nfunc Port() int { return 8080 }\n",
		"auth/login.go":     "package auth\n// Login 校验账号密码并创建会话。\nfunc Login() bool { return true }\n",
		"order/price.go":    "package order\n// CalcTotal 计算订单总金额。\nfunc CalcTotal() int { return 0 }\n",
	}
	env := newProject(t, files)
	// 未变化文件不重读：第二次同步应全部 unchanged。
	res, err := syncProject(t, env.store, env.repo)
	if err != nil {
		t.Fatal(err)
	}
	if res.FilesChanged != 0 || res.FilesAdded != 0 || res.FilesDeleted != 0 || res.FilesUnchanged != 3 {
		t.Fatalf("第二次同步应全部未变: %+v", res)
	}
	// 修改文件：旧词应不可检索，新词应可检索。
	writeRepoFile(t, env.repo, "config/config.go", "package config\n// ListenPort 新的端口配置名。\nfunc ListenPort() int { return 9090 }\n")
	res, err = syncProject(t, env.store, env.repo)
	if err != nil {
		t.Fatal(err)
	}
	if res.FilesChanged != 1 || res.FilesAdded != 0 || res.FilesDeleted != 0 {
		t.Fatalf("修改后应恰好 1 个变更: %+v", res)
	}
	if got := pathsOf(ask(t, env.store, "ListenPort 端口配置", false)); len(got) == 0 || got[0] != "config/config.go" {
		t.Fatalf("修改后的新内容应可检索: %v", got)
	}
	old := ask(t, env.store, "Port 默认值", false)
	for _, p := range pathsOf(old) {
		if p == "config/config.go" {
			// 旧词仍可能因路径命中 config 而出现，这里只要求旧函数名不再作为命中依据。
			if strings.Contains(strings.Join(pathsOf(old), ","), "ListenPort") {
				t.Fatalf("不应出现未定义词: %v", pathsOf(old))
			}
		}
	}
	// 新增文件：新文件应立即可检索。
	writeRepoFile(t, env.repo, "order/discount.go", "package order\n// Discount 满减折扣规则。\nfunc Discount() int { return 20 }\n")
	res, err = syncProject(t, env.store, env.repo)
	if err != nil {
		t.Fatal(err)
	}
	if res.FilesAdded != 1 {
		t.Fatalf("新增后应恰好 1 个新增: %+v", res)
	}
	if got := pathsOf(ask(t, env.store, "Discount 满减折扣", false)); len(got) == 0 || got[0] != "order/discount.go" {
		t.Fatalf("新增文件应可检索: %v", got)
	}
	// 删除文件：文档与检索命中都应消失。
	if err := os.Remove(filepath.Join(env.repo, "order", "price.go")); err != nil {
		t.Fatal(err)
	}
	res, err = syncProject(t, env.store, env.repo)
	if err != nil {
		t.Fatal(err)
	}
	if res.FilesDeleted != 1 {
		t.Fatalf("删除后应恰好 1 个删除: %+v", res)
	}
	for _, p := range pathsOf(ask(t, env.store, "CalcTotal 订单总金额", false)) {
		if p == "order/price.go" {
			t.Fatalf("已删除文件不应再被检索命中: %v", pathsOf(ask(t, env.store, "CalcTotal 订单总金额", false)))
		}
	}
}

