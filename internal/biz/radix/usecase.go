package radix

import (
	"context"

	"github.com/leixiaoxiao7/221b-go/internal/pkg/authz"
	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

var allowedKinds = map[string]struct{}{
	"litigation": {}, "asset": {}, "company": {}, "pep": {}, "sanction": {}, "kyc": {},
}

type txManager interface {
	InTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type caseFinder interface {
	FindByID(ctx context.Context, caseID string) (*model.Case, error)
	Save(ctx context.Context, c *model.Case, expectedVersion int64) error
}

type eventAppender interface {
	Append(ctx context.Context, ev *model.Event) error
}

// Usecase searches the fixture and adopts hits as evidence.
type Usecase struct {
	src   Source
	tx    txManager
	cases caseFinder
	feed  eventAppender
	clock model.Clock
	ids   model.IDGen
}

// New builds the radix usecase.
func New(src Source, tx txManager, cases caseFinder, feed eventAppender, clock model.Clock, ids model.IDGen) *Usecase {
	return &Usecase{src: src, tx: tx, cases: cases, feed: feed, clock: clock, ids: ids}
}

// Search filters by the kind whitelist and the fixture.
func (u *Usecase) Search(ctx context.Context, q SearchQuery) ([]Hit, error) {
	for _, kind := range q.Kinds {
		if _, ok := allowedKinds[kind]; !ok {
			return nil, errs.InvalidArgument("kind is not allowed")
		}
	}
	if q.CaseID != "" {
		c, err := u.cases.FindByID(ctx, q.CaseID)
		if err != nil {
			return nil, err
		}
		if err := authz.CanReadCase(ctx, c); err != nil {
			return nil, err
		}
	}
	return u.src.Search(ctx, q)
}

// AdoptHit records a hit as adopted evidence.
func (u *Usecase) AdoptHit(ctx context.Context, caseID, hitID string) (model.Evidence, error) {
	hit, ok, err := u.src.Get(ctx, hitID)
	if err != nil {
		return model.Evidence{}, err
	}
	if !ok {
		return model.Evidence{}, errs.HitNotFound()
	}
	var saved model.Evidence
	err = u.tx.InTx(ctx, func(ctx context.Context) error {
		c, err := u.cases.FindByID(ctx, caseID)
		if err != nil {
			return err
		}
		if err := authz.CanReadCase(ctx, c); err != nil {
			return err
		}
		now := u.clock.Now().UTC()
		sub, act := actor(ctx)
		saved = model.Evidence{
			ID:     u.ids.New("ev"),
			Kind:   "hit",
			RefID:  hit.SourceID,
			Status: "adopted",
			Summary: map[string]string{
				"title":  hit.Title,
				"source": hit.Source,
			},
			CreatedBy: sub,
			CreatedAt: now,
		}
		c.Evidence = append(c.Evidence, saved)
		c.UpdatedAt = now
		if err := u.cases.Save(ctx, c, c.Version); err != nil {
			return err
		}
		return u.feed.Append(ctx, &model.Event{
			TenantID: c.TenantID,
			CaseID:   c.ID,
			Type:     "evidence.added",
			ActorSub: sub,
			ActorAct: act,
			At:       now,
			Payload: map[string]any{
				"evidence_id": saved.ID,
				"kind":        saved.Kind,
				"status":      saved.Status,
			},
		})
	})
	if err != nil {
		return model.Evidence{}, err
	}
	return saved, nil
}

func actor(ctx context.Context) (string, string) {
	p, ok := principal.From(ctx)
	if !ok || p.Sub == "" {
		return "system", ""
	}
	return p.Sub, p.Act
}
