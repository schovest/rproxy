package ui

import (
	"encoding/json"
	"sync"

	"rproxy/internal/logger"
)

const (
	EventRulesChanged = "rules:changed"
	EventStatsUpdate  = "stats:update"
	EventLogEntry     = "log:entry"
)

// EventHub fans events out to connected WebSocket clients. Subscribers get a
// buffered channel; a slow client is dropped rather than blocking the hub.
type EventHub struct {
	mu   sync.Mutex
	subs map[chan []byte]struct{}
}

func NewEventHub() *EventHub {
	return &EventHub{subs: make(map[chan []byte]struct{})}
}

// Subscribe returns a channel of pre-encoded {event,data} frames.
func (h *EventHub) Subscribe() chan []byte {
	ch := make(chan []byte, 64)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

func (h *EventHub) Unsubscribe(ch chan []byte) {
	h.mu.Lock()
	delete(h.subs, ch)
	h.mu.Unlock()
}

// Broadcast sends an event to every subscriber, dropping it for clients whose
// buffer is full so one stalled browser tab cannot stall the daemon.
func (h *EventHub) Broadcast(event string, data interface{}) {
	payload, err := json.Marshal(map[string]interface{}{
		"event": event,
		"data":  data,
	})
	if err != nil {
		logger.SysWarnf("marshal event %s: %v", event, err)
		return
	}
	h.mu.Lock()
	subs := make([]chan []byte, 0, len(h.subs))
	for ch := range h.subs {
		subs = append(subs, ch)
	}
	h.mu.Unlock()

	for _, ch := range subs {
		select {
		case ch <- payload:
		default:
		}
	}
}
