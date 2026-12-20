// tasks 提供按项目互斥的简单任务状态跟踪。
package web

import (
	"context"
	"errors"
	"sync"
)

type projectTask struct {
	sem   chan struct{}
	phase string
}

type taskTracker struct {
	mu       sync.Mutex
	projects map[string]*projectTask
}

func newTaskTracker() *taskTracker {
	return &taskTracker{projects: make(map[string]*projectTask)}
}

func (t *taskTracker) status(id string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if p := t.projects[id]; p != nil && p.phase != "" {
		return p.phase
	}
	return "idle"
}

// acquire 等待项目互斥槽，拿到后进入执行态；ctx 取消时返回超时错误。
func (t *taskTracker) acquire(ctx context.Context, id, phase string) (func(), error) {
	t.mu.Lock()
	p := t.projects[id]
	if p == nil {
		p = &projectTask{sem: make(chan struct{}, 1)}
		t.projects[id] = p
	}
	t.mu.Unlock()
	select {
	case p.sem <- struct{}{}:
	case <-ctx.Done():
		return nil, errors.New("任务尚未结束或等待超时，请稍后重试")
	}
	t.mu.Lock()
	p.phase = phase
	t.mu.Unlock()
	return sync.OnceFunc(func() {
		t.mu.Lock()
		p.phase = ""
		t.mu.Unlock()
		<-p.sem
	}), nil
}
