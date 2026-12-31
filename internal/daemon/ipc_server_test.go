package daemon

import (
	"bufio"
	"net"
	"strings"
	"testing"
	"time"

	"rproxy/internal/config"
)

func startTestIPC(t *testing.T, configure func(*IPCServer)) (*IPCServer, string) {
	t.Helper()
	s := NewIPCServer(New(&config.Config{}))
	if configure != nil {
		configure(s)
	}
	if err := s.Listen("127.0.0.1:0"); err != nil {
		t.Fatalf("Listen: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s, s.Addr()
}

// A client that connects and never sends must not hold a goroutine forever.
func TestIPCServerDropsIdleConnections(t *testing.T) {
	_, addr := startTestIPC(t, func(s *IPCServer) {
		s.readTimeout = 150 * time.Millisecond
	})

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))

	if _, err := conn.Read(make([]byte, 1)); err == nil {
		t.Fatal("idle IPC connection was not closed by the server")
	}
}

// Concurrent clients are bounded so a local flood cannot exhaust goroutines.
func TestIPCServerRejectsExcessConnections(t *testing.T) {
	_, addr := startTestIPC(t, func(s *IPCServer) {
		s.maxConns = 1
		s.readTimeout = 5 * time.Second
	})

	first, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()

	second, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	second.SetReadDeadline(time.Now().Add(3 * time.Second))

	line, err := bufio.NewReader(second).ReadString('\n')
	if err != nil {
		t.Fatalf("excess connection got no response: %v", err)
	}
	if !strings.Contains(line, "server busy") {
		t.Fatalf("excess connection response = %q, want server busy", line)
	}
}
