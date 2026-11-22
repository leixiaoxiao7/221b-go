// Package neo4j is the optional read-only graph source for GetGraph.
// When enabled the server serves case graphs from Neo4j; the PostgreSQL
// graph tables remain the source of record and the fallback.
package neo4j

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/neo4j/neo4j-go-driver/v5/neo4j"
	"github.com/neo4j/neo4j-go-driver/v5/neo4j/config"
)

// Config holds the Neo4j connection settings.
type Config struct {
	URI      string
	Username string
	Password string
}

// ConfigFromEnv reads the Neo4j settings; defaults match deploy/docker-compose.yaml.
func ConfigFromEnv() Config {
	return Config{
		URI:      env("B221_NEO4J_URI", "neo4j://localhost:7687"),
		Username: env("B221_NEO4J_USERNAME", "neo4j"),
		Password: env("B221_NEO4J_PASSWORD", "dev-password"),
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// Client is a read-only Neo4j connection.
type Client struct {
	driver neo4j.DriverWithContext
}

// NewClient connects to Neo4j and verifies the connection. It returns nil
// (so GetGraph falls back to PostgreSQL) when the caller opts out via
// B221_NEO4J_ENABLED=0 or the database is unreachable at startup.
func NewClient(cfg Config, logger *slog.Logger) *Client {
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(os.Stdout, nil))
	}
	if env("B221_NEO4J_ENABLED", "") == "0" {
		logger.Info("neo4j graph source disabled via B221_NEO4J_ENABLED=0")
		return nil
	}
	drv, err := neo4j.NewDriverWithContext(cfg.URI, neo4j.BasicAuth(cfg.Username, cfg.Password, ""),
		func(c *config.Config) {
			c.ConnectionAcquisitionTimeout = 3 * time.Second
		})
	if err != nil {
		logger.Warn("neo4j driver init failed; GetGraph falls back to PostgreSQL", "err", err.Error())
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := drv.VerifyConnectivity(ctx); err != nil {
		logger.Warn("neo4j unreachable; GetGraph falls back to PostgreSQL", "err", err.Error())
		_ = drv.Close(context.Background())
		return nil
	}
	logger.Info("neo4j graph source enabled", "uri", cfg.URI)
	return &Client{driver: drv}
}

// Close releases the driver.
func (c *Client) Close() {
	if c == nil {
		return
	}
	_ = c.driver.Close(context.Background())
}
