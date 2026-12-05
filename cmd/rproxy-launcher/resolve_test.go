package main

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTestFile(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
	return p
}

func TestDesktopNames(t *testing.T) {
	tests := []struct {
		goos   string
		goarch string
		want   []string
	}{
		{"windows", "amd64", []string{"rproxy-desktop.exe", "rproxy-desktop-windows-amd64.exe", "rproxy-desktop-windows-arm64.exe", "rproxy-app.exe"}},
		{"linux", "amd64", []string{"rproxy-desktop", "rproxy-desktop-linux-amd64", "rproxy-desktop-linux-arm64", "rproxy-app"}},
		{"linux", "arm64", []string{"rproxy-desktop", "rproxy-desktop-linux-arm64", "rproxy-desktop-linux-amd64", "rproxy-app"}},
		{"darwin", "arm64", []string{"rproxy-desktop", "rproxy-desktop-darwin-arm64", "rproxy-desktop-darwin-amd64", "rproxy-app"}},
		{"plan9", "amd64", []string{"rproxy-desktop", "rproxy-desktop-plan9-amd64", "rproxy-desktop-plan9-arm64", "rproxy-app"}},
	}
	for _, tt := range tests {
		got := desktopNames(tt.goos, tt.goarch)
		if len(got) != len(tt.want) {
			t.Fatalf("desktopNames(%q, %q) = %v, want %v", tt.goos, tt.goarch, got, tt.want)
		}
		for i := range got {
			if got[i] != tt.want[i] {
				t.Errorf("desktopNames(%q, %q)[%d] = %q, want %q", tt.goos, tt.goarch, i, got[i], tt.want[i])
			}
		}
	}
}

func TestExpectedTarget(t *testing.T) {
	tests := []struct {
		goos string
		want string
	}{
		{"windows", "rproxy-desktop.exe"},
		{"linux", "rproxy-desktop"},
		{"darwin", "rproxy.app"},
	}
	for _, tt := range tests {
		if got := expectedTarget(tt.goos); got != tt.want {
			t.Errorf("expectedTarget(%q) = %q, want %q", tt.goos, got, tt.want)
		}
	}
}

func TestPickTarget(t *testing.T) {
	tests := []struct {
		name       string
		goos       string
		files      []string
		dirs       []string
		self       string
		wantPath   string
		wantBundle bool
	}{
		{
			name:     "windows fixed name",
			goos:     "windows",
			files:    []string{"rproxy-desktop.exe"},
			wantPath: "rproxy-desktop.exe",
		},
		{
			name:     "linux fixed name",
			goos:     "linux",
			files:    []string{"rproxy-desktop"},
			wantPath: "rproxy-desktop",
		},
		{
			name:       "darwin app bundle",
			goos:       "darwin",
			dirs:       []string{"rproxy.app"},
			wantPath:   "rproxy.app",
			wantBundle: true,
		},
		{
			name:       "darwin app bundle preferred over bare binary",
			goos:       "darwin",
			files:      []string{"rproxy-desktop"},
			dirs:       []string{"rproxy.app"},
			wantPath:   "rproxy.app",
			wantBundle: true,
		},
		{
			name:     "fixed name preferred over arch suffixed",
			goos:     "windows",
			files:    []string{"rproxy-desktop-windows-amd64.exe", "rproxy-desktop.exe"},
			wantPath: "rproxy-desktop.exe",
		},
		{
			name:     "arch suffixed fallback",
			goos:     "linux",
			files:    []string{"rproxy-desktop-linux-arm64"},
			wantPath: "rproxy-desktop-linux-arm64",
		},
		{
			name:     "glob fallback",
			goos:     "linux",
			files:    []string{"rproxy-desktop-custom"},
			wantPath: "rproxy-desktop-custom",
		},
		{
			name: "missing",
			goos: "linux",
		},
		{
			name:  "skips launcher itself in glob fallback",
			goos:  "linux",
			files: []string{"rproxy-desktop-custom"},
			self:  "rproxy-desktop-custom",
		},
		{
			name:     "ignores unrelated files",
			goos:     "linux",
			files:    []string{"launch", "rproxy"},
			wantPath: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, f := range tt.files {
				writeTestFile(t, dir, f)
			}
			for _, d := range tt.dirs {
				if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
					t.Fatalf("mkdir %s: %v", d, err)
				}
			}

			self := filepath.Join(dir, "launch")
			if tt.self != "" {
				self = filepath.Join(dir, tt.self)
			}

			got, ok := pickTarget(dir, self, tt.goos, "amd64")
			if tt.wantPath == "" {
				if ok {
					t.Fatalf("pickTarget() = %+v, want not found", got)
				}
				return
			}
			if !ok {
				t.Fatalf("pickTarget() not found, want %q", tt.wantPath)
			}
			if got.path != filepath.Join(dir, tt.wantPath) {
				t.Errorf("pickTarget().path = %q, want %q", got.path, filepath.Join(dir, tt.wantPath))
			}
			if got.bundle != tt.wantBundle {
				t.Errorf("pickTarget().bundle = %v, want %v", got.bundle, tt.wantBundle)
			}
		})
	}
}

func TestPickTargetPrefersRunningArch(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "rproxy-desktop-linux-amd64")
	writeTestFile(t, dir, "rproxy-desktop-linux-arm64")

	got, ok := pickTarget(dir, filepath.Join(dir, "launch"), "linux", "arm64")
	if !ok {
		t.Fatal("pickTarget() not found")
	}
	want := filepath.Join(dir, "rproxy-desktop-linux-arm64")
	if got.path != want {
		t.Fatalf("pickTarget().path = %q, want %q", got.path, want)
	}
}

func TestPickTargetRejectsDirectoryWithDesktopName(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "rproxy-desktop"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, ok := pickTarget(dir, filepath.Join(dir, "launch"), "linux", "amd64"); ok {
		t.Fatalf("pickTarget() = %+v, want not found for a directory", got)
	}
}
