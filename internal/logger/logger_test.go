package logger

import (
	"bytes"
	"strings"
	"sync"
	"testing"
)

func TestSetOutputCapturesWrites(t *testing.T) {
	l := &Logger{ring: NewRingBuffer(10)}
	var buf bytes.Buffer
	l.SetOutput(&buf)

	l.log(Info, "rule-a", "hello %s", "world")

	out := buf.String()
	if !strings.Contains(out, "INFO") || !strings.Contains(out, "rule-a") || !strings.Contains(out, "hello world") {
		t.Errorf("output = %q, want to contain INFO, rule-a, hello world", out)
	}
}

func TestOutputReturnsCurrentWriter(t *testing.T) {
	l := &Logger{ring: NewRingBuffer(10)}
	var buf bytes.Buffer
	l.SetOutput(&buf)
	if l.Output() != &buf {
		t.Errorf("Output() did not return the writer set via SetOutput")
	}
}

func TestSysInfofRuleIsSystem(t *testing.T) {
	// Use a fresh local logger to avoid polluting Default's ring buffer
	saved := Default
	defer func() { Default = saved }()
	Default = &Logger{ring: NewRingBuffer(10)}
	var buf bytes.Buffer
	Default.SetOutput(&buf)

	SysInfof("daemon started")

	entries := Default.ring.All()
	if len(entries) != 1 {
		t.Fatalf("ring len = %d, want 1", len(entries))
	}
	if entries[0].Rule != "system" {
		t.Errorf("rule = %q, want system", entries[0].Rule)
	}
	if entries[0].Level != Info {
		t.Errorf("level = %v, want Info", entries[0].Level)
	}
	if entries[0].Message != "daemon started" {
		t.Errorf("message = %q, want daemon started", entries[0].Message)
	}
}

func TestSetOutputConcurrent(t *testing.T) {
	l := &Logger{ring: NewRingBuffer(100)}
	var buf bytes.Buffer
	l.SetOutput(&buf)

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			l.log(Info, "r", "concurrent write")
		}()
		go func() {
			defer wg.Done()
			var b bytes.Buffer
			l.SetOutput(&b)
		}()
	}
	wg.Wait()
	// success = no panic, no race when run with -race
}
