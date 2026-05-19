package proxy

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"
)

func TestUDPProxy(t *testing.T) {
	// Start a UDP echo server
	upstreamAddr, err := net.ResolveUDPAddr("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	upstream, err := net.ListenUDP("udp", upstreamAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer upstream.Close()
	go func() {
		buf := make([]byte, 65535)
		for {
			n, addr, err := upstream.ReadFromUDP(buf)
			if err != nil {
				return
			}
			upstream.WriteToUDP(buf[:n], addr)
		}
	}()

	// Start rproxy UDP listener
	localAddr, err := net.ResolveUDPAddr("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	local, err := net.ListenUDP("udp", localAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	udpProxy := &UDPProxy{
		Name:       "test-udp",
		LocalAddr:  local.LocalAddr().String(),
		RemoteAddr: upstream.LocalAddr().String(),
	}
	go udpProxy.Serve(ctx, local)

	// Send a UDP packet and wait for echo
	client, err := net.Dial("udp", local.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	msg := "hello udp"
	if _, err := client.Write([]byte(msg)); err != nil {
		t.Fatal(err)
	}

	client.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 65535)
	n, err := client.Read(buf)
	if err != nil {
		t.Fatalf("read error: %v", err)
	}
	if string(buf[:n]) != msg {
		t.Errorf("got %q, want %q", string(buf[:n]), msg)
	}
}

func TestUDPProxyMultipleClients(t *testing.T) {
	upstreamAddr, err := net.ResolveUDPAddr("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	upstream, err := net.ListenUDP("udp", upstreamAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer upstream.Close()
	go func() {
		buf := make([]byte, 65535)
		for {
			n, addr, err := upstream.ReadFromUDP(buf)
			if err != nil {
				return
			}
			upstream.WriteToUDP(buf[:n], addr)
		}
	}()

	localAddr, err := net.ResolveUDPAddr("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	local, err := net.ListenUDP("udp", localAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	udpProxy := &UDPProxy{
		Name:       "test-udp-multi",
		LocalAddr:  local.LocalAddr().String(),
		RemoteAddr: upstream.LocalAddr().String(),
	}
	go udpProxy.Serve(ctx, local)

	// Multiple clients
	done := make(chan error, 3)
	for i := 0; i < 3; i++ {
		go func() {
			conn, err := net.Dial("udp", local.LocalAddr().String())
			if err != nil {
				done <- err
				return
			}
			defer conn.Close()
			msg := "ping"
			if _, err := conn.Write([]byte(msg)); err != nil {
				done <- err
				return
			}
			conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			buf := make([]byte, 65535)
			n, err := conn.Read(buf)
			if err != nil {
				done <- err
				return
			}
			if string(buf[:n]) != msg {
				done <- fmt.Errorf("data mismatch: got %q, want %q", string(buf[:n]), msg)
				return
			}
			done <- nil
		}()
	}
	for i := 0; i < 3; i++ {
		if err := <-done; err != nil {
			t.Errorf("client %d: %v", i, err)
		}
	}
}
