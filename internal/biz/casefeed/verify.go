package casefeed

import (
	"bytes"
	"context"
)

// AuditVerifier checks the integrity of the event hash chain.
type AuditVerifier struct {
	events EventStore
}

// NewAuditVerifier returns a verifier that uses the given event store.
func NewAuditVerifier(events EventStore) *AuditVerifier {
	return &AuditVerifier{events: events}
}

// Verify recomputes the hash chain for a case and checks for tampering.
// Returns (ok, eventCount, brokenAtSeq, error).
// If ok=true, the chain is valid. If ok=false, brokenAtSeq indicates the first broken event.
func (v *AuditVerifier) Verify(ctx context.Context, tenant, caseID string) (ok bool, eventCount int64, brokenAtSeq int64, err error) {
	events, err := v.events.ListAll(ctx, tenant, caseID)
	if err != nil {
		return false, 0, 0, err
	}

	eventCount = int64(len(events))
	if eventCount == 0 {
		return true, 0, 0, nil
	}

	// Verify each event's hash
	for i := range events {
		ev := &events[i]

		// Recompute hash
		computed, err := ComputeHash(ev)
		if err != nil {
			return false, eventCount, 0, err
		}

		// Compare with stored hash
		if !bytes.Equal(computed, ev.Hash) {
			return false, eventCount, ev.Seq, nil
		}

		// Verify prevHash chain (except for first event)
		if i > 0 {
			if !bytes.Equal(ev.PrevHash, events[i-1].Hash) {
				return false, eventCount, ev.Seq, nil
			}
		} else {
			// First event should have nil prevHash
			if len(ev.PrevHash) != 0 {
				return false, eventCount, ev.Seq, nil
			}
		}
	}

	return true, eventCount, 0, nil
}
