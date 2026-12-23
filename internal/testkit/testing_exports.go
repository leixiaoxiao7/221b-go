// Package testkit provides testing utilities and exports private APIs
// for external test packages.
//
// Only *_test.go files import this package, so these exports never reach
// the production binary.
package testkit

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/leixiaoxiao7/221b-go/internal/data/postgres"
	"github.com/leixiaoxiao7/221b-go/internal/data/repo"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

// Data exports
type ExportedData = data.Data
type ExportedConfig = data.Config

func NewTestData(cfg *data.Config, logger *slog.Logger) (*data.Data, func(), error) {
	return data.NewData(cfg, logger)
}

// Transaction exports
func NewTxManager(db *sql.DB) postgres.TxManager {
	return postgres.NewTxManager(db)
}

func ContextWithTx(ctx context.Context, tx *sql.Tx) context.Context {
	return data.ContextWithTx(ctx, tx)
}

func TxFromContext(ctx context.Context) *sql.Tx {
	return data.TxFromContext(ctx)
}

// RLS exports
func GetRLSContext(ctx context.Context, db postgres.Executor) (map[string]string, error) {
	return postgres.GetRLSContext(ctx, db)
}

func ClearRLSContext(ctx context.Context, tx *sql.Tx) error {
	return postgres.ClearRLSContext(ctx, tx)
}

// Repo exports
func NewCaseRepo(d *data.Data, tx postgres.TxManager) model.BusinessCaseRepo {
	return repo.NewCaseRepo(d, tx)
}

// Principal exports
func FromContext(ctx context.Context) (*principal.Principal, bool) {
	p, ok := principal.From(ctx)
	if !ok {
		return nil, false
	}
	return &p, true
}

func MustFromContext(ctx context.Context) *principal.Principal {
	p, ok := FromContext(ctx)
	if !ok {
		panic("principal not found in context")
	}
	return p
}
