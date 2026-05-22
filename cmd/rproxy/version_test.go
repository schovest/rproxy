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
