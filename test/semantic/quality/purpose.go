package quality

import (
	"regexp"
	"strings"
)

// 用途声明中出现的能力必须能在证据里找到对应线索。
var purposeDomainRE = regexp.MustCompile(`加密|解密|网络|数据库|文件|并发|缓存|压缩|序列化|鉴权|登录|排序|哈希`)

func (e evidenceView) checkPurpose(claim string) []string {
	if !strings.Contains(claim, "用于") && !strings.Contains(claim, "目的是") {
		return nil
	}
	lower := strings.ToLower(e.all)
	var reasons []string
	for _, word := range purposeDomainRE.FindAllString(claim, -1) {
		if !strings.Contains(lower, strings.ToLower(word)) {
			reasons = append(reasons, "用途超出证据展示的能力："+word)
		}
	}
	return reasons
}
