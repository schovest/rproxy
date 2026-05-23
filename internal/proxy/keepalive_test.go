package proxy

import (
	"net"
	"testing"
	"time"
)

func TestKeepAliveListenerAccept(t *testing.T) {
	inner, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer inner.Close()

	kl := &keepAliveListener{
		Listener: inner,
		idle:     15 * time.Second,
	}

	accepted := make(chan net.Conn, 1)
	acceptErr := make(chan error, 1)
	go func() {
		conn, err := kl.Accept()
		if err != nil {
			acceptErr <- err
			return
		}
		accepted <- conn
	}()

	client, err := net.Dial("tcp", inner.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	select {
	case err := <-acceptErr:
		t.Fatalf("Accept error: %v", err)
	case conn := <-accepted:
		defer conn.Close()
		if tc, ok := conn.(*net.TCPConn); !ok {
			t.Error("expected accepted conn to be *net.TCPConn")
		} else {
			_ = tc
		}
	}
}

func TestKeepAliveListenerAcceptError(t *testing.T) {
	inner, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	inner.Close()

	kl := &keepAliveListener{
		Listener: inner,
		idle:     15 * time.Second,
	}

	_, err = kl.Accept()
	if err == nil {
		t.Error("expected Accept error after listener closed")
	}
}

func TestKeepAliveListenerDefaultIdle(t *testing.T) {
	if defaultKeepAliveIdle != 15*time.Second {
		t.Errorf("defaultKeepAliveIdle = %v, want 15s", defaultKeepAliveIdle)
	}
}
