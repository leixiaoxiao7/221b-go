package memory

import (
	"sync"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
)

const hubBuffer = 256

type subscription struct {
	ch chan model.Event
}

// Hub fans events out after a transaction commits.
type Hub struct {
	mu      sync.Mutex
	subs    map[string][]*subscription
	dropped int64
}

// NewHub returns an empty hub.
func NewHub() *Hub {
	return &Hub{subs: map[string][]*subscription{}}
}

func hubKey(tenant, caseID string) string { return tenant + "\x00" + caseID }

// Subscribe returns a buffered channel and a cancel function.
// A full buffer drops the event and increments the drop counter.
func (h *Hub) Subscribe(tenant, caseID string) (<-chan model.Event, func()) {
	sub := &subscription{ch: make(chan model.Event, hubBuffer)}
	key := hubKey(tenant, caseID)
	h.mu.Lock()
	h.subs[key] = append(h.subs[key], sub)
	h.mu.Unlock()
	var once sync.Once
	cancel := func() {
		once.Do(func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			list := h.subs[key]
			for i, cur := range list {
				if cur == sub {
					h.subs[key] = append(list[:i], list[i+1:]...)
					break
				}
			}
		})
	}
	return sub.ch, cancel
}

// Publish sends ev to current subscribers.
func (h *Hub) Publish(ev model.Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, sub := range h.subs[hubKey(ev.TenantID, ev.CaseID)] {
		select {
		case sub.ch <- ev:
		default:
			h.dropped++
		}
	}
}

// Dropped returns how many events were discarded because a subscriber was full.
func (h *Hub) Dropped() int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.dropped
}
