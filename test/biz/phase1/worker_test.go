package phase1_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/biz/phase1"
	"github.com/leixiaoxiao7/221b-go/internal/data/postgres"
	"github.com/leixiaoxiao7/221b-go/internal/authn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMessageHandler_HandlePendingCase(t *testing.T) {
	if os.Getenv("B221_PG_TESTS") != "1" {
		t.Skip("B221_PG_TESTS not set")
	}

	ctx := context.Background()
	now := time.Now().UTC()

	cleanup, d, txMgr, caseRepo, _ := setup(t)
	defer cleanup()

	tenantID := testTenantPrefix + "worker-test-1"
	createTestTenant(t, d, tenantID)

	jwtParser := authn.NewDelegationTokenIssuer("test-secret")
	logger := slog.Default()

	handler := phase1.NewMessageHandler(d, caseRepo, txMgr, jwtParser, logger)

	// Create a pending case
	c := &model.BusinessCase{
		CaseID:    "case-1",
		TenantID:  tenantID,
		CaseKey:   "key-1",
		State:     "pending",
		Priority:  50,
		CreatedAt: now,
		UpdatedAt: now,
		Version:   0,
	}
	err := txMgr.InTx(ctx, func(txCtx context.Context) error {
		if err := postgres.SetTenant(txCtx, d.GetExecutor(txCtx), tenantID); err != nil {
			return err
		}
		return caseRepo.Create(txCtx, c)
	})
	require.NoError(t, err)

	msg := phase1.InvestigationMessage{
		CaseID:    "case-1",
		TenantID:  tenantID,
		TriggerAt: now,
	}
	body, _ := json.Marshal(msg)

	// Handle message
	shouldAck, err := handler.Handle(ctx, body)
	require.NoError(t, err)
	assert.True(t, shouldAck)

	// Check case state changed to running
	var updated *model.BusinessCase
	err = txMgr.InTx(ctx, func(txCtx context.Context) error {
		if err := postgres.SetTenant(txCtx, d.GetExecutor(txCtx), tenantID); err != nil {
			return err
		}
		var err error
		updated, err = caseRepo.GetByID(txCtx, "case-1")
		return err
	})
	require.NoError(t, err)
	assert.Equal(t, "running", updated.State)
	assert.Equal(t, 1, updated.Version)
}

func TestMessageHandler_HandleNonPendingCase(t *testing.T) {
	if os.Getenv("B221_PG_TESTS") != "1" {
		t.Skip("B221_PG_TESTS not set")
	}

	ctx := context.Background()
	now := time.Now().UTC()

	cleanup, d, txMgr, caseRepo, _ := setup(t)
	defer cleanup()

	tenantID := testTenantPrefix + "worker-test-2"
	createTestTenant(t, d, tenantID)

	jwtParser := authn.NewDelegationTokenIssuer("test-secret")
	logger := slog.Default()

	handler := phase1.NewMessageHandler(d, caseRepo, txMgr, jwtParser, logger)

	// Create a running case (already transitioned)
	c := &model.BusinessCase{
		CaseID:    "case-2",
		TenantID:  tenantID,
		CaseKey:   "key-2",
		State:     "running",
		Priority:  50,
		CreatedAt: now,
		UpdatedAt: now,
		Version:   1,
	}
	err := txMgr.InTx(ctx, func(txCtx context.Context) error {
		if err := postgres.SetTenant(txCtx, d.GetExecutor(txCtx), tenantID); err != nil {
			return err
		}
		return caseRepo.Create(txCtx, c)
	})
	require.NoError(t, err)

	msg := phase1.InvestigationMessage{
		CaseID:    "case-2",
		TenantID:  tenantID,
		TriggerAt: now,
	}
	body, _ := json.Marshal(msg)

	// Handle message - should ack without error
	shouldAck, err := handler.Handle(ctx, body)
	require.NoError(t, err)
	assert.True(t, shouldAck)

	// Case state should not change
	var updated *model.BusinessCase
	err = txMgr.InTx(ctx, func(txCtx context.Context) error {
		if err := postgres.SetTenant(txCtx, d.GetExecutor(txCtx), tenantID); err != nil {
			return err
		}
		var err error
		updated, err = caseRepo.GetByID(txCtx, "case-2")
		return err
	})
	require.NoError(t, err)
	assert.Equal(t, "running", updated.State)
	assert.Equal(t, 1, updated.Version)
}

func TestMessageHandler_HandleInvalidJSON(t *testing.T) {
	if os.Getenv("B221_PG_TESTS") != "1" {
		t.Skip("B221_PG_TESTS not set")
	}

	ctx := context.Background()

	cleanup, d, txMgr, caseRepo, _ := setup(t)
	defer cleanup()

	jwtParser := authn.NewDelegationTokenIssuer("test-secret")
	logger := slog.Default()

	handler := phase1.NewMessageHandler(d, caseRepo, txMgr, jwtParser, logger)

	// Invalid JSON
	body := []byte(`{"invalid":`)

	// Should ack to discard
	shouldAck, err := handler.Handle(ctx, body)
	assert.True(t, shouldAck, "should ack invalid JSON to discard")
	assert.Error(t, err)
}

func TestMessageHandler_HandleMalformedMessage(t *testing.T) {
	if os.Getenv("B221_PG_TESTS") != "1" {
		t.Skip("B221_PG_TESTS not set")
	}

	ctx := context.Background()

	cleanup, d, txMgr, caseRepo, _ := setup(t)
	defer cleanup()

	jwtParser := authn.NewDelegationTokenIssuer("test-secret")
	logger := slog.Default()

	handler := phase1.NewMessageHandler(d, caseRepo, txMgr, jwtParser, logger)

	// Missing case_id
	msg := phase1.InvestigationMessage{
		TenantID:  "tenant-1",
		TriggerAt: time.Now(),
	}
	body, _ := json.Marshal(msg)

	// Should ack to discard
	shouldAck, err := handler.Handle(ctx, body)
	assert.True(t, shouldAck, "should ack malformed message to discard")
	assert.Error(t, err)
}

func TestMessageHandler_HandleCaseNotFound(t *testing.T) {
	if os.Getenv("B221_PG_TESTS") != "1" {
		t.Skip("B221_PG_TESTS not set")
	}

	ctx := context.Background()

	cleanup, d, txMgr, caseRepo, _ := setup(t)
	defer cleanup()

	tenantID := testTenantPrefix + "worker-test-3"
	createTestTenant(t, d, tenantID)

	jwtParser := authn.NewDelegationTokenIssuer("test-secret")
	logger := slog.Default()

	handler := phase1.NewMessageHandler(d, caseRepo, txMgr, jwtParser, logger)

	msg := phase1.InvestigationMessage{
		CaseID:    "nonexistent",
		TenantID:  tenantID,
		TriggerAt: time.Now(),
	}
	body, _ := json.Marshal(msg)

	// Should ack to discard
	shouldAck, err := handler.Handle(ctx, body)
	assert.True(t, shouldAck, "should ack case-not-found to discard")
	assert.Error(t, err)
}
