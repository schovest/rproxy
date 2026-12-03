package proxy

import (
	"io"
	"sync/atomic"
)

type ProxyStatsSnapshot struct {
	ConnCount int64 `json:"conn_count"`
	BytesIn   int64 `json:"bytes_in"`
	BytesOut  int64 `json:"bytes_out"`
	ConnTotal int64 `json:"conn_total"`
}

type ProxyStats struct {
	connCount atomic.Int64
	bytesIn   atomic.Int64
	bytesOut  atomic.Int64
	connTotal atomic.Int64
}

func (s *ProxyStats) ConnCount() int64 { return s.connCount.Load() }
func (s *ProxyStats) BytesIn() int64   { return s.bytesIn.Load() }
func (s *ProxyStats) BytesOut() int64  { return s.bytesOut.Load() }
func (s *ProxyStats) ConnTotal() int64 { return s.connTotal.Load() }

func (s *ProxyStats) IncConn()            { s.connCount.Add(1) }
func (s *ProxyStats) DecConn()            { s.connCount.Add(-1) }
func (s *ProxyStats) IncTotal()           { s.connTotal.Add(1) }
func (s *ProxyStats) AddBytesIn(n int64)  { s.bytesIn.Add(n) }
func (s *ProxyStats) AddBytesOut(n int64) { s.bytesOut.Add(n) }

func (s *ProxyStats) Snapshot() ProxyStatsSnapshot {
	return ProxyStatsSnapshot{
		ConnCount: s.ConnCount(),
		BytesIn:   s.BytesIn(),
		BytesOut:  s.BytesOut(),
		ConnTotal: s.ConnTotal(),
	}
}

func copyCount(dst io.Writer, src io.Reader, s *ProxyStats, direction string) (int64, error) {
	buf := make([]byte, 32*1024)
	var total int64
	for {
		n, readErr := src.Read(buf)
		if n > 0 {
			written, writeErr := dst.Write(buf[:n])
			total += int64(written)
			if direction == "in" {
				s.AddBytesIn(int64(written))
			} else {
				s.AddBytesOut(int64(written))
			}
			if writeErr != nil {
				return total, writeErr
			}
		}
		if readErr != nil {
			return total, readErr
		}
	}
}
