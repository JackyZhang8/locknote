package main

import (
	"strings"
	"testing"
	"time"
)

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
