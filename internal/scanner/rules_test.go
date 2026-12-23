package scanner

import (
	"testing"
)

func TestIsIgnoredDir(t *testing.T) {
	cases := []struct {
		name  string
		extra []string
		want  bool
	}{
		{".repo-wiki-data", nil, true},
		{"node_modules", nil, true},
		{".git", nil, true},
		{"dist", nil, true},
		{"build", nil, true},
		{"vendor", nil, true},
		{"runtime", nil, true},
		{"storage", nil, true},
		{"gocache", nil, false},
		{"src", nil, false},
		{".tmp-2026", nil, true},
		{"tmp-foo", nil, true},
		{"backup-today", nil, true},
		{".bak-1", nil, true},
		{".trash-old", nil, true},
		{"backup", nil, false},
		{"src/node_modules", nil, true},
		{"src/pkg", []string{"pkg"}, true},
		{"PKG", []string{"pkg"}, true},
		{"generated/x.go", []string{"generated"}, true},
		{"src/custom", []string{"custom"}, true},
		{"src", []string{"pkg"}, false},
	}
	for _, tc := range cases {
		if got := IsIgnoredDir(tc.name, tc.extra); got != tc.want {
			t.Errorf("IsIgnoredDir(%q, %v)=%v，期望 %v", tc.name, tc.extra, got, tc.want)
		}
	}
}

func TestIsIgnoredDirCoversRequiredList(t *testing.T) {
	for _, name := range []string{
		"node_modules", ".git", ".svn", "dist", "build", "vendor", ".idea", ".vscode", ".cache",
		"runtime", "storage", "cache", "uploads", "tmp", "temp", "logs", "coverage", "wiki",
		"archive", ".next", ".nuxt", "bower_components",
	} {
		if !IsIgnoredDir(name, nil) {
			t.Errorf("必须忽略目录: %q", name)
		}
	}
	for _, prefix := range []string{".tmp-", "tmp-", ".bak-", "backup-", ".trash-"} {
		if !IsIgnoredDir(prefix+"suffix", nil) {
			t.Errorf("必须忽略前缀目录: %q", prefix)
		}
	}
}

func TestIsSourceExt(t *testing.T) {
	trueCases := []string{
		"a.go", "A.JS", "src/app.tsx", "x/readme.md", "data.json", "index.vue", "notes.markdown",
		"a.php", "a.mjs", "a.cjs", "a.ts", "a.jsx", "a.java", "a.py", "a.yaml", "a.yml",
		"a.sql", "a.html", "a.css", "a.xml", "a.txt",
	}
	for _, k := range trueCases {
		if !IsSourceExt(k) {
			t.Errorf("应判定为源码: %q", k)
		}
	}
	falseCases := []string{"a.png", "a", "dir/noext", ".gitignore", "a.exe", "a.go.bak"}
	for _, k := range falseCases {
		if IsSourceExt(k) {
			t.Errorf("不应判定为源码: %q", k)
		}
	}
}

func TestIsSensitivePath(t *testing.T) {
	trueCases := []string{
		"config.yaml", "config.yml", "sub_url.txt", ".env", ".env.local", ".env.production",
		"enc.key", "id_rsa", "id_ed25519", ".htpasswd", "credentials.json", "secrets.json",
		"auth.json", "storage.json", "state.vscdb", "relay-device.json",
		".keys/a.txt", ".ssh/id.txt", "runtime/state.json",
		"proxy/config.yaml", "proxy/sub_url.txt",
		`C:\\proj\\proxy\\sub_url.txt`,
		"dir/.ENV",
	}
	for _, p := range trueCases {
		if !IsSensitivePath(p) {
			t.Errorf("应判定为敏感: %q", p)
		}
	}
	falseCases := []string{
		"src/config.go", "src/main.go", "myconfig.yaml", "config.yaml.bak",
		"runtime_state.txt", "my-runtime/a.go", ".sshkeep/a.go",
		"notruntime/a.go", "proxy/my_config.yaml", "sub_url.txt.go",
	}
	for _, p := range falseCases {
		if IsSensitivePath(p) {
			t.Errorf("不应判定为敏感: %q", p)
		}
	}
}

func TestLanguageOf(t *testing.T) {
	cases := map[string]string{
		"main.go":     "go",
		"src/app.js":  "javascript",
		"src/app.mjs": "javascript",
		"src/app.cjs": "javascript",
		"src/app.jsx": "javascript",
		"src/app.ts":  "typescript",
		"src/app.tsx": "typescript",
		"a.py":        "python",
		"a.php":       "php",
		"a.java":      "java",
		"a.rs":        "rust",
		"a.c":         "c",
		"a.h":         "c",
		"a.cpp":       "cpp",
		"a.hpp":       "cpp",
		"a.cs":        "csharp",
		"a.rb":        "ruby",
		"a.sh":        "bash",
		"a.hs":        "haskell",
		"a.scala":     "scala",
		"a.toml":      "toml",
		"a.md":        "markdown",
		"a.yml":       "yaml",
		"a.yaml":      "yaml",
		"a.json":      "json",
		"a.sql":       "sql",
		"a.html":      "html",
		"a.css":       "css",
		"a.vue":       "vue",
		"a.xml":       "xml",
		"a.txt":       "text",
		"Makefile":    "",
		"a.png":       "",
	}
	for path, want := range cases {
		if got := LanguageOf(path); got != want {
			t.Errorf("LanguageOf(%q)=%q，期望 %q", path, got, want)
		}
	}
}
