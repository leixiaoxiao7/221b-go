package data

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// ConfigFromEnv reads the business database settings.
// Defaults match the running demo container b221-postgres (database 221b),
// not the unused 221b_business name from the migration guide.
func ConfigFromEnv() *Config {
	cfg := &Config{
		Host:            env("B221_PG_HOST", "localhost"),
		Port:            envInt("B221_PG_PORT", 5432),
		Database:        env("B221_PG_DATABASE", "221b"),
		Username:        env("B221_PG_USER", "b221_app"),
		Password:        env("B221_PG_PASSWORD", "dev-password"),
		MaxOpenConns:    envInt("B221_PG_MAX_OPEN_CONNS", 50),
		MaxIdleConns:    envInt("B221_PG_MAX_IDLE_CONNS", 10),
		ConnMaxLifetime: time.Duration(envInt("B221_PG_CONN_MAX_LIFETIME_SEC", 3600)) * time.Second,
		AdminUsername:   env("B221_PG_ADMIN_USER", "b221"),
		AdminPassword:   env("B221_PG_ADMIN_PASSWORD", "dev-password"),
		AppUsername:     env("B221_PG_APP_USER", "b221_app"),
		AppPassword:     env("B221_PG_APP_PASSWORD", "dev-password"),
	}
	return cfg
}

// AdminConfig is the superuser connection used only to create the app role.
func (c *Config) AdminConfig() Config {
	out := *c
	out.Username = c.AdminUsername
	out.Password = c.AdminPassword
	return out
}

// AppConfig is the non-superuser connection. RLS applies to this role.
func (c *Config) AppConfig() Config {
	out := *c
	out.Username = c.AppUsername
	out.Password = c.AppPassword
	return out
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

// EnsureAppRole creates the login used by the process.
// The container superuser b221 bypasses row level security, so the server
// must connect as a role that does not.
func EnsureAppRole(ctx context.Context, cfg *Config) error {
	admin := cfg.AdminConfig()
	db, err := sql.Open("postgres", admin.connStr())
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return err
	}

	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)`, cfg.AppUsername).Scan(&exists); err != nil {
		return fmt.Errorf("lookup app role: %w", err)
	}
	if !exists {
		// Role names and passwords cannot be bound as parameters in CREATE ROLE.
		stmt := fmt.Sprintf(
			`CREATE ROLE %s LOGIN PASSWORD %s NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE`,
			quoteIdent(cfg.AppUsername), quoteLiteral(cfg.AppPassword),
		)
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("create app role: %w", err)
		}
	}
	alter := fmt.Sprintf(
		`ALTER ROLE %s WITH LOGIN PASSWORD %s NOSUPERUSER NOBYPASSRLS`,
		quoteIdent(cfg.AppUsername), quoteLiteral(cfg.AppPassword),
	)
	if _, err := db.ExecContext(ctx, alter); err != nil {
		return fmt.Errorf("alter app role: %w", err)
	}
	grants := []string{
		fmt.Sprintf(`GRANT CONNECT ON DATABASE %s TO %s`, quoteIdent(cfg.Database), quoteIdent(cfg.AppUsername)),
		fmt.Sprintf(`GRANT USAGE ON SCHEMA public TO %s`, quoteIdent(cfg.AppUsername)),
		fmt.Sprintf(`GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO %s`, quoteIdent(cfg.AppUsername)),
		fmt.Sprintf(`GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO %s`, quoteIdent(cfg.AppUsername)),
	}
	for _, stmt := range grants {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("grant app role: %w", err)
		}
	}
	return nil
}

func (c Config) connStr() string {
	return fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=disable",
		c.Host, c.Port, c.Username, c.Password, c.Database,
	)
}

func quoteIdent(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

func quoteLiteral(s string) string {
	return `'` + strings.ReplaceAll(s, `'`, `''`) + `'`
}
