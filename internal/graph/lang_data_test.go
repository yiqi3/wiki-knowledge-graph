package graph

import "testing"

// TestAnalyzeFileNonCodeLanguages 确认数据与标记语言能解析并生成文件节点，不抽取符号与调用边。
func TestAnalyzeFileNonCodeLanguages(t *testing.T) {
	cases := []struct{ path, lang, src string }{
		{"config.yaml", "yaml", "a: 1\nb: [2, 3]\n"},
		{"data.json", "json", `{"a": 1}`},
		{"pom.xml", "xml", `<?xml version="1.0"?><project><name>x</name></project>`},
		{"index.html", "html", "<html><body>hi</body></html>"},
		{"site.css", "css", "body { color: red; }"},
		{"config.toml", "toml", "a = 1\n"},
	}
	for _, tc := range cases {
		a := NewAnalyzer()
		nodes, edges, err := a.AnalyzeFile(tc.path, []byte(tc.src), tc.lang)
		if err != nil {
			t.Fatalf("%s 解析失败: %v", tc.lang, err)
		}
		if len(nodes) == 0 || nodes[0].Kind != KindFile {
			t.Fatalf("%s 应生成文件节点: %+v", tc.lang, nodes)
		}
		if len(edges) != 0 {
			t.Fatalf("%s 不应生成边: %+v", tc.lang, edges)
		}
		a.Close()
	}
}

// TestInferLanguageNonCode 确认扩展名能推断到注册语言。
func TestInferLanguageNonCode(t *testing.T) {
	cases := map[string]string{
		"a.yaml": "yaml", "a.yml": "yaml", "a.json": "json", "a.xml": "xml",
		"a.html": "html", "a.css": "css", "a.toml": "toml",
	}
	for path, want := range cases {
		if got := inferLanguage(path); got != want {
			t.Errorf("inferLanguage(%q)=%q，期望 %q", path, got, want)
		}
	}
}
