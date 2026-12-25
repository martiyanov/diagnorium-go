//go:build !windows

package wincollect

import (
	"context"

	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
)

func EnrichStorageReliability(ctx context.Context, disks []reportmodel.Disk) {}
