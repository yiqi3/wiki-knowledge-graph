package cmd

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDispatchMeter(t *testing.T) {
	t.Setenv("RW_AI_KEY", "fixture")
	n := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n++
		switch n {
		case 1:
			fmt.Fprint(w, `{"choices":[{"finish_reason":"length","message":{"content":"E1"}}],"usage":{"total_tokens":10}}`)
		case 2:
			fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"E2"}}],"usage":{"total_tokens":12}}`)
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer srv.Close()
	d := &dispatcher{timeout: time.Second}
	run := func() bool {
		_, ok := d.chat(context.Background(), srv.Client(), srv.URL, []string{"a", "b"}, []byte("{}"), bookPrompt, nil)
		return ok
	}
	if !run() || run() || run() || d.stats.Attempts != 3 || d.stats.Fallback != 1 || d.stats.ReportedTokens != 22 || d.stats.Failures["auth"] != 1 || d.stats.Failures["output_length"] != 1 {
		t.Fatal(d.stats)
	}
}

func TestTemporaryAuthorFailure(t *testing.T) {
	t.Setenv("RW_AI_KEY", "")
	n := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n++
		if n < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"可用"}}]}`)
	}))
	defer srv.Close()
	d := &dispatcher{timeout: time.Second}
	_, ok := d.chat(context.Background(), srv.Client(), srv.URL, []string{"a", "b"}, []byte("{}"), overviewPrompt, nil)
	if ok || d.stats.Attempts != 2 || d.stats.Failures["server"] != 2 {
		t.Fatal(d.stats)
	}
}
