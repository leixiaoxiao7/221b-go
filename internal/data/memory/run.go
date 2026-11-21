package memory

import (
	"context"
	"sync"

	"github.com/yourname/b221/internal/biz/copilot"
	"github.com/yourname/b221/internal/biz/errs"
	"github.com/yourname/b221/internal/biz/model"
)

// RunRepo is an in-memory run repository.
type RunRepo struct {
	mu   *sync.RWMutex
	runs map[string]*model.AgentRun // runID -> run
	caseRuns map[string]*model.AgentRun // caseID -> active run
}

// NewRunRepo builds a run repo.
func NewRunRepo(store *Store) copilot.RunRepo {
	return &RunRepo{
		mu:       store.mu,
		runs:     make(map[string]*model.AgentRun),
		caseRuns: make(map[string]*model.AgentRun),
	}
}

// ActiveByCase finds an active run for a case.
func (r *RunRepo) ActiveByCase(ctx context.Context, tenant, caseID string) (*model.AgentRun, error) {
	tx := getTx(ctx)
	if tx == nil {
		r.mu.RLock()
		defer r.mu.RUnlock()
	}

	run, ok := r.caseRuns[caseID]
	if !ok {
		return nil, errs.ErrCaseNotFound
	}
	if run.Status != "accepted" && run.Status != "running" {
		return nil, errs.ErrCaseNotFound
	}

	clone := *run
	return &clone, nil
}

// Get retrieves a run by ID.
func (r *RunRepo) Get(ctx context.Context, runID string) (*model.AgentRun, error) {
	tx := getTx(ctx)
	if tx == nil {
		r.mu.RLock()
		defer r.mu.RUnlock()
	}

	run, ok := r.runs[runID]
	if !ok {
		return nil, errs.ErrCaseNotFound // VERIFY: should be a run-not-found error?
	}

	clone := *run
	return &clone, nil
}

// Save creates or updates a run.
func (r *RunRepo) Save(ctx context.Context, run *model.AgentRun) error {
	tx := getTx(ctx)
	if tx == nil {
		r.mu.Lock()
		defer r.mu.Unlock()
	}

	old, exists := r.runs[run.RunID]
	clone := *run
	r.runs[run.RunID] = &clone

	if run.Status == "accepted" || run.Status == "running" {
		r.caseRuns[run.CaseID] = &clone
	} else if run.Status == "completed" || run.Status == "failed" {
		delete(r.caseRuns, run.CaseID)
	}

	if tx != nil {
		tx.addUndo(func() {
			if exists {
				r.runs[run.RunID] = old
				if old.Status == "accepted" || old.Status == "running" {
					r.caseRuns[old.CaseID] = old
				} else {
					delete(r.caseRuns, old.CaseID)
				}
			} else {
				delete(r.runs, run.RunID)
				delete(r.caseRuns, run.CaseID)
			}
		})
	}

	return nil
}
