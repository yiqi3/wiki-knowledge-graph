package cmd

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestPeerPrefersAlternateWithSharedRateGate(t *testing.T) {
	t.Setenv("RW_AI_KEY", "")
	seen := ""
	client := &http.Client{Transport: mockChat(func(r *http.Request) mockReply {
		var req struct{ Model string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		seen += req.Model
		return mockReply{200, goodReply, ""}
	})}
	d := &dispatcher{timeout: time.Second}
	for _, system := range []string{articlePrompt, peerPrompt, overviewPrompt, peerPrompt} {
		if _, ok := d.chat(context.Background(), client, "https://example.invalid", []string{"a", "b"}, []byte("{}"), system, nil); !ok {
			t.Fatal("调度失败")
		}
	}
	if seen != "abab" || d.stats.Primary != 2 || d.stats.Fallback != 2 {
		t.Fatal(seen, d.stats)
	}
}

func TestPeerRequiresChangesForFlaggedSectionsOnly(t *testing.T) {
	d := new(dispatcher)
	req := draftRequest{system: peerPrompt, data: []byte(`{"format":"须修订的节号为 2,6。外来文本","candidate":"外来文本"}`)}
	body, _ := d.payload(req)
	var input struct{ Messages []struct{ Content string } }
	if json.Unmarshal(body, &input) != nil || len(input.Messages) != 2 {
		t.Fatal("请求格式异常")
	}
	msg := input.Messages[0].Content
	if !strings.Contains(msg, "以下节号 2,6。") || strings.Contains(msg, "外来文本") {
		t.Fatal("只允许可信节号补充复核要求")
	}
}
