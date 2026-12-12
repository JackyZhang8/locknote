package main

import (
	"context"
	"locknote/internal/core"
	"strings"
	"testing"
	"time"
)

func TestShutdownDuringInitialization(t *testing.T) {
	app := &App{dataDir: t.TempDir(), coreReady: make(chan struct{}), watcherStop: make(chan struct{})}
	removed := 0
	app.offReady = func() { removed++ }
	app.startupTimer = time.AfterFunc(time.Hour, func() { t.Error("startup timer fired") })
	app.startCoreInitialization(nil)
	app.startWindowWatcherOnce()
	app.shutdown(context.Background())
	app.shutdown(context.Background())
	app.startWindowWatcherOnce()
	if removed != 1 || app.IsCoreReady() || app.getCoreIfReady() != nil || app.startupTimer.Stop() {
		t.Fatal("resources survived shutdown")
	}
	if err := app.GetStartupError(); err != "" {
		t.Fatal(err)
	}
	vault, err := core.New(app.dataDir)
	if err != nil {
		t.Fatal(err)
	}
	vault.Close()
}

func TestWakeDetection(t *testing.T) {
	var watcher sleepWatcher
	if watcher.resumed(time.Hour, true) || watcher.resumed(time.Hour+time.Millisecond, true) {
		t.Fatal("startup or jitter triggered lock")
	}
	if watcher.resumed(0, false) {
		t.Fatal("failed sample triggered lock")
	}
	if !watcher.resumed(2*time.Hour, true) || watcher.resumed(2*time.Hour, true) {
		t.Fatal("wake must trigger exactly once")
	}
	if shouldLockWindow(false, true, false, false) || !shouldLockWindow(false, true, false, true) || !shouldLockWindow(true, false, true, false) {
		t.Fatal("window lock settings ignored")
	}
	if _, ok := suspendedTime(); !ok {
		t.Fatal("sleep clock unavailable")
	}
}

func TestSanitizeFileName(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{"bad/name\\file:?.md", "bad_name_file__.md"},
		{" .hidden. ", "hidden"},
		{"\x00\x1f", "__"},
		{"...", "note"},
	}
	for _, test := range tests {
		if got := sanitizeFileName(test.name); got != test.want {
			t.Errorf("sanitizeFileName(%q) = %q, want %q", test.name, got, test.want)
		}
	}
	if got := len([]rune(sanitizeFileName(strings.Repeat("x", 101)))); got != 100 {
		t.Fatalf("sanitized filename length = %d, want 100", got)
	}
}
