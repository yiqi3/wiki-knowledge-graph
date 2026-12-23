package scanner

// languageByExt 是白名单扩展名到统一语言名的映射；解析与检索都按这份名字。
var languageByExt = map[string]string{
	"go": "go", "php": "php", "py": "python", "java": "java",
	"rs": "rust", "c": "c", "h": "c", "cc": "cpp", "cpp": "cpp", "cxx": "cpp",
	"hpp": "cpp", "hh": "cpp", "hxx": "cpp", "cs": "csharp",
	"rb": "ruby", "sh": "bash", "bash": "bash", "hs": "haskell",
	"scala": "scala", "sc": "scala", "toml": "toml",
	"js": "javascript", "mjs": "javascript", "cjs": "javascript", "jsx": "javascript",
	"ts": "typescript", "tsx": "typescript",
	"md": "markdown", "markdown": "markdown",
	"yaml": "yaml", "yml": "yaml", "json": "json", "sql": "sql",
	"html": "html", "css": "css", "vue": "vue", "xml": "xml", "txt": "text",
}

// LanguageOf 按路径扩展名返回语言名；不在白名单或没有扩展名时返回空串。
func LanguageOf(rel string) string {
	return languageByExt[extOf(rel)]
}
