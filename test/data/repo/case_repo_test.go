package repo_test

import (
	"github.com/leixiaoxiao7/221b-go/internal/data/repo"
	
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/leixiaoxiao7/221b-go/internal/data/postgres"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

func TestMain(m *testing.M) {
	cfg := data.ConfigFromEnv()
	admin := cfg.AdminConfig()
	db, err := sql.Open("postgres", adminDSN(admin))
	if err != nil {
		fmt.Println("postgres admin open:", err)
		os.Exit(skipOrFail())
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	err = db.PingContext(ctx)
	cancel()
	if err != nil {
		fmt.Println("postgres not reachable:", err)
		os.Exit(skipOrFail())
	}
	os.Exit(m.Run())
}

func skipOrFail() int {
	if os.Getenv("B221_PG_TESTS") == "1" {
		return 1
	}
	return 0
}

func adminDSN(cfg data.Config) string {
	return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable",
		cfg.Host, cfg.Port, cfg.Username, cfg.Password, cfg.Database)
}

func openRepo(t *testing.T) (model.BusinessCaseRepo, *sql.DB, func()) {
	t.Helper()
	cfg := data.ConfigFromEnv()
	require.NoError(t, data.EnsureAppRole(context.Background(), cfg))
	app := cfg.AppConfig()
	d, cleanup, err := data.NewData(&app, nil)
	require.NoError(t, err)
	admin, err := sql.Open("postgres", adminDSN(cfg.AdminConfig()))
	require.NoError(t, err)
	t.Cleanup(func() {
		admin.Close()
		cleanup()
	})
	return repoOf(d), admin, func() {}
}

func repoOf(d *data.Data) model.BusinessCaseRepo {
	return NewCaseRepo(d, postgres.NewTxManager(d.DB()))
}

func ctxFor(tenant string) context.Context {
	p := &principal.Principal{Sub: "phase0-tester", TenantID: tenant, Roles: []string{"analyst"}}
	return p.IntoContext(context.Background())
}

func ensureTenant(t *testing.T, admin *sql.DB, tenant string) {
	t.Helper()
	_, err := admin.Exec(`INSERT INTO tenants (tenant_id, name, tier) VALUES ($1, $2, 'trial') ON CONFLICT (tenant_id) DO NOTHING`, tenant, tenant)
	require.NoError(t, err)
}

func deleteTenant(t *testing.T, admin *sql.DB, tenant string) {
	t.Helper()
	_, err := admin.Exec(`DELETE FROM cases WHERE tenant_id = $1`, tenant)
	require.NoError(t, err)
	_, err = admin.Exec(`DELETE FROM tenants WHERE tenant_id = $1`, tenant)
	require.NoError(t, err)
}

func sample(id, tenant, key string) *model.BusinessCase {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return &model.BusinessCase{
		CaseID: id, TenantID: tenant, CaseKey: key,
		State: "pending", Priority: 40, Version: 1,
		CreatedAt: now, UpdatedAt: now,
	}
}

func TestCaseRepo_CreateAndGet(t *testing.T) {
	repo, admin, _ := openRepo(t)
	const tenant = "phase0-create"
	ensureTenant(t, admin, tenant)
	t.Cleanup(func() { deleteTenant(t, admin, tenant) })

	c := sample("phase0-case-create", tenant, "key-create")
	ctx := ctxFor(tenant)
	require.NoError(t, repo.Create(ctx, c))

	got, err := repo.GetByID(ctx, c.CaseID)
	require.NoError(t, err)
	assert.Equal(t, c.CaseID, got.CaseID)
	assert.Equal(t, tenant, got.TenantID)
	assert.Equal(t, "key-create", got.CaseKey)
	assert.Equal(t, "pending", got.State)
	assert.Equal(t, 40, got.Priority)

	err = repo.Create(ctx, c)
	assert.ErrorIs(t, err, errs.ErrCaseAlreadyExists)
}

func TestCaseRepo_RLSIsolation(t *testing.T) {
	repo, admin, _ := openRepo(t)
	ensureTenant(t, admin, "phase0-a")
	ensureTenant(t, admin, "phase0-b")
	t.Cleanup(func() {
		deleteTenant(t, admin, "phase0-a")
		deleteTenant(t, admin, "phase0-b")
	})

	ctxA := ctxFor("phase0-a")
	ctxB := ctxFor("phase0-b")
	require.NoError(t, repo.Create(ctxA, sample("phase0-case-a", "phase0-a", "key-a")))
	require.NoError(t, repo.Create(ctxB, sample("phase0-case-b", "phase0-b", "key-b")))

	got, err := repo.GetByID(ctxA, "phase0-case-a")
	require.NoError(t, err)
	assert.Equal(t, "phase0-a", got.TenantID)

	_, err = repo.GetByID(ctxA, "phase0-case-b")
	assert.ErrorIs(t, err, errs.ErrCaseNotFound)

	_, err = repo.GetByID(ctxB, "phase0-case-a")
	assert.ErrorIs(t, err, errs.ErrCaseNotFound)
}

func TestCaseRepo_OptimisticLockAndFind(t *testing.T) {
	repo, admin, _ := openRepo(t)
	const tenant = "phase0-lock"
	ensureTenant(t, admin, tenant)
	t.Cleanup(func() { deleteTenant(t, admin, tenant) })

	ctx := ctxFor(tenant)
	c := sample("phase0-case-lock", tenant, "lock-key")
	require.NoError(t, repo.Create(ctx, c))

	c.State = "running"
	require.NoError(t, repo.Update(ctx, c))
	assert.Equal(t, 2, c.Version)

	c.Version = 1
	c.State = "done"
	err := repo.Update(ctx, c)
	assert.ErrorIs(t, err, errs.ErrVersionConflict)

	got, err := repo.GetByID(ctx, "phase0-case-lock")
	require.NoError(t, err)
	assert.Equal(t, "running", got.State)
	assert.Equal(t, 2, got.Version)

	found, err := repo.FindByCaseKey(ctx, tenant, "lock-key")
	require.NoError(t, err)
	assert.Equal(t, "phase0-case-lock", found.CaseID)

	_, err = repo.FindByCaseKey(ctx, tenant, "missing")
	assert.ErrorIs(t, err, errs.ErrCaseNotFound)
}

func TestCaseRepo_ListAndRollback(t *testing.T) {
	repo, admin, _ := openRepo(t)
	const tenant = "phase0-list"
	ensureTenant(t, admin, tenant)
	t.Cleanup(func() { deleteTenant(t, admin, tenant) })
	ctx := ctxFor(tenant)

	for i := 1; i <= 3; i++ {
		c := sample(fmt.Sprintf("phase0-case-list-%d", i), tenant, fmt.Sprintf("list-%d", i))
		c.CreatedAt = time.Now().UTC().Add(time.Duration(-i) * time.Hour)
		require.NoError(t, repo.Create(ctx, c))
	}
	page, err := repo.List(ctx, tenant, "pending", 0, 2)
	require.NoError(t, err)
	assert.Len(t, page, 2)
	running, err := repo.List(ctx, tenant, "running", 0, 10)
	require.NoError(t, err)
	assert.Empty(t, running)

	tx := postgres.NewTxManager(adminDB(t))
	err = tx.InTx(ctx, func(txCtx context.Context) error {
		if err := repo.Create(txCtx, sample("phase0-case-rollback", tenant, "rollback")); err != nil {
			return err
		}
		return errors.New("intentional rollback")
	})
	require.Error(t, err)
	_, err = repo.GetByID(ctx, "phase0-case-rollback")
	assert.ErrorIs(t, err, errs.ErrCaseNotFound)
}

func TestCaseRepo_ReadsSeededBankCases(t *testing.T) {
	repo, _, _ := openRepo(t)
	hk := ctxFor("bank-hk-01")
	got, err := repo.GetByID(hk, "case-hk-001")
	require.NoError(t, err)
	assert.Equal(t, "bank-hk-01", got.TenantID)
	assert.NotEmpty(t, got.State)

	rows, err := repo.List(hk, "bank-hk-01", "", 0, 100)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(rows), 15)
	for _, row := range rows {
		assert.Equal(t, "bank-hk-01", row.TenantID)
	}

	_, err = repo.GetByID(ctxFor("bank-th-01"), "case-hk-001")
	assert.ErrorIs(t, err, errs.ErrCaseNotFound)
}

func adminDB(t *testing.T) *sql.DB {
	t.Helper()
	cfg := data.ConfigFromEnv().AdminConfig()
	db, err := sql.Open("postgres", adminDSN(cfg))
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	return db
}
