//go:build !windows

package wincollect

import (
	"errors"

	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
	"github.com/martiyanov/diagnorium-go/internal/scheduler"
)

func Supported() bool                        { return false }
func IsElevated() bool                       { return false }
func Tasks(bool) []scheduler.Task            { return nil }
func Apply(*reportmodel.Report, string, any) {}
func ErrorClass(err error) string {
	if err == nil {
		return ""
	}
	return "go_collector_error"
}

var _ = errors.New
