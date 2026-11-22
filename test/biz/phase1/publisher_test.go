package phase1_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/biz/phase1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// FakePublisher records published messages.
type FakePublisher struct {
	Published []phase1.InvestigationMessage
	Err       error
}

func (f *FakePublisher) Publish(ctx context.Context, msg phase1.InvestigationMessage) error {
	if f.Err != nil {
		return f.Err
	}
	f.Published = append(f.Published, msg)
	return nil
}

func (f *FakePublisher) Close() error {
	return nil
}

// FixedIDGen generates fixed IDs for testing.
type FixedIDGen struct {
	id string
}

func (g *FixedIDGen) New(prefix string) string {
	return g.id
}

// FixedClock returns a fixed time for testing.
type FixedClock struct {
	t time.Time
}

func (c *FixedClock) Now() time.Time {
	return c.t
}

// FakeGraphProjector is a no-op graph projector.
type FakeGraphProjector struct{}

func (f *FakeGraphProjector) Project(ctx context.Context, tenantID, caseID string, alert model.Alert) error {
	return nil
}

func TestIngester_PublishOnlyOnCreated(t *testing.T) {
	if os.Getenv("B221_PG_TESTS") != "1" {
		t.Skip("B221_PG_TESTS not set")
	}

	ctx := context.Background()
	now := time.Now().UTC()

	cleanup, db, txMgr, caseRepo, redisClient := setup(t)
	defer cleanup()

	tenantID := testTenantPrefix + "pub-test-1"
	createTestTenant(t, db, tenantID)

	fakeGraph := &FakeGraphProjector{}
	fakePub := &FakePublisher{}

	ingester := phase1.NewIngester(db, txMgr, caseRepo, redisClient, fakeGraph, fakePub, &FixedIDGen{id: "case-1"}, &FixedClock{t: now})

	alert := model.Alert{
		AlertID:    "alert-1",
		TenantID:   tenantID,
		Source:     "core",
		CaseKey:    "key-1",
		OccurredAt: now,
		Subjects:   []model.Subject{{IDNoHash: "A", Accounts: []string{"ACC001"}}},
	}

	// First call: should create case and publish
	ack, err := ingester.OpenOrAppend(ctx, alert)
	require.NoError(t, err)
	assert.Equal(t, "created", ack.Outcome)
	assert.Len(t, fakePub.Published, 1, "should publish on created")
	assert.Equal(t, "case-1", fakePub.Published[0].CaseID)
	assert.Equal(t, tenantID, fakePub.Published[0].TenantID)

	// Second call: same alert, should return cached ack and NOT publish
	fakePub.Published = nil
	ack2, err := ingester.OpenOrAppend(ctx, alert)
	require.NoError(t, err)
	assert.Equal(t, "created", ack2.Outcome)
	assert.Len(t, fakePub.Published, 0, "should not publish on idempotent retry")

	// Third call: new alert, same case key, should append and NOT publish
	alert3 := alert
	alert3.AlertID = "alert-3"
	fakePub.Published = nil
	ack3, err := ingester.OpenOrAppend(ctx, alert3)
	require.NoError(t, err)
	assert.Equal(t, "appended", ack3.Outcome)
	assert.Len(t, fakePub.Published, 0, "should not publish on appended")
}

func TestIngester_PublishFailureDoesNotFailIngestion(t *testing.T) {
	if os.Getenv("B221_PG_TESTS") != "1" {
		t.Skip("B221_PG_TESTS not set")
	}

	ctx := context.Background()
	now := time.Now().UTC()

	cleanup, db, txMgr, caseRepo, redisClient := setup(t)
	defer cleanup()

	tenantID := testTenantPrefix + "pub-test-2"
	createTestTenant(t, db, tenantID)

	fakeGraph := &FakeGraphProjector{}
	fakePub := &FakePublisher{Err: assert.AnError}

	ingester := phase1.NewIngester(db, txMgr, caseRepo, redisClient, fakeGraph, fakePub, &FixedIDGen{id: "case-2"}, &FixedClock{t: now})

	alert := model.Alert{
		AlertID:    "alert-2",
		TenantID:   tenantID,
		Source:     "core",
		CaseKey:    "key-2",
		OccurredAt: now,
		Subjects:   []model.Subject{{IDNoHash: "B", Accounts: []string{"ACC002"}}},
	}

	// Should succeed despite publish failure
	ack, err := ingester.OpenOrAppend(ctx, alert)
	require.NoError(t, err, "ingestion should succeed even if publish fails")
	assert.Equal(t, "created", ack.Outcome)
}
