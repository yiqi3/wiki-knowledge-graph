package cmd

import (
	"context"
	"testing"
	"time"
)

func TestWindowWaitAndRecover(t *testing.T) {
	d := &dispatcher{}
	d.stats.Peak = 8
	d.throttle("1")
	d.throttle("1")
	if d.window.limit != 4 || d.stats.Reductions != 1 {
		t.Fatal(d.window)
	}
	d.gate.until = time.Now().Add(-time.Second)
	p, ok := d.enter(t.Context())
	if !p || !ok {
		t.Fatal("未探测")
	}
	d.record(0, "", modelUsage{}, p)
	for range 4 {
		if _, ok := d.enter(t.Context()); !ok {
			t.Fatal("可用额度被拒绝")
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, ok := d.enter(ctx); ok {
		t.Fatal("恢复后并发过高")
	}
	for range 4 {
		d.record(0, "", modelUsage{}, false)
	}
	for range 4 {
		d.enter(t.Context())
		d.record(0, "", modelUsage{}, false)
	}
	if d.window.limit != 5 {
		t.Fatal("成功后未逐步恢复", d.window)
	}
}
