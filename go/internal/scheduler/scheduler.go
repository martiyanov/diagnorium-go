package scheduler

import (
	"context"
	"sync"
	"time"
)

// Task is one independent diagnostic module. Run must be safe to call from a
// goroutine other than main. This scheduler bounds waiting and keeps the process
// alive; each module runs in its own isolated worker process (Job Object limit)
// in wincollect (see isolate_windows.go).
type Task struct {
	ID      string
	Timeout time.Duration
	Run     func(context.Context) (any, error)
}

type Result struct {
	ID       string
	Value    any
	Err      error
	TimedOut bool
	Duration time.Duration
}

// Run starts tasks with a bounded number of concurrent goroutines. Each task
// gets an individual timeout derived from ctx. The returned slice is in the
// same order as tasks, so output is deterministic.
func Run(ctx context.Context, tasks []Task, maxParallel int) []Result {
	return RunWithProgress(ctx, tasks, maxParallel, nil)
}

// RunWithProgress is Run with an optional callback invoked once for every
// finished task, from the task goroutine. The callback must not block on the UI
// thread; use it to post progress updates.
func RunWithProgress(ctx context.Context, tasks []Task, maxParallel int, onResult func(Result)) []Result {
	if maxParallel < 1 {
		maxParallel = 1
	}
	results := make([]Result, len(tasks))
	sem := make(chan struct{}, maxParallel)
	var wg sync.WaitGroup
	for i := range tasks {
		t := tasks[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				results[i] = Result{ID: t.ID, Err: ctx.Err(), TimedOut: true}
				if onResult != nil {
					onResult(results[i])
				}
				return
			}
			started := time.Now()
			runCtx, cancel := context.WithTimeout(ctx, t.Timeout)
			defer cancel()
			done := make(chan struct {
				value any
				err   error
			}, 1)
			go func() {
				value, err := t.Run(runCtx)
				done <- struct {
					value any
					err   error
				}{value, err}
			}()
			select {
			case got := <-done:
				results[i] = Result{ID: t.ID, Value: got.value, Err: got.err, Duration: time.Since(started)}
			case <-runCtx.Done():
				results[i] = Result{ID: t.ID, Err: runCtx.Err(), TimedOut: true, Duration: time.Since(started)}
			}
			if onResult != nil {
				onResult(results[i])
			}
		}()
	}
	wg.Wait()
	return results
}

// Status maps a scheduler result to the JSON module status vocabulary.
func Status(r Result) (string, bool) {
	if r.TimedOut {
		return "timeout", false
	}
	if r.Err != nil {
		return "error", false
	}
	return "ok", true
}
