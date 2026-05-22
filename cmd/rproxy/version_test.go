package main

import "testing"

func TestFormatShortVersion(t *testing.T) {
	tests := []struct {
		name    string
		version string
		commit  string
		want    string
	}{
		{
			name:    "injected",
			version: "v1.1.2",
			commit:  "5b43c08",
			want:    "rproxy version v1.1.2, build 5b43c08",
		},
		{
			name:    "not injected",
			version: "dev",
			commit:  "unknown",
			want:    "rproxy version dev, build unknown",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatShortVersion(tt.version, tt.commit)
			if got != tt.want {
				t.Errorf("formatShortVersion(%q, %q) = %q, want %q",
					tt.version, tt.commit, got, tt.want)
			}
		})
	}
}

func TestFormatLongVersion(t *testing.T) {
	got := formatLongVersion(
		"v1.1.2",
		"5b43c08",
		"2026-05-22T10:30:00Z",
		"go1.23.4",
		"linux/amd64",
	)
	want := "rproxy v1.1.2\n" +
		"  Commit:     5b43c08\n" +
		"  Built:      2026-05-22T10:30:00Z\n" +
		"  Go version: go1.23.4\n" +
		"  OS/Arch:    linux/amd64"
	if got != want {
		t.Errorf("formatLongVersion output mismatch:\n got: %q\nwant: %q", got, want)
	}
}

func TestFormatLongVersionUnknown(t *testing.T) {
	got := formatLongVersion("dev", "unknown", "unknown", "go1.23.4", "linux/amd64")
	want := "rproxy dev\n" +
		"  Commit:     unknown\n" +
		"  Built:      unknown\n" +
		"  Go version: go1.23.4\n" +
		"  OS/Arch:    linux/amd64"
	if got != want {
		t.Errorf("formatLongVersion (unknown) output mismatch:\n got: %q\nwant: %q", got, want)
	}
}
