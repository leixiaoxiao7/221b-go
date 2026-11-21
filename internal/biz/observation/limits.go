package observation

import (
	"context"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
)

// GraphRepo is the case graph.
type GraphRepo interface {
	UpsertNode(ctx context.Context, tenant string, n model.Node) error
	UpsertEdge(ctx context.Context, tenant string, e model.Edge) (created bool, err error)
	AddCaseMember(ctx context.Context, tenant, caseID, nodeID string) (added bool, err error)
	CasesOfNode(ctx context.Context, tenant, nodeID string) ([]string, error)
	CaseMembers(ctx context.Context, tenant, caseID string) ([]string, error)
	GetNode(ctx context.Context, tenant, id string) (model.Node, bool, error)
	EdgeByTxn(ctx context.Context, tenant, txnID string) (model.Edge, bool, error)
	Edges(ctx context.Context, tenant, nodeID string) ([]model.Edge, error)
	OutTransacted(ctx context.Context, tenant, account string, after, until time.Time, minAmount int64, currency string, limit int) ([]model.Edge, error)
}

const (
	DefaultHops      = 1
	HardMaxHopsGraph = 3
	HardMaxNodes     = 300
	DefaultTraceHops = 4
	HardMaxTraceHops = 6
	DefaultPaths     = 10
	HardMaxPaths     = 20
	HardMaxExpand    = 5000
	HardMaxWindow    = 31 * 24 * time.Hour
)
