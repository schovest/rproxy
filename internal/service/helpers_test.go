package service

import "testing"

func TestIsLoopbackListen(t *testing.T) {
	tests := []struct {
		addr string
		want bool
	}{
		{"localhost:9528", true},
		{"127.0.0.1:9528", true},
		{"[::1]:9528", true},
		{"0.0.0.0:9528", false},
		{":9528", false},
		{"192.168.1.10:9528", false},
		{"example.com:9528", false},
	}
	for _, tt := range tests {
		if got := isLoopbackListen(tt.addr); got != tt.want {
			t.Errorf("isLoopbackListen(%q) = %v, want %v", tt.addr, got, tt.want)
		}
	}
}

func TestValidateListenAddr(t *testing.T) {
	valid := []string{"localhost:9528", "0.0.0.0:80", "[::]:9528", ":9528"}
	for _, addr := range valid {
		if err := validateListenAddr(addr); err != nil {
			t.Errorf("validateListenAddr(%q) = %v, want nil", addr, err)
		}
	}
	invalid := []string{"", "localhost", "localhost:0", "localhost:notaport", "localhost:70000"}
	for _, addr := range invalid {
		if err := validateListenAddr(addr); err == nil {
			t.Errorf("validateListenAddr(%q) = nil, want error", addr)
		}
	}
}

func TestJoinWindowsArgsQuotesSpaces(t *testing.T) {
	got := joinWindowsArgs([]string{"run", "--config", `C:\Program Files\rproxy\config.toml`})
	want := `run --config "C:\Program Files\rproxy\config.toml"`
	if got != want {
		t.Fatalf("joinWindowsArgs = %q, want %q", got, want)
	}
}
