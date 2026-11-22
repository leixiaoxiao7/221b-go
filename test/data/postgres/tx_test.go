package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
	"github.com/leixiaoxiao7/221b-go/internal/testkit"
)

func TestMain(m *testing.M) {
	cfg := data.ConfigFromEnv().AdminConfig()
	dsn := "host=" + cfg.Host + " port=5432 user=" + cfg.Username + " password=" + cfg.Password + " dbname=" + cfg.Database + " sslmode=disable"
	db, err := sql.Open("postgres", dsn)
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

func TestInTxSetsRLSAndRollsBack(t *testing.T) {
	cfg := data.ConfigFromEnv()
	if err := data.EnsureAppRole(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	app := cfg.AppConfig()
	d, cleanup, err := data.NewData(&app, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()

	txm := testkit.NewTxManager(d.DB())
	p := &principal.Principal{Sub: "alice", TenantID: "bank-hk-01", Act: "agent-sim"}
	ctx := p.IntoContext(context.Background())

	err = txm.InTx(ctx, func(txCtx context.Context) error {
		got, err := testkit.GetRLSContext(txCtx, testkit.TxFromContext(txCtx))
		if err != nil {
			return err
		}
		if got["tenant_id"] != "bank-hk-01" {
			t.Errorf("tenant_id = %q", got["tenant_id"])
		}
		if got["user_id"] != "alice" {
			t.Errorf("user_id = %q", got["user_id"])
		}
		if got["operator_kind"] != "agent" {
			t.Errorf("operator_kind = %q", got["operator_kind"])
		}
		if err := testkit.ClearRLSContext(txCtx, testkit.TxFromContext(txCtx)); err != nil {
			return err
		}
		return errors.New("rollback")
	})
	if err == nil || err.Error() != "rollback" {
		t.Fatalf("InTx err = %v", err)
	}

	err = txm.InTx(context.Background(), func(context.Context) error { return nil })
	if err != nil {
		t.Fatal(err)
	}

	sys := &principal.Principal{Sub: "system", Tenant: "bank-hk-01"}
	err = txm.InTx(sys.IntoContext(context.Background()), func(txCtx context.Context) error {
		got, err := testkit.GetRLSContext(txCtx, testkit.TxFromContext(txCtx))
		if err != nil {
			return err
		}
		if got["operator_kind"] != "system" {
			t.Errorf("operator_kind = %q", got["operator_kind"])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
