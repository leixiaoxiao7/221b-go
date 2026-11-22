package data_test

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/leixiaoxiao7/221b-go/internal/testkit"
)

func TestMain(m *testing.M) {
	cfg := data.ConfigFromEnv().AdminConfig()
	db, err := sql.Open("postgres", cfg.ConnStr())
	if err != nil {
		os.Exit(0)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	err = db.PingContext(ctx)
	cancel()
	db.Close()
	if err != nil {
		if os.Getenv("B221_PG_TESTS") == "1" {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestNewDataAndExecutor(t *testing.T) {
	cfg := data.ConfigFromEnv()
	if err := data.EnsureAppRole(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	if err := data.EnsureAppRole(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	app := cfg.AppConfig()
	d, cleanup, err := testkit.NewTestData(&app, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if d.DB() == nil {
		t.Fatal("nil db")
	}
	if _, ok := d.GetExecutor(context.Background()).(*sql.DB); !ok {
		t.Fatalf("executor = %T, want *sql.DB", d.GetExecutor(context.Background()))
	}

	tx, err := d.DB().Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	ctx := testkit.ContextWithTx(context.Background(), tx)
	if testkit.TxFromContext(ctx) != tx {
		t.Fatal("tx not stored")
	}
	if d.GetExecutor(ctx) != tx {
		t.Fatal("executor did not return the transaction")
	}
}

func TestNewDataPingFails(t *testing.T) {
	cfg := data.ConfigFromEnv().AppConfig()
	cfg.Port = 1
	cfg.Host = "127.0.0.1"
	_, _, err := testkit.NewTestData(&cfg, nil)
	if err == nil {
		t.Fatal("expected ping failure")
	}
}
