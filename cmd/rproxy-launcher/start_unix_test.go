//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestStartTarget runs a stand-in desktop binary and verifies the launcher
// really starts it with the working directory and arguments we expect. The
// stand-in writes its argv/cwd into a marker file so the assertion stays
// cross-platform.
func TestStartTarget(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(t.TempDir(), "marker")

	script := filepath.Join(dir, "rproxy-desktop")
	// Write to a temp file and rename: the test polls for the marker, so it must
	// never observe a created-but-still-empty file.
	staging := marker + ".tmp"
	body := "#!/bin/sh\n" +
		"{ pwd; printf '%s\\n' \"$1\"; } > " + shellQuote(staging) + "\n" +
		"mv " + shellQuote(staging) + " " + shellQuote(marker) + "\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write fake desktop: %v", err)
	}

	if err := startTarget(target{path: script}, dir, []string{"--gui"}); err != nil {
		t.Fatalf("startTarget() error = %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(marker)
		if err == nil {
			want := dir + "\n--gui\n"
			if string(data) != want {
				t.Fatalf("marker = %q, want %q", data, want)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("fake desktop binary was not started")
}

func shellQuote(s string) string {
	return "'" + s + "'"
}
