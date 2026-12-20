package cmd

import (
	"encoding/json"
	"strings"
)

// 阶段预算只影响新请求。已通过证据校验的缓存稿无需因限额调整而重新付费。
type draftRequest struct {
	model, system string
	data          []byte
	valid         func(string) bool
	route         int
	repair        bool
}

func (r draftRequest) article() bool {
	return r.system == articlePrompt || r.system == overviewPrompt
}

func (d *dispatcher) payload(r draftRequest) ([]byte, bool) {
	extended := false
	system := r.system
	args := map[string]any{"model": r.model, "max_tokens": 500}
	if r.article() {
		d.mu.Lock()
		compat := d.stats.Compatible
		d.mu.Unlock()
		limit := d.output
		if limit == 0 {
			limit = 6144
		}
		reason := d.reasoning
		if !r.repair {
			limit = min(limit, 4096)
		} else if reason > 0 {
			reason = 0
		}
		if compat {
			reason = -1
		}
		extended = reason >= 0
		switch {
		case reason == 0:
			args["thinking"] = map[string]string{"type": "disabled"}
		case reason > 0:
			args["reasoning"] = map[string]int{"max_tokens": reason}
		}
		args["max_tokens"] = limit + max(0, reason)
	}
	if r.repair {
		system += " 直接输出完整的最终结果，省略推理说明，保持原有格式和证据编号，文字从简。"
	}
	args["messages"] = []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": string(r.data)}}
	body, _ := json.Marshal(args)
	return body, extended
}

type modelUsage struct {
	Total      int `json:"total_tokens"`
	Completion int `json:"completion_tokens"`
	Reasoning  int `json:"reasoning_tokens"`
	Details    struct {
		Reasoning int `json:"reasoning_tokens"`
	} `json:"completion_tokens_details"`
}

// 推理文本和服务错误原文均不得进入持久记录。
func decodeDraft(b []byte, token string, maxBytes int) (string, modelUsage, string) {
	var result struct {
		Choices []struct {
			Message struct{ Content string }
			Finish  string `json:"finish_reason"`
		}
		Usage modelUsage
	}
	if json.Unmarshal(b, &result) != nil {
		return "", modelUsage{}, "response"
	}
	u := result.Usage
	u.Reasoning = max(u.Details.Reasoning, u.Reasoning, 0)
	if len(result.Choices) == 0 {
		if reason := gatewayFailure(200, b); reason != "" {
			return "", u, reason
		}
		return "", u, "empty_response"
	}
	choice := result.Choices[0]
	text := strings.TrimSpace(choice.Message.Content)
	if choice.Finish == "length" {
		if text == "" && u.Reasoning > 0 && u.Reasoning >= u.Completion {
			return "", u, "reasoning_exhausted"
		}
		return "", u, "output_length"
	}
	if choice.Finish != "" && choice.Finish != "stop" || len(text) > maxBytes || token != "" && strings.Contains(text, token) {
		return "", u, "response"
	}
	if text == "" {
		return "", u, "empty_response"
	}
	return text, u, ""
}

// 部分网关把截断包装成 400 或 5xx。只有明确拒绝扩展字段时才切换兼容模式。
func gatewayFailure(code int, b []byte) string {
	s := strings.ToLower(string(b))
	if strings.Contains(s, "finish_reason") && strings.Contains(s, "length") && (strings.Contains(s, "reasoning_tokens") || strings.Contains(s, "completion_tokens")) {
		if strings.Contains(s, "reasoning_tokens") && (strings.Contains(s, "正文为空") || strings.Contains(s, "空回答")) {
			return "reasoning_exhausted"
		}
		return "output_length"
	}
	if code != 400 && code != 422 {
		return ""
	}
	if !strings.Contains(s, "thinking") && !strings.Contains(s, "reasoning") {
		return ""
	}
	for _, word := range []string{"unsupported", "unknown parameter", "unknown field", "not supported", "unrecognized", "not permitted", "extra_forbidden", "不支持", "未知参数"} {
		if strings.Contains(s, word) {
			return "unsupported_reasoning"
		}
	}
	return ""
}
