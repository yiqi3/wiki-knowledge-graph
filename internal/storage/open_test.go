package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConcurrentFirstOpen(t *testing.T) {
	root, dir := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	reg, err := OpenRegistry(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	p, err := reg.RegisterProject(root)
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 8)
	for range 8 {
		go func() {
			<-start
			s, err := OpenProjectStore(dir, p.ProjectID)
			if err == nil {
				err = s.Close()
			}
			results <- err
		}()
	}
	close(start)
	for range 8 {
		if err := <-results; err != nil {
			t.Errorf("并发打开失败 %T %v", err, err)
		}
	}
}
