package phase1_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/biz/phase1"
	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/leixiaoxiao7/221b-go/internal/data/postgres"
	"github.com/leixiaoxiao7/221b-go/internal/data/repo"
	"github.com/redis/go-redis/v9"
)

const testTenantPrefix = "phase1-test-"

func TestIngester_CreatesCaseAndAlerts(t *testing.T) {
	if os.Getenv("B221_PG_TESTS") != "1" {
		t.Skip("B221_PG_TESTS not set")
	}

	ctx := context.Background()
	cleanup, d, txMgr, caseRepo, redisClient := setup(t)
	defer cleanup()

	tenantID := testTenantPrefix + "tenant1"
	createTestTenant(t, d, tenantID)

	graph := phase1.NewPgGraphProjector(d, txMgr)
	ing := phase1.NewIngester(d, txMgr, caseRepo, redisClient, graph, phase1.NoopPublisher{}, &testIDGen{}, &testClock{})

	alert := model.Alert{
		AlertID:    "AL-001",
		TenantID:   tenantID,
		Source:     "core",
		CaseKey:    "CASE-001",
		OccurredAt: time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC),
		Subjects: []model.Subject{
			{
				IDNoHash: "ID123",
				Names:    []model.Name{{Text: "John Doe", Lang: "en"}},
				Accounts: []string{"ACC001", "ACC002"},
			},
		},
		Txns: []model.Txn{
			{
				TxnID:       "TXN001",
				From:        "ACC001",
				To:          "ACC003",
				AmountMinor: 100000, // $1000.00
				Currency:    "USD",
				BookedAt:    time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC),
			},
		},
	}

	// First ingestion should create case
	ack1, err := ing.OpenOrAppend(ctx, alert)
	if err != nil {
		t.Fatalf("first ingest: %v", err)
	}
	if ack1.Outcome != "created" {
		t.Errorf("outcome = %s, want created", ack1.Outcome)
	}
	if ack1.CaseID == "" {
		t.Error("CaseID is empty")
	}

	// Verify case created
	txMgr.InTx(ctx, func(txCtx context.Context) error {
		if err := postgres.SetTenant(txCtx, d.GetExecutor(txCtx), tenantID); err != nil {
			t.Fatalf("set RLS: %v", err)
		}
		c, err := caseRepo.GetByID(txCtx, ack1.CaseID)
		if err != nil {
			t.Fatalf("get case: %v", err)
		}
		if c.State != "pending" {
			t.Errorf("case state = %s, want pending", c.State)
		}
		if c.CaseKey != "CASE-001" {
			t.Errorf("case_key = %s, want CASE-001", c.CaseKey)
		}
		return nil
	})

	// Verify alert inserted
	txMgr.InTx(ctx, func(txCtx context.Context) error {
		postgres.SetTenant(txCtx, d.GetExecutor(txCtx), tenantID)
		var alertCount int
		err := d.GetExecutor(txCtx).QueryRowContext(txCtx, "SELECT COUNT(*) FROM alerts WHERE alert_id = $1", "AL-001").Scan(&alertCount)
		if err != nil {
			t.Fatalf("count alerts: %v", err)
		}
		if alertCount != 1 {
			t.Errorf("alert count = %d, want 1", alertCount)
		}
		return nil
	})

	// Verify orders inserted
	txMgr.InTx(ctx, func(txCtx context.Context) error {
		postgres.SetTenant(txCtx, d.GetExecutor(txCtx), tenantID)
		var orderCount int
		err := d.GetExecutor(txCtx).QueryRowContext(txCtx, "SELECT COUNT(*) FROM orders WHERE case_id = $1", ack1.CaseID).Scan(&orderCount)
		if err != nil {
			t.Fatalf("count orders: %v", err)
		}
		if orderCount < 1 {
			t.Errorf("order count = %d, want >= 1", orderCount)
		}
		return nil
	})

	// Verify audit event
	var auditCount int
	err = d.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM audit_events WHERE case_id = $1 AND tenant_id = $2", ack1.CaseID, tenantID).Scan(&auditCount)
	if err != nil {
		t.Fatalf("count audit: %v", err)
	}
	if auditCount < 1 {
		t.Errorf("audit count = %d, want >= 1", auditCount)
	}

	// Verify graph nodes (subjects and accounts)
	var nodeCount int
	err = d.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM graph_nodes WHERE case_id = $1 AND tenant_id = $2", ack1.CaseID, tenantID).Scan(&nodeCount)
	if err != nil {
		t.Fatalf("count nodes: %v", err)
	}
	if nodeCount < 3 {
		t.Errorf("node count = %d, want >= 3 (1 subject + 2+ accounts)", nodeCount)
	}

	// Second ingestion (duplicate) should be idempotent via Redis
	ack2, err := ing.OpenOrAppend(ctx, alert)
	if err != nil {
		t.Fatalf("second ingest: %v", err)
	}
	if ack2.CaseID != ack1.CaseID {
		t.Errorf("second ack caseID = %s, want %s", ack2.CaseID, ack1.CaseID)
	}

	// Verify no duplicate alert
	var alertCountAfterDup int
	err = d.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM alerts WHERE alert_id = $1 AND tenant_id = $2", "AL-001", tenantID).Scan(&alertCountAfterDup)
	if err != nil {
		t.Fatalf("count alerts after duplicate: %v", err)
	}
	if alertCountAfterDup != 1 {
		t.Errorf("alert count after duplicate = %d, want 1", alertCountAfterDup)
	}
}

func TestIngester_AppendsToExistingCase(t *testing.T) {
	if os.Getenv("B221_PG_TESTS") != "1" {
		t.Skip("B221_PG_TESTS not set")
	}

	ctx := context.Background()
	cleanup, d, txMgr, caseRepo, redisClient := setup(t)
	defer cleanup()

	tenantID := testTenantPrefix + "tenant2"
	createTestTenant(t, d, tenantID)

	graph := phase1.NewPgGraphProjector(d, txMgr)
	ing := phase1.NewIngester(d, txMgr, caseRepo, redisClient, graph, phase1.NoopPublisher{}, &testIDGen{}, &testClock{})

	// First alert creates case
	alert1 := model.Alert{
		AlertID:    "AL-100",
		TenantID:   tenantID,
		Source:     "screening",
		CaseKey:    "CASE-100",
		OccurredAt: time.Now().UTC(),
	}
	ack1, err := ing.OpenOrAppend(ctx, alert1)
	if err != nil {
		t.Fatalf("first alert: %v", err)
	}
	if ack1.Outcome != "created" {
		t.Errorf("first outcome = %s, want created", ack1.Outcome)
	}

	// Second alert with same CaseKey should append
	alert2 := model.Alert{
		AlertID:    "AL-101",
		TenantID:   tenantID,
		Source:     "kyc",
		CaseKey:    "CASE-100",
		OccurredAt: time.Now().UTC(),
	}
	ack2, err := ing.OpenOrAppend(ctx, alert2)
	if err != nil {
		t.Fatalf("second alert: %v", err)
	}
	if ack2.Outcome != "appended" {
		t.Errorf("second outcome = %s, want appended", ack2.Outcome)
	}
	if ack2.CaseID != ack1.CaseID {
		t.Errorf("second caseID = %s, want %s", ack2.CaseID, ack1.CaseID)
	}

	// Verify 2 alerts for the same case
	var alertCount int
	err = d.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM alerts WHERE case_id = $1 AND tenant_id = $2", ack1.CaseID, tenantID).Scan(&alertCount)
	if err != nil {
		t.Fatalf("count alerts: %v", err)
	}
	if alertCount != 2 {
		t.Errorf("alert count = %d, want 2", alertCount)
	}
}

// Helpers

type testIDGen struct {
	counter int
}

func (g *testIDGen) New(prefix string) string {
	g.counter++
	return prefix + "-test-" + string(rune('0'+g.counter))
}

type testClock struct{}

func (c *testClock) Now() time.Time {
	return time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
}

func setup(t *testing.T) (func(), *data.Data, postgres.TxManager, model.BusinessCaseRepo, *redis.Client) {
	t.Helper()

	cfg := data.ConfigFromEnv()
	appCfg := cfg.AppConfig()

	d, closeDB, err := data.NewData(&appCfg, nil)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}

	redisCfg := data.RedisConfig{
		Addr:     "127.0.0.1:6379",
		Password: "",
		DB:       1, // Use DB 1 for tests
	}
	redisClient, err := data.NewRedisClient(redisCfg)
	if err != nil {
		t.Fatalf("connect redis: %v", err)
	}

	// Flush Redis DB 1 before tests
	ctx := context.Background()
	redisClient.FlushDB(ctx)

	txMgr := postgres.NewTxManager(d.DB())
	caseRepo := repo.NewCaseRepo(d, txMgr)

	cleanup := func() {
		redisClient.Close()
		closeDB()
		// Cleanup test data after connections are closed
		time.Sleep(100 * time.Millisecond) // ensure connections released
		cfg2 := data.ConfigFromEnv()
		adminCfg2 := cfg2.AdminConfig()
		adminDB2, closeAdmin, _ := data.NewData(&adminCfg2, nil)
		if adminDB2 != nil {
			defer closeAdmin()
			cleanupTestDataWithDB(t, adminDB2)
		}
	}

	return cleanup, d, txMgr, caseRepo, redisClient
}

func cleanupTestDataWithDB(t *testing.T, d *data.Data) {
	t.Helper()
	ctx := context.Background()

	// Delete test data in reverse FK order
	tables := []string{"audit_events", "graph_edges", "graph_nodes", "evidences", "orders", "alerts", "case_reviews", "cases", "tenants"}
	for _, table := range tables {
		query := "DELETE FROM " + table + " WHERE tenant_id LIKE $1"
		_, _ = d.DB().ExecContext(ctx, query, testTenantPrefix+"%")
	}
}

func createTestTenant(t *testing.T, d *data.Data, tenantID string) {
	t.Helper()
	ctx := context.Background()
	query := `INSERT INTO tenants (tenant_id, name, tier, status, created_at, updated_at)
		VALUES ($1, $2, 'standard', 'active', NOW(), NOW())
		ON CONFLICT (tenant_id) DO NOTHING`
	_, err := d.DB().ExecContext(ctx, query, tenantID, tenantID)
	if err != nil {
		t.Fatalf("create test tenant: %v", err)
	}
}

func withTenant(ctx context.Context, tenantID string) context.Context {
	// Tests run outside request context, no principal to set
	return ctx
}
