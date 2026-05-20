package logger

import (
	"testing"
)

func TestRingBufferPush(t *testing.T) {
	rb := NewRingBuffer(3)
	rb.Push(LogEntry{Level: Info, Message: "a"})
	rb.Push(LogEntry{Level: Info, Message: "b"})
	rb.Push(LogEntry{Level: Info, Message: "c"})

	entries := rb.All()
	if len(entries) != 3 {
		t.Fatalf("len = %d, want 3", len(entries))
	}
	if entries[0].Message != "a" || entries[2].Message != "c" {
		t.Errorf("entries = %v, want [a b c]", entries)
	}
}

func TestRingBufferOverflow(t *testing.T) {
	rb := NewRingBuffer(2)
	rb.Push(LogEntry{Level: Info, Message: "a"})
	rb.Push(LogEntry{Level: Info, Message: "b"})
	rb.Push(LogEntry{Level: Info, Message: "c"})

	entries := rb.All()
	if len(entries) != 2 {
		t.Fatalf("len = %d, want 2", len(entries))
	}
	if entries[0].Message != "b" || entries[1].Message != "c" {
		t.Errorf("entries = %v, want [b c] (oldest evicted)", entries)
	}
}

func TestRingBufferSubscribe(t *testing.T) {
	rb := NewRingBuffer(10)
	ch := rb.Subscribe()

	rb.Push(LogEntry{Level: Info, Message: "test"})

	select {
	case entry := <-ch:
		if entry.Message != "test" {
			t.Errorf("got %q, want test", entry.Message)
		}
	default:
		t.Error("expected to receive log entry from subscription")
	}

	rb.Unsubscribe(ch)
}

func TestRingBufferAllEmpty(t *testing.T) {
	rb := NewRingBuffer(10)
	entries := rb.All()
	if len(entries) != 0 {
		t.Errorf("len = %d, want 0", len(entries))
	}
}
