package memory

import (
	"context"
	"sort"
	"strconv"

	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
)

const defaultPageSize = 50

// FindOpenByKey returns the open case for the key, or nil, nil when there is none.
func (s *Store) FindOpenByKey(ctx context.Context, tenant, key string) (*model.Case, error) {
	unlock := s.lock(ctx, false)
	defer unlock()
	id, ok := s.openByKey[openKey(tenant, key)]
	if !ok {
		return nil, nil
	}
	c, ok := s.cases[caseKey(tenant, id)]
	if !ok || !c.State.Open() {
		return nil, nil
	}
	return cloneCase(c), nil
}

// FindByID returns the case with this id in any tenant.
func (s *Store) FindByID(ctx context.Context, caseID string) (*model.Case, error) {
	unlock := s.lock(ctx, false)
	defer unlock()
	for _, c := range s.cases {
		if c.ID == caseID {
			return cloneCase(c), nil
		}
	}
	return nil, errs.CaseNotFound()
}

// Get returns the case or CASE_NOT_FOUND.
func (s *Store) Get(ctx context.Context, tenant, caseID string) (*model.Case, error) {
	unlock := s.lock(ctx, false)
	defer unlock()
	c, ok := s.cases[caseKey(tenant, caseID)]
	if !ok {
		return nil, errs.CaseNotFound()
	}
	return cloneCase(c), nil
}

// Save inserts or updates a case. A new row uses expectedVersion 0.
// A mismatch returns CASE_VERSION_CONFLICT. On success c.Version is incremented.
func (s *Store) Save(ctx context.Context, c *model.Case, expectedVersion int64) error {
	if c == nil || c.ID == "" || c.TenantID == "" {
		return errs.InvalidArgument("case id and tenant are required")
	}
	unlock := s.lock(ctx, true)
	defer unlock()
	key := caseKey(c.TenantID, c.ID)
	prev, exists := s.cases[key]
	if !exists {
		if expectedVersion != 0 {
			return errs.CaseVersionConflict()
		}
	} else if prev.Version != expectedVersion {
		return errs.CaseVersionConflict()
	}
	next := cloneCase(c)
	next.Version = expectedVersion + 1
	s.cases[key] = next
	okey := openKey(c.TenantID, c.CaseKey)
	prevOpen, hadOpen := s.openByKey[okey]
	if next.State.Open() {
		s.openByKey[okey] = c.ID
	} else if hadOpen && prevOpen == c.ID {
		delete(s.openByKey, okey)
	}
	c.Version = next.Version
	s.pushUndo(ctx, func() {
		if !exists {
			delete(s.cases, key)
		} else {
			s.cases[key] = prev
		}
		if hadOpen {
			s.openByKey[okey] = prevOpen
		} else {
			delete(s.openByKey, okey)
		}
	})
	return nil
}

// List returns cases for tenant, optionally filtered by state, ordered by id.
func (s *Store) List(ctx context.Context, tenant string, state model.CaseState, pageSize int, token string) ([]model.Case, string, error) {
	unlock := s.lock(ctx, false)
	defer unlock()
	if pageSize <= 0 {
		pageSize = defaultPageSize
	}
	offset := 0
	if token != "" {
		n, err := strconv.Atoi(token)
		if err != nil || n < 0 {
			return nil, "", errs.InvalidArgument("page token")
		}
		offset = n
	}
	var all []model.Case
	for _, c := range s.cases {
		if c.TenantID != tenant {
			continue
		}
		if state != "" && c.State != state {
			continue
		}
		all = append(all, *cloneCase(c))
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	if offset > len(all) {
		offset = len(all)
	}
	end := offset + pageSize
	if end > len(all) {
		end = len(all)
	}
	next := ""
	if end < len(all) {
		next = strconv.Itoa(end)
	}
	return all[offset:end], next, nil
}

// Seen is the idempotency log. It is a separate type because CaseRepo also has Get.
type Seen struct{ s *Store }

// Alerts returns the seen-log repository.
func (s *Store) Alerts() *Seen { return &Seen{s: s} }

// Get returns a previous ack.
func (s *Seen) Get(ctx context.Context, tenant, source, alertID string) (model.CaseAck, bool, error) {
	unlock := s.s.lock(ctx, false)
	defer unlock()
	ack, ok := s.s.seen[seenKey(tenant, source, alertID)]
	return ack, ok, nil
}

// Put stores an idempotency ack.
func (s *Seen) Put(ctx context.Context, tenant, source, alertID string, ack model.CaseAck) error {
	unlock := s.s.lock(ctx, true)
	defer unlock()
	key := seenKey(tenant, source, alertID)
	prev, existed := s.s.seen[key]
	s.s.seen[key] = ack
	s.s.pushUndo(ctx, func() {
		if !existed {
			delete(s.s.seen, key)
			return
		}
		s.s.seen[key] = prev
	})
	return nil
}

// NewCaseRepo returns a case repo backed by the store.
func NewCaseRepo(s *Store) *Store {
	return s
}
