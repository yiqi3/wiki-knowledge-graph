package cmd

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// 主备模型共用网关。等待期只延长，恢复时先允许一次探测，避免同时唤醒所有请求。
type cooldown struct {
	until  time.Time
	probe  chan struct{}
	rounds int
}

func retryDelay(raw string, now time.Time, fallback time.Duration) time.Duration {
	raw = strings.TrimSpace(raw)
	if sec, err := strconv.ParseUint(raw, 10, 63); err == nil {
		if sec > 0 {
			return time.Duration(min(sec, uint64((1<<63-1)/time.Second))) * time.Second
		}
		return fallback
	}
	if when, err := http.ParseTime(raw); err == nil && when.After(now) {
		return when.Sub(now)
	}
	return fallback
}

func (d *dispatcher) throttle(raw string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	g := &d.gate
	now := time.Now()
	base := g.until
	if d.stats.RateStopped || d.denied {
		return
	}
	if !base.After(now) {
		d.reduceParallel()
		base = now
		g.rounds++
		if g.rounds >= 3 {
			d.stats.RateStopped = true
			if d.stop != nil {
				d.stop()
			}
			if d.blocked != nil {
				close(d.blocked)
			}
			return
		}
	}
	// 重复的短 Retry-After 不能让所有工作协程每秒打一次网关。
	delay := retryDelay(raw, now, 15*time.Second)
	if g.rounds > 1 {
		delay = max(delay, 30*time.Second)
	}
	until := now.Add(delay)
	if until.After(base) {
		g.until = until
		d.stats.CooldownMS += (until.Sub(base)).Milliseconds()
	}
}

func (d *dispatcher) enter(ctx context.Context) (bool, bool) {
	for {
		d.mu.Lock()
		if d.denied || d.stats.RateStopped || ctx.Err() != nil {
			d.mu.Unlock()
			return false, false
		}
		if d.blocked == nil {
			d.blocked = make(chan struct{})
		}
		blocked := d.blocked
		g := &d.gate
		if delay := time.Until(g.until); delay > 0 {
			d.mu.Unlock()
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return false, false
			case <-blocked:
				timer.Stop()
				return false, false
			case <-timer.C:
			}
			continue
		}
		if done := g.probe; done != nil {
			d.mu.Unlock()
			select {
			case <-ctx.Done():
				return false, false
			case <-blocked:
				return false, false
			case <-done:
			}
			continue
		}
		if w := &d.window; w.limit > 0 && d.active >= w.limit {
			if w.room == nil {
				w.room = make(chan struct{})
			}
			room := w.room
			d.mu.Unlock()
			select {
			case <-ctx.Done():
				return false, false
			case <-blocked:
				return false, false
			case <-room:
			}
			continue
		}
		probe := !g.until.IsZero()
		if probe {
			g.probe = make(chan struct{})
		}
		d.active++
		d.stats.Peak = max(d.stats.Peak, d.active)
		d.mu.Unlock()
		return probe, true
	}
}

// 调用方持有调度锁，较晚返回的限流响应不能被较早的成功请求清除。
func (d *dispatcher) finishProbe(probe bool) {
	if !probe {
		return
	}
	g := &d.gate
	close(g.probe)
	g.probe = nil
	if !g.until.After(time.Now()) {
		*g = cooldown{}
	}
}

func (d *dispatcher) attempt(ctx context.Context, client *http.Client, endpoint string, r draftRequest) (string, string) {
	var body []byte
	var extended bool
	for {
		probe, ok := d.enter(ctx)
		if !ok {
			return "", "stopped"
		}
		if body == nil {
			body, extended = d.payload(r)
		}
		text, n, reason := d.requestDraft(ctx, client, endpoint, r, body)
		if reason == "unsupported_reasoning" && !extended {
			reason = "response"
		}
		d.record(r.route, reason, n, probe)
		if reason != "rate_limit" {
			return text, reason
		}
	}
}
