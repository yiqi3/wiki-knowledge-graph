package mcp

import (
	"context"
	"errors"
	"sync"
	"time"
)

type scheduler struct {
	mu       sync.Mutex
	slots    chan struct{}
	projects map[string]*projectQueue
}

type taskStatus struct {
	Phase   string `json:"phase"`
	Waiting int    `json:"waiting"`
}

type projectQueue struct {
	turn chan struct{}
	taskStatus
}

func newScheduler(maxConcurrent int) *scheduler {
	return &scheduler{slots: make(chan struct{}, max(1, maxConcurrent)), projects: make(map[string]*projectQueue)}
}

func (s *scheduler) status(id string) taskStatus {
	if s != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		if q := s.projects[id]; q != nil {
			return q.taskStatus
		}
	}
	return taskStatus{Phase: "idle"}
}

func (s *scheduler) phase(id, phase string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if q := s.projects[id]; q != nil {
		q.Phase = phase
	}
}

func (d Deps) start(ctx context.Context, id, phase string) (context.Context, func(), error) {
	seconds := d.Config.TaskTimeoutSeconds
	if seconds <= 0 {
		seconds = 300
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(seconds)*time.Second)
	if d.tasks == nil {
		return ctx, cancel, nil
	}
	release, err := d.tasks.acquire(ctx, id, phase)
	if err != nil {
		cancel()
		return ctx, nil, errors.New("任务已取消或等待超时")
	}
	return ctx, func() { defer cancel(); release() }, nil
}

// 先排项目队列再占用全局名额，避免同项目的等待者挤占其他项目的执行机会。
func (s *scheduler) acquire(ctx context.Context, id, phase string) (func(), error) {
	s.mu.Lock()
	q := s.projects[id]
	if q == nil {
		q = &projectQueue{turn: make(chan struct{}, 1), taskStatus: taskStatus{Phase: "queued"}}
		s.projects[id] = q
	}
	q.Waiting++
	s.mu.Unlock()
	select {
	case <-ctx.Done():
		s.leave(id, q, false, false)
		return nil, ctx.Err()
	case q.turn <- struct{}{}:
	}
	select {
	case <-ctx.Done():
		s.leave(id, q, true, false)
		return nil, ctx.Err()
	case s.slots <- struct{}{}:
	}
	s.mu.Lock()
	q.Waiting--
	q.Phase = phase
	s.mu.Unlock()
	release := sync.OnceFunc(func() { s.leave(id, q, true, true) })
	if err := ctx.Err(); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

func (s *scheduler) leave(id string, q *projectQueue, ownsTurn, running bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if running {
		<-s.slots
	} else {
		q.Waiting--
	}
	if ownsTurn {
		q.Phase = "queued"
		<-q.turn
	}
	if q.Waiting == 0 && len(q.turn) == 0 {
		delete(s.projects, id)
	}
}
