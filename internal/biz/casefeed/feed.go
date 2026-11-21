package casefeed

import (
	"context"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
)

// EventStore is the case timeline. Append must run inside a transaction.
// M1 assigns Seq only. The hash chain arrives in M3.
type EventStore interface {
	Append(ctx context.Context, ev *model.Event) error
	ListAfter(ctx context.Context, tenant, caseID string, afterSeq int64, limit int) ([]model.Event, error)
	ListAll(ctx context.Context, tenant, caseID string) ([]model.Event, error)
}

// Hub delivers events after the transaction lock is released.
type Hub interface {
	Subscribe(tenant, caseID string) (<-chan model.Event, func())
	Publish(ev model.Event)
}
