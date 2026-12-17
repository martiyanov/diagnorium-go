//go:build !windows

package wincollect

import (
	"context"
	"errors"
)

func RunModule(context.Context, string) (any, error) {
	return nil, errors.New("Go quick-scan workers are Windows-only")
}

func runModuleIsolated(context.Context, string) (any, error) {
	return nil, errors.New("Go quick-scan workers are Windows-only")
}
