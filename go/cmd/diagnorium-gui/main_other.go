//go:build !windows

package main

import "fmt"

func main() {
	fmt.Println("Diagnorium GUI is available on Windows only. Use the CLI build for tests.")
}
