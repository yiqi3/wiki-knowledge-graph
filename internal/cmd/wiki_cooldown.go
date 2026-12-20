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
	until   time.Time
	probe   chan struct{}
	backoff time.Duration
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
	if !base.After(now) {
		base = now
		g.backoff = min(30*time.Second, max(time.Second, 2*g.backoff))
	}
	until := now.Add(retryDelay(raw, now, g.backoff))
	if until.After(base) {
		g.until = until
		d.stats.CooldownMS += (until.Sub(base)).Milliseconds()
	}
}

func (d *dispatcher) enter(ctx context.Context) (bool, bool) {
	for {
		d.mu.Lock()
		if d.denied || ctx.Err() != nil {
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

func (d *dispatcher) attempt(ctx context.Context, client *http.Client, endpoint, model string, data []byte, system string, valid func(string) bool, route int) (string, string) {
	for {
		probe, ok := d.enter(ctx)
		if !ok {
			return "", "stopped"
		}
		text, n, reason := d.requestDraft(ctx, client, endpoint, model, data, system, valid)
		d.record(route, reason, n, probe)
		if reason != "rate_limit" {
			return text, reason
		}
	}
}
