package scheduler

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRunBoundedAndOrdered(t *testing.T) {
	var active, peak int32
	tasks := make([]Task, 8)
	for i := range tasks {
		i := i
		tasks[i] = Task{ID: string(rune('a' + i)), Timeout: time.Second, Run: func(context.Context) (any, error) {
			now := atomic.AddInt32(&active, 1)
			for {
				p := atomic.LoadInt32(&peak)
				if now <= p || atomic.CompareAndSwapInt32(&peak, p, now) {
					break
				}
			}
			time.Sleep(20 * time.Millisecond)
			atomic.AddInt32(&active, -1)
			return i, nil
		}}
	}
	got := Run(context.Background(), tasks, 2)
	if peak > 2 {
		t.Fatalf("peak parallelism %d, want <=2", peak)
	}
	for i, r := range got {
		if r.Err != nil || r.Value.(int) != i {
			t.Fatalf("result %d: %+v", i, r)
		}
	}
}

func TestTimeoutAndError(t *testing.T) {
	tasks := []Task{
		{ID: "slow", Timeout: 20 * time.Millisecond, Run: func(context.Context) (any, error) { time.Sleep(time.Second); return 1, nil }},
		{ID: "fail", Timeout: time.Second, Run: func(context.Context) (any, error) { return nil, errors.New("boom") }},
	}
	got := Run(context.Background(), tasks, 2)
	if !got[0].TimedOut {
		t.Fatalf("slow task was not marked timed out: %+v", got[0])
	}
	if got[1].Err == nil || got[1].TimedOut {
		t.Fatalf("fail task status wrong: %+v", got[1])
	}
	if status, ok := Status(got[0]); ok || status != "timeout" {
		t.Fatalf("status = %q %v", status, ok)
	}
}

func TestRunWithProgress(t *testing.T) {
	tasks := []Task{
		{ID: "a", Timeout: time.Second, Run: func(context.Context) (any, error) { return 1, nil }},
		{ID: "b", Timeout: time.Second, Run: func(context.Context) (any, error) { return nil, errors.New("boom") }},
	}
	var mu sync.Mutex
	var seen []string
	got := RunWithProgress(context.Background(), tasks, 2, func(r Result) {
		mu.Lock()
		seen = append(seen, r.ID)
		mu.Unlock()
	})
	if len(got) != 2 || len(seen) != 2 {
		t.Fatalf("results=%d progress=%d, want 2/2", len(got), len(seen))
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 2 || seen[0] == seen[1] || (seen[0] != "a" && seen[0] != "b") {
		t.Fatalf("unexpected progress ids: %v", seen)
	}
}
