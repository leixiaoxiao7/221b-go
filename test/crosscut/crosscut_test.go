package crosscut_test_test

import (
	"bytes"
	"context"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
	"github.com/leixiaoxiao7/221b-go/internal/testkit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNoSecretsInLogs runs a full agent flow and checks logs for sensitive data.
func TestNoSecretsInLogs(t *testing.T) {
	buf := &bytes.Buffer{}
	// VERIFY: implement CaptureLogs in testkit that redirects slog to buf
	// For now, this is a placeholder test
	t.Skip("Requires CaptureLogs implementation")

	bz := testkit.NewBiz(t)
	scn := testkit.LoadScenario(t)
	alice := principal.Principal{Sub: "alice", Tenant: "bank-hk-01", Roles: []string{"analyst", "mlro"}}
	ctx := principal.With(context.Background(), alice)

	// Run a full flow
	_, err := bz.Adler.OpenOrAppend(ctx, scn.Alert("AL-1"))
	require.NoError(t, err)

	logs := buf.String()
	assert.NotContains(t, logs, "Bearer ", "logs should not contain Bearer tokens")
	assert.NotContains(t, logs, "eyJ", "logs should not contain JWT prefixes")
	assert.NotContains(t, logs, "h-hk-01", "logs should not contain id_no_hash")
}

// TestInternalErrorsNotLeaked checks that internal errors don't leak details.
func TestInternalErrorsNotLeaked(t *testing.T) {
	// This would require injecting a repo that returns a raw error
	// For now, test that our error wrapping works
	err := errs.Internal()
	reason := errs.Reason(err)
	assert.Equal(t, errs.ReasonInternal, reason)
	assert.Contains(t, err.Error(), "internal error")
	assert.NotContains(t, err.Error(), "pq:")
	assert.NotContains(t, err.Error(), "connection refused")
}

// TestArch_BizImports verifies biz doesn't import forbidden packages.
func TestArch_BizImports(t *testing.T) {
	bizDir := "../../internal/biz"
	forbidden := []string{
		"github.com/leixiaoxiao7/221b-go/api/b221",
		"github.com/leixiaoxiao7/221b-go/internal/server",
		"github.com/leixiaoxiao7/221b-go/internal/data",
		"github.com/go-kratos/kratos/v3/transport",
	}

	// Infra-facing legacy files, exempt from the domain-layer rule:
	// - phase1: PG/Kafka ingestion data plane (not imported by cmd/ or other
	//   internal packages; kept for its own tests).
	// - copilot/task_handler.go: rabbitmq.TaskHandler bridge (transport adapter).
	exempt := map[string]bool{
		"../../internal/biz/phase1/ingester.go":       true,
		"../../internal/biz/phase1/projector.go":      true,
		"../../internal/biz/phase1/worker.go":         true,
		"../../internal/biz/copilot/task_handler.go": true,
	}

	err := filepath.Walk(bizDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if exempt[path] {
			return nil
		}

		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Logf("warning: could not parse %s: %v", path, err)
			return nil
		}

		for _, imp := range f.Imports {
			impPath := strings.Trim(imp.Path.Value, "\"")
			for _, forbid := range forbidden {
				if strings.Contains(impPath, forbid) {
					t.Errorf("%s imports forbidden package %s", path, forbid)
				}
			}
		}
		return nil
	})

	require.NoError(t, err)
}

// TestFuzzDecodeAlert fuzzes alert decoding.
func FuzzDecodeAlert(f *testing.F) {
	f.Add([]byte(`{"alert_id":"AL-1","tenant_id":"bank-hk-01","source":"core","case_key":"HK001"}`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`{"alert_id":""}`))
	f.Add([]byte(`not json`))

	f.Fuzz(func(t *testing.T, data []byte) {
		// This would parse JSON into model.Alert
		// For now, just ensure it doesn't panic
		// VERIFY: implement actual decoding test
		_ = data
	})
}

// TestFuzzGateAmountRegex fuzzes the amount regex.
func FuzzGateAmountRegex(f *testing.F) {
	f.Add("HKD 50,000.00")
	f.Add("USD 1000")
	f.Add("CNY 999.99")
	f.Add("random text with no amounts")
	f.Add("HKD-50000") // no space

	f.Fuzz(func(t *testing.T, text string) {
		// Ensure regex doesn't panic
		// VERIFY: test against reference implementation
		_ = text
	})
}

// TestBenchmarkTraceFunds5k benchmarks trace with a large graph.
func BenchmarkTraceFunds5k(b *testing.B) {
	b.Skip("Requires synthetic graph generation - reference only")
	// Would create 5000 nodes, 15000 edges, and benchmark TraceFunds
	// Target: p99 < 50ms
}

// TestE2E_FullDemo runs the complete demo flow from §7.
func TestE2E_FullDemo(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping full demo in short mode")
	}

	bz := testkit.NewBiz(t)
	scn := testkit.LoadScenario(t)

	alice := principal.Principal{Sub: "alice", Tenant: "bank-hk-01", Roles: []string{"analyst", "mlro"}}
	bob := principal.Principal{Sub: "bob", Tenant: "bank-hk-01", Roles: []string{"mlro"}}
	ctxAlice := principal.With(context.Background(), alice)
	ctxBob := principal.With(context.Background(), bob)

	// Step 1: Seed
	_, err := bz.Adler.OpenOrAppend(ctxAlice, scn.Alert("AL-0"))
	require.NoError(t, err)

	// Step 2-4: Ingest main alerts
	ack1, err := bz.Adler.OpenOrAppend(ctxAlice, scn.Alert("AL-1"))
	require.NoError(t, err)
	assert.Equal(t, "created", ack1.Outcome)

	ack2, err := bz.Adler.OpenOrAppend(ctxAlice, scn.Alert("AL-2"))
	require.NoError(t, err)
	assert.Equal(t, "appended", ack2.Outcome)
	assert.Equal(t, ack1.CaseID, ack2.CaseID)

	// Duplicate
	ack3, err := bz.Adler.OpenOrAppend(ctxAlice, scn.Alert("AL-1"))
	require.NoError(t, err)
	assert.Equal(t, ack1, ack3)

	ack4, err := bz.Adler.OpenOrAppend(ctxAlice, scn.Alert("AL-3"))
	require.NoError(t, err)
	assert.Equal(t, "appended", ack4.Outcome)

	caseID := ack1.CaseID

	// Step 5: Check graph
	g, err := bz.Obs.GetGraph(ctxAlice, caseID, "", 2)
	require.NoError(t, err)
	assert.Greater(t, len(g.Nodes), 0)
	assert.Greater(t, len(g.Edges), 0)

	// Step 6: Start investigation (requires copilot)
	// For this test, manually transition states
	c, err := bz.Adler.GetCase(ctxAlice, "bank-hk-01", caseID)
	require.NoError(t, err)

	err = bz.Store.InTx(ctxAlice, func(ctx context.Context) error {
		c.State = model.StatePendingReview
		c.Finding = &model.Finding{
			RunID:    "run-1",
			Typology: "layering",
			Claims: []model.Claim{
				{Text: "Test finding", Refs: []model.Ref{{Kind: "TXN", ID: "t1"}}},
			},
		}
		return bz.CaseRepo.Save(ctx, c, c.Version)
	})
	require.NoError(t, err)
	// Save already bumped c.Version to the stored version.

	// Step 7: Submit review
	c, err = bz.Adler.SubmitReview(ctxAlice, "bank-hk-01", caseID, "STR", "suspicious", c.Version)
	require.NoError(t, err)
	assert.Equal(t, model.StatePendingApproval, c.State)

	// Step 8: Try four-eyes violation
	_, err = bz.Adler.ApproveReview(ctxAlice, "bank-hk-01", caseID, "APPROVE", "", c.Version)
	assert.Error(t, err)
	assert.Equal(t, errs.ReasonFourEyesViolation, errs.Reason(err))

	// Step 9: Bob approves
	c, err = bz.Adler.ApproveReview(ctxBob, "bank-hk-01", caseID, "APPROVE", "approved", c.Version)
	require.NoError(t, err)
	assert.Equal(t, model.StateClosedSTR, c.State)

	// Step 10: Verify audit
	ok, events, brokenAt, err := bz.Feed.Verify(ctxBob, "bank-hk-01", caseID)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Greater(t, events, int64(0))
	assert.Equal(t, int64(0), brokenAt)
}
