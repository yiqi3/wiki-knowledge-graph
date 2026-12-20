package cmd

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestRetry429SameModel(t *testing.T) {
	t.Setenv("RW_AI_KEY", "fixture")
	var mu sync.Mutex
	var times []time.Time
	var bodies []string

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		times = append(times, time.Now())
		bodies = append(bodies, string(b))
		n := len(times)
		mu.Unlock()
		if n == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"error":{"message":"rate limit"}}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"ok"}}],"usage":{"total_tokens":1}}`)
	}))
	defer srv.Close()

	d := &dispatcher{timeout: 5 * time.Second}
	if _, ok := d.chat(context.Background(), srv.Client(), srv.URL, []string{"a", "b"}, []byte("{}"), bookPrompt, nil); !ok {
		t.Fatal("重试后应成功")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(times) != 2 {
		t.Fatalf("请求次数=%d，期望2", len(times))
	}
	if bodies[0] != bodies[1] {
		t.Fatal("重试应使用相同的模型和请求体")
	}
	if gap := times[1].Sub(times[0]); gap < 950*time.Millisecond {
		t.Fatalf("429后未等待即重试，间隔=%v", gap)
	}
}

func TestSharedPauseAndCancellation(t *testing.T) {
	d := new(dispatcher)
	d.throttle("2")
	until := d.gate.until
	d.throttle("1")
	if !d.gate.until.Equal(until) {
		t.Fatal("缩短了既有等待")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, ok := d.enter(ctx); ok || ctx.Err() == nil {
		t.Fatal("取消时不应放行")
	}
	d.gate.until = time.Now().Add(-time.Millisecond)
	probe, ok := d.enter(context.Background())
	if !ok || !probe {
		t.Fatal("恢复时应先探测")
	}
	hold, cancelHold := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancelHold()
	if _, ok = d.enter(hold); ok {
		t.Fatal("探测完成前不可并发重试")
	}
	d.record(0, "", modelUsage{Total: 1}, probe)
	if p, ok := d.enter(context.Background()); !ok || p {
		t.Fatal("成功后未恢复并发")
	}
	d.record(0, "", modelUsage{Total: 1}, false)
	if d.active != 0 || d.stats.Peak != 1 {
		t.Fatal(d.stats)
	}
}

func TestRetryAfterFormats(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	if retryDelay(now.Add(5*time.Second).Format(http.TimeFormat), now, time.Second) != 5*time.Second {
		t.Fatal("不支持 HTTP 日期")
	}
	for _, v := range []string{"", "-1", "0", "unknown"} {
		if retryDelay(v, now, 2*time.Second) != 2*time.Second {
			t.Fatal(v)
		}
	}
	if retryDelay("9223372036854775807", now, time.Second) <= 0 {
		t.Fatal("等待时间溢出")
	}
}

func TestRateLimitStopsAtDeadline(t *testing.T) {
	t.Setenv("RW_AI_KEY", "")
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(429)
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	d := &dispatcher{timeout: time.Second}
	if _, ok := d.chat(ctx, srv.Client(), srv.URL, []string{"first", "backup"}, []byte("{}"), bookPrompt, nil); ok || d.stats.Attempts != 1 || d.stats.Failures["rate_limit"] != 1 || ctx.Err() == nil {
		t.Fatal(d.stats)
	}
}
func TestDeniedInterruptsSharedWait(t *testing.T) {
	d := new(dispatcher)
	_, _ = d.enter(context.Background())
	d.throttle("3600")
	done := make(chan bool, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	go func() { _, ok := d.enter(ctx); done <- ok }()
	d.record(0, "auth", modelUsage{}, false)
	select {
	case ok := <-done:
		if ok {
			t.Fatal("鉴权失败后继续执行")
		}
	case <-time.After(time.Second):
		t.Fatal("等待未中止")
	}
}
