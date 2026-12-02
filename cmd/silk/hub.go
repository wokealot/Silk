package main

import (
	"encoding/json"
	"fmt"
	"sync"
)

type hub struct {
	mu   sync.Mutex
	subs map[chan []byte]bool
}

func newHub() *hub {
	return &hub{subs: map[chan []byte]bool{}}
}

func (h *hub) subscribe() chan []byte {
	c := make(chan []byte, 512)
	h.mu.Lock()
	h.subs[c] = true
	h.mu.Unlock()
	return c
}

func (h *hub) unsubscribe(c chan []byte) {
	h.mu.Lock()
	if h.subs[c] {
		delete(h.subs, c)
		close(c)
	}
	h.mu.Unlock()
}

func (h *hub) publish(event string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	msg := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", event, b))
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.subs {
		select {
		case c <- msg:
		default:
		}
	}
}
