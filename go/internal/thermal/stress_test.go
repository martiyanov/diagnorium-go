package thermal

import (
	"context"
	"testing"
	"time"
)

func TestBurnCPUStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		BurnCPU(ctx, 2)
		close(done)
	}()
	time.Sleep(40 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("BurnCPU did not stop after cancel")
	}
}

func TestRunCPULoadHonorsContext(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := RunCPULoad(ctx, 2*time.Second, 1, time.Second)
	if err == nil {
		t.Fatal("expected context error when parent is shorter than load+cooldown")
	}
	if elapsed := time.Since(start); elapsed > 1500*time.Millisecond {
		t.Fatalf("run took too long after context deadline: %s", elapsed)
	}
}
