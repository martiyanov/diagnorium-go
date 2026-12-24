//go:build !windows

package main

import "fmt"

func runWatchProbe(args []string) int {
	fmt.Println("watch-probe is available on Windows only")
	return 2
}
