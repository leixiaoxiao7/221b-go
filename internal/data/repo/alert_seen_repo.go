package repo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/biz/adler"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/redis/go-redis/v9"
)

// alertSeenRepo implements adler.AlertSeenRepo using Redis for hot cache
// and PostgreSQL for persistent storage.
type alertSeenRepo struct {
	d     *data.Data
	redis *redis.Client
}

// NewAlertSeenRepo creates an alert idempotency repository.
func NewAlertSeenRepo(d *data.Data, redis *redis.Client) adler.AlertSeenRepo {
	return &alertSeenRepo{
		d:     d,
		redis: redis,
	}
}

// Get retrieves the case acknowledgment for a given alert.
// It checks Redis first (hot cache), then falls back to PostgreSQL.
func (r *alertSeenRepo) Get(ctx context.Context, tenant, source, alertID string) (model.CaseAck, bool, error) {
	// Try Redis first
	key := redisKeyForAlert(tenant, source, alertID)
	val, err := r.redis.Get(ctx, key).Result()
	if err == nil {
		var ack model.CaseAck
		if err := json.Unmarshal([]byte(val), &ack); err == nil {
			return ack, true, nil
		}
	}

	// Fall back to PostgreSQL
	query := `
		SELECT case_id, acked_at
		FROM alert_idempotency
		WHERE tenant_id = $1 AND source = $2 AND alert_id = $3
	`
	var ack model.CaseAck
	var ackedAt time.Time

	err = r.d.DB().QueryRowContext(ctx, query, tenant, source, alertID).Scan(&ack.CaseID, &ackedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.CaseAck{}, false, nil
		}
		return model.CaseAck{}, false, err
	}

	ack.At = ackedAt

	// Warm Redis cache
	if data, err := json.Marshal(ack); err == nil {
		_ = r.redis.Set(ctx, key, data, 24*time.Hour).Err()
	}

	return ack, true, nil
}

// Put stores the case acknowledgment for an alert.
// It writes to PostgreSQL first, then updates Redis cache.
func (r *alertSeenRepo) Put(ctx context.Context, tenant, source, alertID string, ack model.CaseAck) error {
	// Write to PostgreSQL
	query := `
		INSERT INTO alert_idempotency (tenant_id, source, alert_id, case_id, acked_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (tenant_id, source, alert_id) DO NOTHING
	`
	_, err := r.d.DB().ExecContext(ctx, query, tenant, source, alertID, ack.CaseID, ack.At)
	if err != nil {
		return err
	}

	// Update Redis cache
	key := redisKeyForAlert(tenant, source, alertID)
	if data, err := json.Marshal(ack); err == nil {
		_ = r.redis.Set(ctx, key, data, 24*time.Hour).Err()
	}

	return nil
}

func redisKeyForAlert(tenant, source, alertID string) string {
	return "alert_seen:" + tenant + ":" + source + ":" + alertID
}
