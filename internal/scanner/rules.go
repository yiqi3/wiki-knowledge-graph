package scanner

import (
	"regexp"
	"strings"
)

// ignoreDirNames 按目录名忽略；与原有源码集合口径保持一致。
var ignoreDirNames = map[string]struct{}{
	".repo-wiki-data": {}, "node_modules": {}, ".git": {}, ".svn": {}, "dist": {}, "build": {}, "vendor": {},
	".idea": {}, ".vscode": {}, ".opencode": {}, ".mimocode": {}, ".reasonix": {}, ".claude": {},
	"wiki": {}, "storage": {}, "cache": {}, "uploads": {}, "tmp": {}, "temp": {}, "logs": {},
	"coverage": {}, "runtime": {}, ".next": {}, ".nuxt": {}, "bower_components": {},
	"archive": {}, ".cache": {},
}

// ignorePrefixes 按目录名前缀忽略临时备份类目录。
var ignorePrefixes = []string{".tmp-", "tmp-", ".bak-", "backup-", ".trash-"}

// sourceExts 是可扫描/可索引的扩展名白名单（不含点，小写）。
var sourceExts = map[string]struct{}{
	"php": {}, "js": {}, "mjs": {}, "cjs": {}, "ts": {}, "jsx": {}, "tsx": {},
	"java": {}, "py": {}, "go": {}, "md": {}, "markdown": {}, "yaml": {}, "yml": {},
	"json": {}, "sql": {}, "html": {}, "css": {}, "vue": {}, "xml": {}, "txt": {},
	"rs": {}, "c": {}, "h": {}, "cc": {}, "cpp": {}, "cxx": {}, "hpp": {}, "hh": {}, "hxx": {},
	"cs": {}, "rb": {}, "sh": {}, "bash": {}, "hs": {}, "scala": {}, "sc": {}, "toml": {},
}

// sensitiveFiles 是按 basename 精确忽略的敏感文件名（小写）。
var sensitiveFiles = map[string]struct{}{
	"config.yaml": {}, "config.yml": {}, "sub_url.txt": {}, ".env": {}, ".env.local": {},
	".env.production": {}, "enc.key": {}, "id_rsa": {}, "id_ed25519": {}, ".htpasswd": {},
	"credentials.json": {}, "secrets.json": {}, "auth.json": {}, "storage.json": {},
	"state.vscdb": {}, "relay-device.json": {},
}

// sensitivePathPatterns 按路径片段拦截目录级敏感路径。
var sensitivePathPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(^|/)\.keys/`),
	regexp.MustCompile(`(^|/)\.ssh/`),
	regexp.MustCompile(`(^|/)runtime/`),
	regexp.MustCompile(`(^|/)proxy/config\.yaml$`),
	regexp.MustCompile(`(^|/)proxy/sub_url\.txt$`),
}

// IsIgnoredDir 判断目录名或相对路径的任一段是否命中忽略名单或额外忽略目录。
func IsIgnoredDir(name string, extra []string) bool {
	return ignoredDirPath(name, extraSet(extra))
}

// extraSet 把额外忽略目录归一化为小写集合。
func extraSet(extra []string) map[string]struct{} {
	set := make(map[string]struct{}, len(extra))
	for _, name := range extra {
		norm := baseName(strings.Trim(normalizePath(strings.TrimSpace(name)), "/"))
		if norm != "" {
			set[norm] = struct{}{}
		}
	}
	return set
}

// ignoredDirPath 逐段判断路径是否命中忽略目录或前缀规则。
func ignoredDirPath(name string, extra map[string]struct{}) bool {
	norm := strings.Trim(normalizePath(strings.TrimSpace(name)), "/")
	if norm == "" {
		return false
	}
	for _, seg := range strings.Split(norm, "/") {
		if _, ok := ignoreDirNames[seg]; ok {
			return true
		}
		if _, ok := extra[seg]; ok {
			return true
		}
		for _, prefix := range ignorePrefixes {
			if strings.HasPrefix(seg, prefix) {
				return true
			}
		}
	}
	return false
}

// IsSourceExt 判断路径扩展名是否在白名单内；无扩展名视为非源码。
func IsSourceExt(rel string) bool {
	_, ok := sourceExts[extOf(rel)]
	return ok
}

// IsSensitivePath 判断路径是否命中敏感文件名或敏感路径片段。
func IsSensitivePath(rel string) bool {
	norm := normalizePath(rel)
	if _, ok := sensitiveFiles[baseName(norm)]; ok {
		return true
	}
	padded := "/" + norm
	for _, re := range sensitivePathPatterns {
		if re.MatchString(padded) {
			return true
		}
	}
	return false
}

// normalizePath 把反斜杠统一为正斜杠并转小写，兼容 Windows 路径写法。
func normalizePath(p string) string {
	return strings.ToLower(strings.ReplaceAll(p, "\\", "/"))
}

func baseName(p string) string {
	norm := normalizePath(p)
	if i := strings.LastIndex(norm, "/"); i >= 0 {
		return norm[i+1:]
	}
	return norm
}

func extOf(rel string) string {
	base := baseName(rel)
	dot := strings.LastIndex(base, ".")
	if dot < 0 {
		return ""
	}
	return base[dot+1:]
}
