package context

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode"
)

// 只在纯代码没有可信结果时让模型改写，词数受限且失败即退回原句，避免拖慢正常检索。
// 测试可替换传输，生产默认拒绝重定向。
var aiHTTPClient = func() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

const aiRewritePrompt = "你是代码检索词改写器。把用户问题改写成代码里可能出现的 1 到 3 个检索词，用空格分隔，只输出这一行。"

// AutoRewrite 用配置的模型改写查询。未配置、超时、输出不合规都返回空串，由调用方沿用纯代码结果。
func AutoRewrite(ctx context.Context, query string) string {
	endpoint := os.Getenv("RW_AI_URL")
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return ""
	}
	models := strings.SplitN(strings.ReplaceAll(os.Getenv("RW_AI_MODELS"), " ", ""), ",", 2)
	model := ""
	if len(models) > 0 {
		model = strings.TrimSpace(models[0])
	}
	if model == "" {
		return ""
	}
	part, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	payload, err := json.Marshal(map[string]any{
		"model": model, "temperature": 0, "max_tokens": 60,
		"messages": []map[string]string{{"role": "system", "content": aiRewritePrompt}, {"role": "user", "content": query}},
	})
	if err != nil {
		return ""
	}
	req, err := http.NewRequestWithContext(part, "POST", endpoint, bytes.NewReader(payload))
	if err != nil {
		return ""
	}
	req.Header.Set("Content-Type", "application/json")
	if token := os.Getenv("RW_AI_KEY"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := aiHTTPClient().Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return ""
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 16385))
	if err != nil || len(body) > 16384 {
		return ""
	}
	var out struct {
		Choices []struct {
			Message struct{ Content string } `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(body, &out) != nil || len(out.Choices) == 0 {
		return ""
	}
	line := strings.TrimSpace(strings.SplitN(out.Choices[0].Message.Content, "\n", 2)[0])
	words := strings.Fields(line)
	if len(words) == 0 || len(words) > 3 || len([]rune(line)) > 80 || strings.ContainsAny(line, "{}[]<>") || hasControl(line) {
		return ""
	}
	for _, w := range words {
		if strings.HasPrefix(w, "#") {
			return ""
		}
	}
	return line
}

func hasControl(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}
