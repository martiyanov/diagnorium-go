package scheduler

import (
	"context"
	"errors"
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
