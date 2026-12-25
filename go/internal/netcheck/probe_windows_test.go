//go:build windows

package netcheck

import (
	"context"
	"testing"
	"time"
)

func TestICMPLoopback(t *testing.T) {
	d, err := icmpProbe(context.Background(), "127.0.0.1", time.Second)
	if err != nil {
		t.Fatalf("ICMP loopback failed: %v", err)
	}
	if d <= 0 {
		t.Fatalf("ICMP loopback duration = %v", d)
	}
	t.Logf("ICMP loopback: %v", d)
}
