//go:build linux

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// userFolder is a throwaway home, with a name that needs care.
func userFolder(t *testing.T) string {
	h := filepath.Join(t.TempDir(), "Ana María $1")
	t.Setenv("HOME", h)
	t.Setenv("XDG_DATA_HOME", "")
	return h
}

func TestInstallAndUninstall(t *testing.T) {
	h := userFolder(t)
	self := filepath.Join(t.TempDir(), "JobSonar")
	if err := os.WriteFile(self, []byte("programa"), 0o755); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second time is an update
		if err := installFiles(self); err != nil {
			t.Fatal(err)
		}
	}
	if i, err := os.Stat(programPath()); err != nil || i.Mode()&0o100 == 0 {
		t.Fatalf("program: %v", err)
	}
	entry, err := os.ReadFile(entryPath())
	if err != nil || !strings.Contains(string(entry), "--uninstall") || !strings.Contains(string(entry), `\\$1/`) {
		t.Errorf("menu entry: %v\n%s", err, entry)
	}
	os.MkdirAll(dataDir(), 0o700)
	os.WriteFile(filepath.Join(dataDir(), "datos.json"), []byte("{}"), 0o600)
	keep := filepath.Join(h, ".local", "share", "otra-app")
	os.MkdirAll(keep, 0o700)

	if err := removeFiles(); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{programPath(), entryPath(), iconPath(), dataDir()} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("still there: %s", p)
		}
	}
	if _, err := os.Stat(keep); err != nil {
		t.Error("deleted something of another program")
	}
}

func TestFindsToolsOutsideThePath(t *testing.T) {
	h := userFolder(t)
	want := filepath.Join(h, ".nvm", "versions", "node", "v22", "bin", "codex")
	if !slices.Contains(fallbackPaths("claude"), filepath.Join(h, ".local", "bin", "claude")) {
		t.Error("~/.local/bin is not searched")
	}
	os.MkdirAll(filepath.Dir(want), 0o700)
	os.WriteFile(want, nil, 0o700)
	if !slices.Contains(fallbackPaths("codex"), want) {
		t.Error("nvm is not searched")
	}
}

func TestOnlyOneAtATime(t *testing.T) {
	dir := t.TempDir()
	f, free := lock(dir)
	if !free {
		t.Fatal("first one refused")
	}
	f.WriteAt([]byte("123 http://127.0.0.1:5/\n"), 0)
	second, free := lock(dir)
	if free {
		t.Fatal("a second one got in")
	}
	if pid, url := other(second); pid != 123 || url != "http://127.0.0.1:5/" {
		t.Errorf("got %d %q", pid, url)
	}
	f.Close()
	if _, free := lock(dir); !free {
		t.Error("still locked after closing")
	}
}

func TestEndsWhenThePageIsGone(t *testing.T) {
	a := testApp(t)
	go func() {
		for range 5 {
			call(a, "GET", "/api/ping", "")
			time.Sleep(100 * time.Millisecond)
		}
	}()
	start := time.Now()
	waitIdle(a, 300*time.Millisecond)
	if d := time.Since(start); d < 600*time.Millisecond || d > 3*time.Second {
		t.Errorf("ended after %v", d)
	}
}
