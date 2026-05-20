package proxy

import (
	"sync"
	"testing"
)

func TestProxyStats(t *testing.T) {
	var s ProxyStats
	s.IncConn()
	s.IncConn()
	s.AddBytesIn(100)
	s.AddBytesOut(200)
	s.IncTotal()

	if s.ConnCount() != 2 {
		t.Errorf("ConnCount = %d, want 2", s.ConnCount())
	}
	if s.BytesIn() != 100 {
		t.Errorf("BytesIn = %d, want 100", s.BytesIn())
	}
	if s.BytesOut() != 200 {
		t.Errorf("BytesOut = %d, want 200", s.BytesOut())
	}
	if s.ConnTotal() != 1 {
		t.Errorf("ConnTotal = %d, want 1", s.ConnTotal())
	}
}

func TestProxyStatsConcurrent(t *testing.T) {
	var s ProxyStats
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.IncConn()
			s.AddBytesIn(10)
			s.AddBytesOut(20)
		}()
	}
	wg.Wait()

	if s.ConnCount() != 100 {
		t.Errorf("ConnCount = %d, want 100", s.ConnCount())
	}
	if s.BytesIn() != 1000 {
		t.Errorf("BytesIn = %d, want 1000", s.BytesIn())
	}
	if s.BytesOut() != 2000 {
		t.Errorf("BytesOut = %d, want 2000", s.BytesOut())
	}
}

func TestProxyStatsDecConn(t *testing.T) {
	var s ProxyStats
	s.IncConn()
	s.IncConn()
	s.DecConn()
	if s.ConnCount() != 1 {
		t.Errorf("ConnCount = %d, want 1", s.ConnCount())
	}
}

func TestProxyStatsSnapshot(t *testing.T) {
	var s ProxyStats
	s.IncConn()
	s.AddBytesIn(50)
	s.AddBytesOut(75)
	s.IncTotal()

	snap := s.Snapshot()
	if snap.ConnCount != 1 || snap.BytesIn != 50 || snap.BytesOut != 75 || snap.ConnTotal != 1 {
		t.Errorf("Snapshot = %+v, want {ConnCount:1 BytesIn:50 BytesOut:75 ConnTotal:1}", snap)
	}
}
