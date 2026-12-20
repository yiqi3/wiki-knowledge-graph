package mcp

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestQueuesAreIndependent(t *testing.T) {
	s := newScheduler(2)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	a, err := s.acquire(ctx, "A", "scanning")
	if err != nil {
		t.Fatal(err)
	}
	defer a()
	waiting, stop := context.WithCancel(ctx)
	defer stop()
	result := make(chan error, 1)
	go func() {
		release, err := s.acquire(waiting, "A", "writing")
		if err == nil {
			release()
		}
		result <- err
	}()
	for s.status("A").Waiting != 1 {
		if ctx.Err() != nil {
			t.Fatal("同项目任务未进入等待")
		}
		time.Sleep(time.Millisecond)
	}
	b, err := s.acquire(ctx, "B", "scanning")
	if err != nil {
		t.Fatal(err)
	}
	defer b()
	s.phase("A", "indexing")
	if status := s.status("A"); status.Phase != "indexing" || status.Waiting != 1 {
		t.Fatal(status)
	}
	limited, done := context.WithTimeout(ctx, 20*time.Millisecond)
	defer done()
	if _, err := s.acquire(limited, "C", "scanning"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	stop()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	a()
	b()
	if len(s.projects) != 0 {
		t.Fatal("任务结束后队列未释放")
	}
}

func TestGateRecoversAfterPanic(t *testing.T) {
	s := newScheduler(1)
	func() {
		defer func() { _ = recover() }()
		done, err := s.acquire(context.Background(), "project", "writing")
		if err != nil {
			t.Fatal(err)
		}
		defer done()
		panic("测试异常")
	}()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	done, err := s.acquire(ctx, "project", "writing")
	if err != nil {
		t.Fatal(err)
	}
	done()
	if s.status("project").Phase != "idle" {
		t.Fatal("异常后未释放")
	}
}
