package casefeed

import (
	"sync"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
)

const memoryHubBuffer = 256

type memorySubscription struct {
	ch chan model.Event
}

// MemoryHub fans out ephemeral agent events to SSE watchers (in-process).
type MemoryHub struct {
	mu      sync.Mutex
	subs    map[string][]*memorySubscription
	dropped int64
}

// NewMemoryHub returns an empty in-process event hub.
func NewMemoryHub() *MemoryHub {
	return &MemoryHub{subs: map[string][]*memorySubscription{}}
}

func memoryHubKey(tenant, caseID string) string { return tenant + "\x00" + caseID }

// Subscribe implements Hub.
func (h *MemoryHub) Subscribe(tenant, caseID string) (<-chan model.Event, func()) {
	sub := &memorySubscription{ch: make(chan model.Event, memoryHubBuffer)}
	key := memoryHubKey(tenant, caseID)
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

// Publish implements Hub.
func (h *MemoryHub) Publish(ev model.Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, sub := range h.subs[memoryHubKey(ev.TenantID, ev.CaseID)] {
		select {
		case sub.ch <- ev:
		default:
			h.dropped++
		}
	}
}