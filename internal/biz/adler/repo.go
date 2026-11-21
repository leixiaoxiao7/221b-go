package adler

import (
	"context"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
)

// TxManager runs a function inside a memory transaction.
type TxManager interface {
	InTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// CaseRepo stores cases.
type CaseRepo interface {
	FindOpenByKey(ctx context.Context, tenant, caseKey string) (*model.Case, error)
	Get(ctx context.Context, tenant, caseID string) (*model.Case, error)
	Save(ctx context.Context, c *model.Case, expectedVersion int64) error
	List(ctx context.Context, tenant string, state model.CaseState, pageSize int, token string) ([]model.Case, string, error)
}

// AlertSeenRepo is the idempotency log keyed by tenant, source, and alert id.
type AlertSeenRepo interface {
	Get(ctx context.Context, tenant, source, alertID string) (model.CaseAck, bool, error)
	Put(ctx context.Context, tenant, source, alertID string, ack model.CaseAck) error
}

// Projector builds the case graph. It must be idempotent.
type Projector interface {
	Project(ctx context.Context, a model.Alert, caseID string) error
}

// CaseFinder loads a case by id across tenants.
type CaseFinder interface {
	FindByID(ctx context.Context, caseID string) (*model.Case, error)
}
