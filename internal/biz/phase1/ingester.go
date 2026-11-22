package phase1

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/leixiaoxiao7/221b-go/internal/data/postgres"
	"github.com/redis/go-redis/v9"
)

const (
	alertIdempotencyTTL = 7 * 24 * time.Hour // 7 days
)

// Ingester implements AlertHandler for Phase 1 Kafka ingestion.
// It writes to PostgreSQL: cases, alerts, orders, audit_events, graph projection.
type Ingester struct {
	db        *data.Data
	tx        postgres.TxManager
	caseRepo  model.BusinessCaseRepo
	redis     *redis.Client
	graph     GraphProjector
	publisher Publisher
	idgen     model.IDGen
	clock     model.Clock
}

// GraphProjector projects alerts into graph_nodes and graph_edges after commit.
type GraphProjector interface {
	Project(ctx context.Context, tenantID, caseID string, alert model.Alert) error
}

// NewIngester creates the Phase 1 ingester.
func NewIngester(
	db *data.Data,
	tx postgres.TxManager,
	caseRepo model.BusinessCaseRepo,
	redis *redis.Client,
	graph GraphProjector,
	publisher Publisher,
	idgen model.IDGen,
	clock model.Clock,
) *Ingester {
	if idgen == nil {
		idgen = model.UUIDGen{}
	}
	if clock == nil {
		clock = model.SystemClock{}
	}
	return &Ingester{
		db:        db,
		tx:        tx,
		caseRepo:  caseRepo,
		redis:     redis,
		graph:     graph,
		publisher: publisher,
		idgen:     idgen,
		clock:     clock,
	}
}

// OpenOrAppend processes one alert: idempotency check (Redis), case creation/lookup,
// alert + orders + audit insert, then graph projection.
func (ing *Ingester) OpenOrAppend(ctx context.Context, a model.Alert) (model.CaseAck, error) {
	if err := validateAlert(a); err != nil {
		return model.CaseAck{}, err
	}

	// Redis idempotency check
	redisKey := data.AlertIdempotencyKey(a.TenantID, a.Source, a.AlertID)
	val, err := ing.redis.Get(ctx, redisKey).Result()
	if err == nil && val != "" {
		// Already processed
		var ack model.CaseAck
		if err := json.Unmarshal([]byte(val), &ack); err == nil {
			return ack, nil
		}
	} else if err != nil && err != redis.Nil {
		// Redis error; we'll proceed but log it
		// In production, you might want to fail fast here
	}

	var ack model.CaseAck
	now := ing.clock.Now().UTC()

	// PostgreSQL transaction
	err = ing.tx.InTx(ctx, func(txCtx context.Context) error {
		// Set RLS tenant context
		if err := postgres.SetTenant(txCtx, ing.db.GetExecutor(txCtx), a.TenantID); err != nil {
			return fmt.Errorf("set RLS tenant: %w", err)
		}

		// 1. Find or create case
		var c *model.BusinessCase
		existing, err := ing.caseRepo.FindByCaseKey(txCtx, a.TenantID, a.CaseKey)
		if err != nil && err != errs.ErrCaseNotFound {
			return fmt.Errorf("find case by key: %w", err)
		}

		created := false
		if existing == nil || (existing.State != "pending" && existing.State != "running" && existing.State != "waiting_human") {
			// No open case, create one
			c = &model.BusinessCase{
				CaseID:    ing.idgen.New("case"),
				TenantID:  a.TenantID,
				CaseKey:   a.CaseKey,
				State:     "pending",
				Priority:  50,
				CreatedAt: now,
				UpdatedAt: now,
				Version:   0,
			}
			if err := ing.caseRepo.Create(txCtx, c); err != nil {
				return fmt.Errorf("create case: %w", err)
			}
			created = true
		} else {
			// Append to existing open case
			c = existing
		}

		// 2. Check alert already exists (primary key uniqueness, fallback to Redis)
		if err := ing.insertAlert(txCtx, a, c.CaseID, now); err != nil {
			return fmt.Errorf("insert alert: %w", err)
		}

		// 3. Insert orders from alert transactions
		if err := ing.insertOrders(txCtx, a, c.CaseID, now); err != nil {
			return fmt.Errorf("insert orders: %w", err)
		}

		// 4. Insert audit event
		if err := ing.insertAuditEvent(txCtx, a.TenantID, c.CaseID, "ingest_alert", now); err != nil {
			return fmt.Errorf("insert audit: %w", err)
		}

		outcome := "appended"
		if created {
			outcome = "created"
		}
		ack = model.CaseAck{CaseID: c.CaseID, Outcome: outcome}

		return nil
	})

	if err != nil {
		return model.CaseAck{}, err
	}

	// 5. Graph projection (idempotent, outside transaction)
	if ing.graph != nil {
		if err := ing.graph.Project(ctx, a.TenantID, ack.CaseID, a); err != nil {
			// Projection failure should allow retry
			return ack, fmt.Errorf("graph projection failed: %w", err)
		}
	}

	// 6. Record in Redis after successful projection
	ackJSON, _ := json.Marshal(ack)
	_ = ing.redis.Set(ctx, redisKey, ackJSON, alertIdempotencyTTL).Err()

	// 7. Publish to RabbitMQ only when outcome is "created"
	if ack.Outcome == "created" && ing.publisher != nil {
		msg := InvestigationMessage{
			CaseID:    ack.CaseID,
			TenantID:  a.TenantID,
			TriggerAt: now,
		}
		// Best effort: publish failures only log, don't fail the ingestion
		if err := ing.publisher.Publish(ctx, msg); err != nil {
			// Log error but continue - we don't want to fail the ingestion
			// In production, consider logging with structured logger
			_ = err // Silently ignore for now
		}
	}

	return ack, nil
}

func (ing *Ingester) insertAlert(ctx context.Context, a model.Alert, caseID string, now time.Time) error {
	rawJSON, err := json.Marshal(a)
	if err != nil {
		return fmt.Errorf("marshal alert raw: %w", err)
	}

	severity := ""
	if len(a.Subjects) > 0 {
		severity = "medium" // default
	}

	query := `
		INSERT INTO alerts (alert_id, tenant_id, source, severity, occurred_at, received_at, case_id, raw, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (alert_id) DO NOTHING
	`
	_, err = ing.db.GetExecutor(ctx).ExecContext(ctx, query,
		a.AlertID, a.TenantID, a.Source, severity, a.OccurredAt, now, caseID, rawJSON, now)
	if err != nil {
		return err
	}
	return nil
}

func (ing *Ingester) insertOrders(ctx context.Context, a model.Alert, caseID string, now time.Time) error {
	for _, txn := range a.Txns {
		orderID := ing.idgen.New("order")
		direction := "debit"
		account := txn.From
		counterparty := txn.To

		if txn.From == "" && txn.To != "" {
			direction = "credit"
			account = txn.To
			counterparty = txn.From
		}

		if account == "" {
			// Skip if no account
			continue
		}

		// Convert AmountMinor (int64 cents) to decimal
		amount := float64(txn.AmountMinor) / 100.0

		rawJSON, _ := json.Marshal(txn)

		query := `
			INSERT INTO orders (order_id, case_id, tenant_id, account_no, counterparty_no, amount, currency, direction, booked_at, data_source, raw, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			ON CONFLICT (order_id) DO NOTHING
		`
		_, err := ing.db.GetExecutor(ctx).ExecContext(ctx, query,
			orderID, caseID, a.TenantID, account, sql.NullString{String: counterparty, Valid: counterparty != ""},
			amount, txn.Currency, direction, txn.BookedAt, "alert_embedded", rawJSON, now)
		if err != nil {
			return err
		}
	}
	return nil
}

func (ing *Ingester) insertAuditEvent(ctx context.Context, tenantID, caseID, action string, now time.Time) error {
	query := `
		INSERT INTO audit_events (tenant_id, case_id, operator_kind, action, result, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`
	_, err := ing.db.GetExecutor(ctx).ExecContext(ctx, query,
		tenantID, sql.NullString{String: caseID, Valid: true}, "system", action, "success", now)
	return err
}

func validateAlert(a model.Alert) error {
	if a.AlertID == "" {
		return errs.NewInvalidAlert("alert_id required")
	}
	if a.TenantID == "" {
		return errs.NewInvalidAlert("tenant_id required")
	}
	if a.Source == "" {
		return errs.NewInvalidAlert("source required")
	}
	if a.CaseKey == "" {
		return errs.NewInvalidAlert("case_key required")
	}
	validSources := map[string]bool{
		"core": true, "screening": true, "kyc": true, "case_system": true, "payment_message": true,
	}
	if !validSources[a.Source] {
		return errs.NewInvalidAlert(fmt.Sprintf("invalid source: %s", a.Source))
	}
	return nil
}
