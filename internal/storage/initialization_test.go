package storage

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestInitializationQueue(t *testing.T) {
	var active atomic.Int32
	var wg sync.WaitGroup
	first := make(chan struct{})
	release := make(chan struct{})
	failed := errors.New("模拟初始化失败")
	wg.Add(1)
	go func() {
		defer wg.Done()
		err := initializeSQLite("a", func() error {
			active.Add(1)
			close(first)
			<-release
			active.Add(-1)
			return failed
		})
		if !errors.Is(err, failed) {
			t.Error(err)
		}
	}()
	<-first
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := initializeSQLite("a", func() error {
				if active.Add(1) != 1 {
					t.Error("同库初始化发生重叠")
				}
				active.Add(-1)
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	other := make(chan error, 1)
	go func() { other <- initializeSQLite("b", func() error { return nil }) }()
	select {
	case err := <-other:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Error("不同数据库互相阻塞")
	}
	close(release)
	wg.Wait()
	if _, ok := opening.Load("a"); ok {
		t.Error("仍有初始化记录")
	}
}
