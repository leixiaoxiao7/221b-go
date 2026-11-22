package data

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"time"

	_ "github.com/lib/pq"
)

// Config holds database configuration.
type Config struct {
	Host            string
	Port            int
	Database        string
	Username        string
	Password        string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
	AdminUsername   string
	AdminPassword   string
	AppUsername     string
	AppPassword     string
}

// Data holds shared database connection and other data layer dependencies
type Data struct {
	db  *sql.DB
	log *slog.Logger
}

// NewData initializes the data layer with database connection
func NewData(cfg *Config, logger *slog.Logger) (*Data, func(), error) {
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(os.Stdout, nil))
	}
	if cfg.MaxOpenConns <= 0 {
		cfg.MaxOpenConns = 50
	}

	connStr := cfg.connStr()

	// Open database connection
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Configure connection pool
	db.SetMaxOpenConns(cfg.MaxOpenConns)
	if cfg.MaxIdleConns > 0 {
		db.SetMaxIdleConns(cfg.MaxIdleConns)
	}
	if cfg.ConnMaxLifetime > 0 {
		db.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	}

	// Verify connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, nil, fmt.Errorf("failed to ping database: %w", err)
	}

	logger.Info("database connection established")

	data := &Data{
		db:  db,
		log: logger,
	}

	cleanup := func() {
		logger.Info("closing database connection")
		if err := db.Close(); err != nil {
			logger.Error("failed to close database", "err", err)
		}
	}

	return data, cleanup, nil
}

// DB returns the underlying database connection
func (d *Data) DB() *sql.DB {
	return d.db
}

// GetExecutor returns either a transaction from context or the regular DB connection
func (d *Data) GetExecutor(ctx context.Context) Executor {
	if tx := TxFromContext(ctx); tx != nil {
		return tx
	}
	return d.db
}

// Executor interface abstracts both *sql.DB and *sql.Tx
type Executor interface {
	ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row
}

// Transaction context key
type txKey struct{}

// TxFromContext extracts transaction from context if present
func TxFromContext(ctx context.Context) *sql.Tx {
	tx, _ := ctx.Value(txKey{}).(*sql.Tx)
	return tx
}

// ContextWithTx injects transaction into context
func ContextWithTx(ctx context.Context, tx *sql.Tx) context.Context {
	return context.WithValue(ctx, txKey{}, tx)
}
