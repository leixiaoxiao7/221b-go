package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

// TxManager runs a function inside a database transaction.
type TxManager interface {
	InTx(ctx context.Context, fn func(context.Context) error) error
}

type pgTxManager struct {
	db *sql.DB
}

// NewTxManager creates a PostgreSQL transaction manager.
func NewTxManager(db *sql.DB) TxManager {
	return &pgTxManager{db: db}
}

// InTx begins a transaction, sets RLS from the principal, and commits.
// The transaction is stored with data.ContextWithTx so repositories share it.
func (m *pgTxManager) InTx(ctx context.Context, fn func(context.Context) error) error {
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}

	if prin, err := principal.FromContext(ctx); err == nil && prin != nil {
		if err := setRLSContext(ctx, tx, prin); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("failed to set RLS context: %w", err)
		}
	}

	txCtx := data.ContextWithTx(ctx, tx)
	if err := fn(txCtx); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			return fmt.Errorf("transaction error: %v, rollback error: %w", err, rbErr)
		}
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}
	return nil
}
