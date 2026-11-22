package memory

import (
	"context"

	"github.com/leixiaoxiao7/221b-go/internal/biz/copilot"
	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
)

// runRepo wraps Store to implement copilot.RunRepo.
type runRepo struct {
	s *Store
}

// NewRunRepo returns a run repo backed by the store.
func NewRunRepo(store *Store) copilot.RunRepo {
	return &runRepo{s: store}
}

// ActiveByCase finds an active run for a case.
func (r *runRepo) ActiveByCase(ctx context.Context, tenant, caseID string) (*model.AgentRun, error) {
	unlock := r.s.lock(ctx, false)
	defer unlock()

	run, ok := r.s.caseRuns[caseID]
	if !ok {
		return nil, errs.CaseNotFound()
	}
	if run.Status != "accepted" && run.Status != "running" {
		return nil, errs.CaseNotFound()
	}

	clone := *run
	return &clone, nil
}

// Get retrieves a run by ID.
func (r *runRepo) Get(ctx context.Context, runID string) (*model.AgentRun, error) {
	unlock := r.s.lock(ctx, false)
	defer unlock()

	run, ok := r.s.runs[runID]
	if !ok {
		return nil, errs.CaseNotFound() // VERIFY: should be a run-not-found error?
	}

	clone := *run
	return &clone, nil
}

// Save creates or updates a run.
func (r *runRepo) Save(ctx context.Context, run *model.AgentRun) error {
	unlock := r.s.lock(ctx, true)
	defer unlock()

	tx := txFrom(ctx)
	old, exists := r.s.runs[run.RunID]
	clone := *run
	r.s.runs[run.RunID] = &clone

	if run.Status == "accepted" || run.Status == "running" {
		r.s.caseRuns[run.CaseID] = &clone
	} else if run.Status == "completed" || run.Status == "failed" {
		delete(r.s.caseRuns, run.CaseID)
	}

	if tx != nil {
		oldCopy := old
		runID := run.RunID
		caseID := run.CaseID
		tx.undo = append(tx.undo, func() {
			if exists {
				r.s.runs[runID] = oldCopy
				if oldCopy != nil && (oldCopy.Status == "accepted" || oldCopy.Status == "running") {
					r.s.caseRuns[oldCopy.CaseID] = oldCopy
				} else {
					delete(r.s.caseRuns, caseID)
				}
			} else {
				delete(r.s.runs, runID)
				delete(r.s.caseRuns, caseID)
			}
		})
	}

	return nil
}
