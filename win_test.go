//go:build windows

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQuoted(t *testing.T) {
	got := quoted(`C:\a b\x.cmd`, []string{"-p", "two words", "a,b", "one"})
	if want := `"C:\a b\x.cmd" -p "two words" "a,b" one`; got != want {
		t.Errorf("got %s", got)
	}
}

func TestIsScript(t *testing.T) {
	for p, want := range map[string]bool{`a.cmd`: true, `a.BAT`: true, `a.exe`: false, `a`: false} {
		if isScript(p) != want {
			t.Errorf("isScript(%q) = %v", p, !want)
		}
	}
}

// Tools installed with npm are .cmd files, often under a user folder with spaces.
func TestRunsCmdLauncher(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Ana María (casa)")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "claude.cmd")
	if err := os.WriteFile(exe, []byte("@echo off\r\necho [%~1] [%~2] [%~3]\r\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	out, err := command(context.Background(), exe, []string{"-p", "dos palabras", "WebSearch,WebFetch"}).Output()
	if got := strings.TrimSpace(string(out)); err != nil || got != "[-p] [dos palabras] [WebSearch,WebFetch]" {
		t.Errorf("got %q, %v", got, err)
	}
}
