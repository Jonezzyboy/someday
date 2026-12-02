package main

import (
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCreateIssueFilesOnlyOnceUnderDoublePress(t *testing.T) {
	store, _ := OpenStore(filepath.Join(t.TempDir(), "ideas.json"))
	idea, _ := store.Add(Idea{Title: "x", Kind: "bug"})
	a := &App{store: store}
	var created atomic.Int32
	create := func(Idea) (string, error) {
		created.Add(1)
		time.Sleep(20 * time.Millisecond)
		return "https://github.com/o/r/issues/1", nil
	}
	var wg sync.WaitGroup
	var errs [2]error
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = a.createIssue(idea.ID, create)
		}()
	}
	wg.Wait()
	if created.Load() != 1 || errors.Join(errs[:]...) == nil {
		t.Fatalf("created %d issues, errs=%v", created.Load(), errs)
	}
}
