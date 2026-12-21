package context

import (
	"strings"

	"repo-wiki/internal/model"
)

// 中文问句经常以自然语言描述源码中的英文配置字段，同一概念只算一次覆盖。
var technicalNames = map[string]string{
	"端口": "port", "认证": "auth", "令牌": "token", "配置": "config", "密码": "password",
	"超时": "timeout", "缓存": "cache", "目录": "dir", "数据": "data", "地址": "addr",
}

// 常见技术译词按概念分组。同义词只能相互补充，不能重复计分。
var concepts = []struct{ zh, en string }{
	{"闰年", "leap leapyear"}, {"校验", "validate verify validation"}, {"可打印", "print printable"}, {"单元测试", "test"},
	{"布尔", "bool boolean"}, {"缓冲区", "buffer"}, {"必填", "required"}, {"字段", "field fields"},
	{"解析", "parse parser"}, {"十六进制", "hex hexadecimal"}, {"二进制", "binary"}, {"字符串", "string strings"},
	{"文本", "text"}, {"编码|编解码|序列化", "encode marshal"}, {"解码|编解码|反序列化", "decode unmarshal"},
	{"空值|可空", "null nullable"}, {"数据库", "database sql"}, {"扫描", "scan scanner"}, {"驱动", "driver"},
	{"时间", "time"}, {"时钟", "clock"}, {"节点", "node"}, {"接口", "interface"}, {"版本", "version"},
	{"随机", "random rand"}, {"散列|哈希", "hash"}, {"生成器|构造器|生成方式", "new generate"},
	{"文件", "file"}, {"网址|链接", "url"}, {"可执行", "executable exec"}, {"回调", "callback programmatic"},
	{"服务端|服务器", "server"}, {"客户端", "client"}, {"会话", "session"}, {"传输", "transport"},
	{"配置", "config settings"}, {"缓存", "cache"}, {"日志", "log logging"}, {"权限", "permissions"},
	{"路由", "router routes"}, {"中间件", "middleware"}, {"请求", "request"}, {"响应", "response"},
	{"注册表", "registry"}, {"键名", "key"}, {"数值|取值|值类型|串值", "value"},
	{"进程", "process"}, {"线程", "thread"}, {"亲和性", "affinity"}, {"动态", "dynamic"}, {"位图", "bitmap bitset"},
	{"路径", "path"}, {"绝对", "absolute abs"}, {"相对", "relative rel"}, {"错误", "error"}, {"执行", "execute exec"},
	{"内存", "memory"}, {"分配", "allocate alloc"}, {"调度", "schedule scheduler"}, {"优先级", "priority"}, {"锁定", "lock"},
	{"连接", "connect connection"}, {"重试", "retry"}, {"超时", "timeout"}, {"网络", "network net"}, {"代理", "proxy"},
	{"凭据", "credential credentials"}, {"认证", "auth authentication"}, {"登录", "login"}, {"令牌", "token"},
	{"导入", "import"}, {"导出", "export"}, {"读取", "read reader get"}, {"写入", "write writer"},
	{"任务统计|任务用量", "task usage"}, {"新增项目|添加项目", "add project"}, {"处理函数|处理器", "handler handle"},
	{"调用边", "calls edge"}, {"管理页|管理界面|管理后台", "web admin"},
}

// 只剥离英文定位问句的外壳，保留所有限定词，避免错误前提被忽略。
func englishSubject(query string) []string {
	words := strings.Fields(strings.TrimSuffix(strings.TrimSpace(query), "?"))
	if len(words) < 5 || !strings.EqualFold(words[0], "where") || !(strings.EqualFold(words[1], "is") || strings.EqualFold(words[1], "are")) {
		return nil
	}
	switch strings.ToLower(words[len(words)-1]) {
	case "reported", "defined", "implemented", "handled", "declared", "raised", "returned":
		return words[2 : len(words)-1]
	}
	return nil
}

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

func (e *Engine) termHits(term string, ids []string, limit int) ([]model.DocHit, error) {
	hits, err := e.store.SearchDocs(append([]string{term}, ids...), limit)
	alias := technicalNames[term]
	if err != nil || alias == "" {
		return hits, err
	}
	more, err := e.store.SearchDocs(append([]string{alias}, ids...), limit)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(hits))
	for _, h := range hits {
		seen[h.Key] = true
	}
	for _, h := range more {
		if !seen[h.Key] {
			hits = append(hits, h)
		}
	}
	return hits, nil
}

func qualifiedCalls(hits []model.DocHit, qualified string) []model.DocHit {
	out := hits[:0]
	for _, h := range hits {
		if strings.Contains(h.Snippet, qualified) {
			out = append(out, h)
		}
	}
	return out
}
