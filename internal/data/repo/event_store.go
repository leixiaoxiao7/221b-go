package repo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/leixiaoxiao7/221b-go/internal/biz/casefeed"
	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/leixiaoxiao7/221b-go/internal/data/postgres"
)

// eventStore implements casefeed.EventStore with PostgreSQL storage.
type eventStore struct {
	d  *data.Data
	tx postgres.TxManager
}

// NewEventStore creates an event store.
func NewEventStore(d *data.Data, tx postgres.TxManager) casefeed.EventStore {
	return &eventStore{d: d, tx: tx}
}

func (s *eventStore) inTx(ctx context.Context, fn func(context.Context) error) error {
	if data.TxFromContext(ctx) != nil {
		return fn(ctx)
	}
	return s.tx.InTx(ctx, fn)
}

// Append appends an event to the case timeline.
// This must be called within a transaction.
func (s *eventStore) Append(ctx context.Context, ev *model.Event) error {
	if ev == nil || ev.CaseID == "" || ev.TenantID == "" || ev.Type == "" {
		return errs.InvalidArgument("event")
	}

	// Get next sequence number for this case
	var nextSeq int64
	err := s.d.GetExecutor(ctx).QueryRowContext(ctx,
		`SELECT COALESCE(MAX(event_id), 0) + 1 FROM audit_events WHERE tenant_id = $1 AND case_id = $2`,
		ev.TenantID, ev.CaseID).Scan(&nextSeq)
	if err != nil {
		return fmt.Errorf("get next seq: %w", err)
	}

	ev.Seq = nextSeq

	// Get previous hash if exists
	var prevHash []byte
	err = s.d.GetExecutor(ctx).QueryRowContext(ctx,
		`SELECT metadata->>'hash' FROM audit_events
		 WHERE tenant_id = $1 AND case_id = $2
		 ORDER BY event_id DESC LIMIT 1`,
		ev.TenantID, ev.CaseID).Scan(&prevHash)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("get prev hash: %w", err)
	}
	ev.PrevHash = prevHash

	// Compute hash
	sum, err := casefeed.ComputeHash(ev)
	if err != nil {
		return fmt.Errorf("compute hash: %w", err)
	}
	ev.Hash = sum

	// Prepare metadata with hash
	metadata := map[string]any{
		"hash":      ev.Hash,
		"prev_hash": ev.PrevHash,
		"ephemeral": ev.Ephemeral,
	}
	if ev.Payload != nil {
		for k, v := range ev.Payload {
			metadata[k] = v
		}
	}

	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("marshal metadata: %w", err)
	}

	// Insert event
	query := `
		INSERT INTO audit_events (
			event_id, tenant_id, case_id, operator_kind, operator_id,
			action, result, metadata, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9)
	`
	_, err = s.d.GetExecutor(ctx).ExecContext(ctx, query,
		nextSeq, ev.TenantID, ev.CaseID, ev.ActorAct, ev.ActorSub,
		ev.Type, "success", metadataJSON, ev.At,
	)
	if err != nil {
		return fmt.Errorf("insert event: %w", err)
	}

	return nil
}

// ListAfter returns events with Seq greater than afterSeq.
func (s *eventStore) ListAfter(ctx context.Context, tenant, caseID string, afterSeq int64, limit int) ([]model.Event, error) {
	var events []model.Event

	err := s.inTx(ctx, func(ctx context.Context) error {
		query := `
			SELECT id, tenant_id, case_id, operator_kind, action, after_state, created_at
			FROM audit_events
			WHERE tenant_id = $1 AND case_id = $2 AND id > $3
			ORDER BY id
		`
		args := []any{tenant, caseID, afterSeq}

		if limit > 0 {
			query += " LIMIT $4"
			args = append(args, limit)
		}

		rows, err := s.d.GetExecutor(ctx).QueryContext(ctx, query, args...)
		if err != nil {
			return fmt.Errorf("list events: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var ev model.Event
			var caseIDCol sql.NullString
			var afterState []byte
			err := rows.Scan(
				&ev.Seq, &ev.TenantID, &caseIDCol, &ev.ActorAct,
				&ev.Type, &afterState, &ev.At,
			)
			if err != nil {
				return fmt.Errorf("scan event: %w", err)
			}
			ev.CaseID = caseIDCol.String
			if len(afterState) > 0 && string(afterState) != "null" {
				var payload map[string]any
				if err := json.Unmarshal(afterState, &payload); err != nil {
					ev.Payload = map[string]any{"after_state": string(afterState)}
				} else {
					ev.Payload = payload
				}
			}

			events = append(events, ev)
		}

		return rows.Err()
	})

	return events, err
}

// ListAll returns every event for the case.
func (s *eventStore) ListAll(ctx context.Context, tenant, caseID string) ([]model.Event, error) {
	return s.ListAfter(ctx, tenant, caseID, 0, 0)
}
