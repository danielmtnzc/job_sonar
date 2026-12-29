//go:build !windows

// Test build: the same server without a window.
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
)

func downloadsDir() string           { return os.Getenv("HOME") }
func fallbackPaths(string) []string { return nil }
func command(ctx context.Context, exe string, args []string) *exec.Cmd {
	return exec.CommandContext(ctx, exe, args...)
}
func openConsole(string, []string, string) error { return nil }
func openURL(u string)                           { fmt.Println("OPEN", u) }

func main() {
	a, err := serve(os.Args[1])
	if err != nil {
		panic(err)
	}
	fmt.Println("http://" + a.host + "/")
	select {}
}
