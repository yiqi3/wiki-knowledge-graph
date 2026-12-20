package context

import (
	"path"
	"regexp"
	"strings"

	"repo-wiki/internal/model"
)

var platformWords = regexp.MustCompile(`(?i)\b(?:windows|linux|darwin|macos|freebsd|openbsd|netbsd|aix|solaris|android|plan9|zos|illumos|dragonfly)\b`)

// 仅在明确指定一种系统且存在同名定义时消歧。不按检索服务器自身的平台决定结果。
func preferPlatform(query string, hits []model.DocHit) []model.DocHit {
	if len(hits) < 2 {
		return hits
	}
	platforms := platformWords.FindAllString(strings.ToLower(query), -1)
	if len(platforms) == 0 {
		return hits
	}
	want := platforms[0]
	for _, p := range platforms[1:] {
		if p != want {
			return hits
		}
	}
	if want == "macos" {
		want = "darwin"
	}
	var selected []model.DocHit
	for _, h := range hits {
		target := sourcePlatform(h.Path)
		if target == "" || target == want {
			selected = append(selected, h)
		}
	}
	if len(selected) > 0 {
		return selected
	}
	return hits
}

func sourcePlatform(file string) string {
	stem := strings.TrimSuffix(path.Base(file), ".go")
	parts := strings.Split(stem, "_")
	if len(parts) > 1 {
		// 只认文件后缀及其紧邻的架构位，避免误解业务名称。
		for _, part := range parts[max(1, len(parts)-2):] {
			if value := platformWords.FindString(part); value != "" && value == part {
				return value
			}
		}
	}
	for _, part := range strings.Split(path.Dir(file), "/") {
		if value := platformWords.FindString(part); value != "" && value == part {
			return value
		}
	}
	return ""
}
