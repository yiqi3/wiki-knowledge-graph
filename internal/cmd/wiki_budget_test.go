package cmd

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type mockReply struct {
	code  int
	body  string
	after string
}

type mockChat func(*http.Request) mockReply

func (m mockChat) RoundTrip(r *http.Request) (*http.Response, error) {
	defer r.Body.Close()
	reply := m(r)
	h := http.Header{}
	h.Set("Retry-After", reply.after)
	return &http.Response{StatusCode: reply.code, Header: h, Body: io.NopCloser(strings.NewReader(reply.body))}, nil
}

func simulate(t *testing.T, d *dispatcher, models []string, server mockChat) bool {
	t.Helper()
	result, ok := d.chat(t.Context(), &http.Client{Transport: server}, "https://local.invalid", models, []byte("{}"), overviewPrompt, nil)
	if ok && result != "合格" || !ok && result != "" {
		t.Fatalf("不应返回此正文，长度 %d", len(result))
	}
	return ok
}

const goodReply = `{"choices":[{"finish_reason":"stop","message":{"content":"合格"}}],"usage":{"completion_tokens":8,"total_tokens":12}}`

func TestReasoningExhaustionRecovery(t *testing.T) {
	t.Setenv("RW_AI_KEY", "")
	synctest.Test(t, func(t *testing.T) {
		d := &dispatcher{timeout: time.Second}
		n := 0
		server := func(r *http.Request) mockReply {
			n++
			var req struct {
				Model    string
				Max      int `json:"max_tokens"`
				Thinking struct{ Type string }
			}
			if json.NewDecoder(r.Body).Decode(&req) != nil || req.Thinking.Type != "disabled" {
				t.Fatal("未限制推理")
			}
			if n == 1 {
				if req.Model != "a" || req.Max != 4096 {
					t.Fatal(req)
				}
				return mockReply{200, `{"choices":[{"finish_reason":"length","message":{"content":"","reasoning_content":"保密分析"}}],"usage":{"completion_tokens":2400,"completion_tokens_details":{"reasoning_tokens":2400},"total_tokens":3000}}`, ""}
			}
			if n != 2 || req.Model != "b" || req.Max != 6144 {
				t.Fatal(req)
			}
			return mockReply{200, goodReply, ""}
		}
		if !simulate(t, d, []string{"a", "b"}, server) || d.stats.Attempts != 2 || d.stats.ReasoningTokens != 2400 || d.stats.CompletionTokens != 2408 || d.stats.ReportedTokens != 3012 || d.stats.Failures["reasoning_exhausted"] != 1 {
			t.Fatal(d.stats)
		}
	})
}

func TestEmptyReplyStopsAfterOneRepair(t *testing.T) {
	t.Setenv("RW_AI_KEY", "")
	synctest.Test(t, func(t *testing.T) {
		for _, reply := range []mockReply{
			{200, `{"choices":[{"message":{"content":"  "}}]}`, ""},
			{200, "", ""}, {200, `{"choices":[]}`, ""},
			{400, `{"error":{"message":"空回答：finish_reason=length，reasoning_tokens=2400，completion_tokens=2400"}}`, ""},
			{502, `{"error":"finish_reason=length completion_tokens=2400"}`, ""},
			{200, `{"choices":[{"finish_reason":"length","message":{"content":"截断"}}]}`, ""},
		} {
			d := &dispatcher{timeout: time.Second, output: 3072, reasoning: 1024}
			var last string
			if simulate(t, d, []string{"a", "a"}, func(r *http.Request) mockReply {
				b, _ := io.ReadAll(r.Body)
				if last == string(b) {
					t.Fatal("重复了完全相同的空答请求")
				}
				if last == "" && !strings.Contains(string(b), `"reasoning":{"max_tokens":1024}`) {
					t.Fatal("推理限额未生效")
				}
				if last != "" && (!strings.Contains(string(b), `"max_tokens":3072`) || !strings.Contains(string(b), `"type":"disabled"`)) {
					t.Fatal("修复请求没有遵守预算")
				}
				last = string(b)
				return reply
			}) || d.stats.Attempts != 2 {
				t.Fatal(d.stats)
			}
		}
	})
}

func TestReasoningCompatibility(t *testing.T) {
	t.Setenv("RW_AI_KEY", "")
	d := &dispatcher{timeout: time.Second}
	n := 0
	server := func(r *http.Request) mockReply {
		b, _ := io.ReadAll(r.Body)
		n++
		if n == 1 {
			return mockReply{400, `{"error":{"message":"Unsupported parameter: thinking"}}`, ""}
		}
		if strings.Contains(string(b), `"thinking"`) || strings.Contains(string(b), `"reasoning"`) {
			t.Fatal("重复发送不支持的字段")
		}
		return mockReply{200, goodReply, ""}
	}
	for range 2 {
		if !simulate(t, d, []string{"a"}, server) {
			t.Fatal(d.stats)
		}
	}
	if n != 3 || !d.stats.Compatible {
		t.Fatal(d.stats)
	}
}

func TestBudgetFlagBounds(t *testing.T) {
	for _, flags := range [][]string{{"-ai-output-tokens", "0"}, {"-ai-output-tokens", "8193"}, {"-ai-reasoning-tokens", "-2"}, {"-ai-reasoning-tokens", "4097"}} {
		args := append([]string{"build", "-repo", "."}, flags...)
		if err := Run(context.Background(), "wiki", args, io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "tokens") {
			t.Fatal(flags, err)
		}
	}
}

func TestSharedStopAfterTwoProbes(t *testing.T) {
	t.Setenv("RW_AI_KEY", "")
	synctest.Test(t, func(t *testing.T) {
		d := &dispatcher{timeout: time.Second}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		d.stop = cancel
		now := time.Now()
		n := 0
		server := func(r *http.Request) mockReply {
			n++
			if n > 3 {
				t.Fatal("限流后仍继续请求")
			}
			return mockReply{429, "", ""}
		}
		for range 2 {
			if simulate(t, d, []string{"a", "b"}, server) {
				t.Fatal("限流时不应成功")
			}
		}
		if ctx.Err() == nil || !d.stats.RateStopped || d.stats.Attempts != 3 || d.stats.CooldownMS != 45000 || time.Since(now) != 45*time.Second {
			t.Fatal(d.stats)
		}
	})
}

func TestRateWaitPreservesRepair(t *testing.T) {
	t.Setenv("RW_AI_KEY", "")
	synctest.Test(t, func(t *testing.T) {
		d := &dispatcher{timeout: time.Second}
		start := time.Now()
		var bodies []string
		ok := simulate(t, d, []string{"a", "b"}, func(r *http.Request) mockReply {
			b, _ := io.ReadAll(r.Body)
			bodies = append(bodies, string(b))
			switch len(bodies) {
			case 1, 3:
				return mockReply{429, "", "62"}
			case 2:
				return mockReply{200, `{"choices":[{"finish_reason":"length","message":{"content":""}}]}`, ""}
			default:
				return mockReply{200, goodReply, ""}
			}
		})
		if !ok || len(bodies) != 4 || bodies[0] != bodies[1] || bodies[1] == bodies[2] || bodies[2] != bodies[3] || time.Since(start) < 124*time.Second || d.stats.CooldownMS != 124000 {
			t.Fatal(d.stats)
		}
	})
}
