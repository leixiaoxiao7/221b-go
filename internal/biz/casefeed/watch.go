package casefeed

import (
	"context"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/pkg/authz"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
)

// WatchConfig holds timing parameters for WatchCase.
type WatchConfig struct {
	Heartbeat   time.Duration // How often to send heartbeat events
	MaxLifetime time.Duration // Maximum duration before closing the stream
}

// Watcher implements the WatchCase streaming logic per §6 M3.
type Watcher struct {
	events EventStore
	hub    Hub
	cfg    WatchConfig
}

// NewWatcher creates a watcher with the given configuration.
func NewWatcher(events EventStore, hub Hub, cfg WatchConfig) *Watcher {
	return &Watcher{events: events, hub: hub, cfg: cfg}
}

// EventCallback is called for each event to send. Return error to stop watching.
type EventCallback func(ev model.Event) error

// Watch implements the frozen algorithm:
// ① Subscribe to hub
// ② ListAfter(after_seq) for history replay, track lastSeq
// ③ Loop: process realtime events, skip Seq <= lastSeq, send ephemeral immediately
// ④ Send heartbeat every heartbeat interval
// ⑤ Exit after max_lifetime or send failure
func (w *Watcher) Watch(ctx context.Context, tenant, caseID string, afterSeq int64, onEvent EventCallback) error {
	// Authorize before subscribing
	c := &model.Case{ID: caseID, TenantID: tenant}
	if err := authz.CanReadCase(ctx, c); err != nil {
		return err
	}

	// ① Subscribe to hub
	ch, cancel := w.hub.Subscribe(tenant, caseID)
	defer cancel()

	// ② ListAfter for history replay
	history, err := w.events.ListAfter(ctx, tenant, caseID, afterSeq, 0)
	if err != nil {
		return err
	}

	lastSeq := afterSeq
	for _, ev := range history {
		if err := onEvent(ev); err != nil {
			return err
		}
		if ev.Seq > lastSeq {
			lastSeq = ev.Seq
		}
	}

	// ③④⑤ Loop: realtime events, heartbeats, and lifetime limit
	heartbeatTicker := time.NewTicker(w.cfg.Heartbeat)
	defer heartbeatTicker.Stop()

	lifetimeTimer := time.NewTimer(w.cfg.MaxLifetime)
	defer lifetimeTimer.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()

		case <-lifetimeTimer.C:
			// Max lifetime reached
			return nil

		case <-heartbeatTicker.C:
			// Send heartbeat (ephemeral event with Seq=0)
			hb := model.Event{
				Seq:       0,
				TenantID:  tenant,
				CaseID:    caseID,
				Type:      "heartbeat",
				Ephemeral: true,
				At:        time.Now().UTC(),
			}
			if err := onEvent(hb); err != nil {
				return err
			}

		case ev := <-ch:
			// Dedup logic: skip non-ephemeral events with Seq <= lastSeq
			if !ev.Ephemeral && ev.Seq <= lastSeq {
				continue
			}

			// Send the event
			if err := onEvent(ev); err != nil {
				return err
			}

			// Update lastSeq for persistent events
			if !ev.Ephemeral && ev.Seq > lastSeq {
				lastSeq = ev.Seq
			}
		}
	}
}
