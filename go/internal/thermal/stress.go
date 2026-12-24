package thermal

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

// burnSink prevents the compiler from eliminating the arithmetic loop.
var burnSink atomic.Uint64

// BurnCPU occupies workers goroutines with integer arithmetic until ctx is
// cancelled. It performs no syscalls and changes nothing in the system.
func BurnCPU(ctx context.Context, workers int) {
	if workers < 1 {
		workers = runtime.NumCPU()
	}
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(seed uint64) {
			defer wg.Done()
			x := seed + 0x9e3779b97f4a7c15
			for {
				select {
				case <-ctx.Done():
					return
				default:
				}
				for j := 0; j < 20000; j++ {
					x ^= x << 13
					x ^= x >> 7
					x ^= x << 17
				}
				burnSink.Store(x)
			}
		}(uint64(i) + 1)
	}
	wg.Wait()
}

// RunCPULoad burns all (or the requested) logical processors for duration and
// then waits cooldown so a thermal profile has a load phase and a cooldown
// phase. It is intended for a manual run with HWiNFO logging; it does not read
// temperature itself.
func RunCPULoad(ctx context.Context, duration time.Duration, workers int, cooldown time.Duration) error {
	if duration <= 0 {
		return nil
	}
	loadCtx, cancel := context.WithTimeout(ctx, duration)
	BurnCPU(loadCtx, workers)
	cancel()
	if cooldown > 0 {
		t := time.NewTimer(cooldown)
		defer t.Stop()
		select {
		case <-t.C:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return ctx.Err()
}
