package repo_test

import (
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
	"github.com/leixiaoxiao7/221b-go/internal/data/repo"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
	"github.com/leixiaoxiao7/221b-go/internal/testkit"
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
	return repo.NewCaseRepo(d, postgres.NewTxManager(d.DB()))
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
	r, admin, _ := openRepo(t)
	tenant := "test-tenant-" + fmt.Sprint(time.Now().Unix())
	ensureTenant(t, admin, tenant)
	defer deleteTenant(t, admin, tenant)

	ctx := ctxFor(tenant)
	c := sample("case-1", tenant, "key-1")

	err := r.Create(ctx, c)
	require.NoError(t, err)

	got, err := r.GetByID(ctx, "case-1")
	require.NoError(t, err)
	assert.Equal(t, "case-1", got.CaseID)
	assert.Equal(t, tenant, got.TenantID)
	assert.Equal(t, "key-1", got.CaseKey)
}

func TestCaseRepo_Update(t *testing.T) {
	r, admin, _ := openRepo(t)
	tenant := "test-tenant-" + fmt.Sprint(time.Now().Unix())
	ensureTenant(t, admin, tenant)
	defer deleteTenant(t, admin, tenant)

	ctx := ctxFor(tenant)
	c := sample("case-2", tenant, "key-2")
	require.NoError(t, r.Create(ctx, c))

	c.State = "completed"
	require.NoError(t, r.Update(ctx, c))

	got, err := r.GetByID(ctx, "case-2")
	require.NoError(t, err)
	assert.Equal(t, "completed", got.State)
	assert.Equal(t, 2, got.Version) // Version should increment
}

func TestCaseRepo_FindByCaseKey(t *testing.T) {
	r, admin, _ := openRepo(t)
	tenant := "test-tenant-" + fmt.Sprint(time.Now().Unix())
	ensureTenant(t, admin, tenant)
	defer deleteTenant(t, admin, tenant)

	ctx := ctxFor(tenant)
	c := sample("case-3", tenant, "unique-key")
	require.NoError(t, r.Create(ctx, c))

	got, err := r.FindByCaseKey(ctx, tenant, "unique-key")
	require.NoError(t, err)
	assert.Equal(t, "case-3", got.CaseID)
}

func TestCaseRepo_List(t *testing.T) {
	r, admin, _ := openRepo(t)
	tenant := "test-tenant-" + fmt.Sprint(time.Now().Unix())
	ensureTenant(t, admin, tenant)
	defer deleteTenant(t, admin, tenant)

	ctx := ctxFor(tenant)
	require.NoError(t, r.Create(ctx, sample("case-4", tenant, "key-4")))
	require.NoError(t, r.Create(ctx, sample("case-5", tenant, "key-5")))

	cases, err := r.List(ctx, tenant, "", 0, 10)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(cases), 2)
}

func TestCaseRepo_VersionConflict(t *testing.T) {
	r, admin, _ := openRepo(t)
	tenant := "test-tenant-" + fmt.Sprint(time.Now().Unix())
	ensureTenant(t, admin, tenant)
	defer deleteTenant(t, admin, tenant)

	ctx := ctxFor(tenant)
	c := sample("case-6", tenant, "key-6")
	require.NoError(t, r.Create(ctx, c))

	// Simulate concurrent update
	c.Version = 99 // Wrong version
	c.State = "modified"
	err := r.Update(ctx, c)
	assert.True(t, errors.Is(err, errs.ErrVersionConflict))
}
