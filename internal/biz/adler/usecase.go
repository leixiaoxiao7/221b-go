package adler

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/pkg/authz"
	"github.com/leixiaoxiao7/221b-go/internal/biz/casefeed"
	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

var allowedSources = map[string]struct{}{
	"core": {}, "screening": {}, "kyc": {}, "case_system": {}, "payment_message": {},
}

// Usecase opens and reads cases.
type Usecase struct {
	tx               TxManager
	cases            CaseRepo
	finder           CaseFinder
	seen             AlertSeenRepo
	feed             casefeed.EventStore
	project          Projector
	clock            model.Clock
	ids              model.IDGen
	delegationIssuer DelegationIssuer  // MCP token issuer
	taskPublisher    TaskPublisher     // RabbitMQ publisher
}

// DelegationIssuer issues MCP delegation tokens.
type DelegationIssuer interface {
	IssueMCPToken(tenantID, caseID string, toolWhitelist []string, expiry time.Duration) (string, error)
}

// TaskPublisher publishes investigation tasks to RabbitMQ.
type TaskPublisher interface {
	PublishTask(ctx context.Context, task interface{}) error
}

// New builds the adler usecase.
func New(tx TxManager, cases CaseRepo, finder CaseFinder, seen AlertSeenRepo, feed casefeed.EventStore, project Projector, clock model.Clock, ids model.IDGen) *Usecase {
	return &Usecase{tx: tx, cases: cases, finder: finder, seen: seen, feed: feed, project: project, clock: clock, ids: ids}
}

// WithTaskPublisher adds RabbitMQ task publisher to the usecase.
func (u *Usecase) WithTaskPublisher(publisher TaskPublisher) *Usecase {
	u.taskPublisher = publisher
	return u
}

// WithDelegationIssuer adds MCP token issuer to the usecase.
func (u *Usecase) WithDelegationIssuer(issuer DelegationIssuer) *Usecase {
	u.delegationIssuer = issuer
	return u
}

// OpenOrAppend validates, deduplicates, and then projects even when the alert was already seen.
func (u *Usecase) OpenOrAppend(ctx context.Context, a model.Alert) (model.CaseAck, error) {
	if err := validateAlert(a); err != nil {
		return model.CaseAck{}, err
	}
	var ack model.CaseAck
	var caseForTask *model.Case
	err := u.tx.InTx(ctx, func(ctx context.Context) error {
		prev, ok, err := u.seen.Get(ctx, a.TenantID, a.Source, a.AlertID)
		if err != nil {
			return err
		}
		if ok {
			ack = prev
			return nil
		}
		existing, err := u.cases.FindOpenByKey(ctx, a.TenantID, a.CaseKey)
		if err != nil {
			return err
		}
		now := u.clock.Now().UTC()
		evd := evidenceFromAlert(a, u.ids.New("ev"), now)
		sub, act := actor(ctx)
		created := existing == nil
		var c *model.Case
		if created {
			c = &model.Case{
				ID:        u.ids.New("case"),
				TenantID:  a.TenantID,
				CaseKey:   a.CaseKey,
				State:     model.StateNew,
				Evidence:  []model.Evidence{evd},
				CreatedAt: now,
				UpdatedAt: now,
			}
			if err := u.cases.Save(ctx, c, 0); err != nil {
				return err
			}
			if err := u.append(ctx, c, "case.created", sub, act, now, map[string]any{
				"case_key": a.CaseKey,
				"alert_id": a.AlertID,
			}); err != nil {
				return err
			}
		} else {
			c = existing
			c.Evidence = append(c.Evidence, evd)
			c.UpdatedAt = now
			if err := u.cases.Save(ctx, c, c.Version); err != nil {
				return err
			}
		}
		if err := u.append(ctx, c, "evidence.added", sub, act, now, map[string]any{
			"evidence_id": evd.ID,
			"kind":        evd.Kind,
			"status":      evd.Status,
		}); err != nil {
			return err
		}
		outcome := "appended"
		if created {
			outcome = "created"
		}
		ack = model.CaseAck{CaseID: c.ID, Outcome: outcome}
		// Store case for task publishing after transaction
		if created && c.State == model.StateNew {
			caseForTask = c
		}
		return u.seen.Put(ctx, a.TenantID, a.Source, a.AlertID, ack)
	})
	if err != nil {
		return model.CaseAck{}, err
	}

	// Publish RabbitMQ task after transaction succeeds
	if caseForTask != nil && u.taskPublisher != nil && u.delegationIssuer != nil {
		// Issue MCP Token
		mcpToken, err := u.delegationIssuer.IssueMCPToken(
			caseForTask.TenantID,
			caseForTask.ID,
			[]string{"get_case_detail", "list_alerts", "list_orders", "query_graph", "append_evidence"},
			10*time.Minute,
		)
		if err != nil {
			// Log error but don't fail the main flow
			// TODO: Add logger
		} else {
			// Create task message
			task := map[string]interface{}{
				"task_type":  "investigation.start",
				"tenant_id":  caseForTask.TenantID,
				"case_id":    caseForTask.ID,
				"mcp_token":  mcpToken,
				"payload":    map[string]interface{}{"alert_id": a.AlertID},
				"created_at": u.clock.Now().UTC().Format(time.RFC3339),
			}

			if err := u.taskPublisher.PublishTask(ctx, task); err != nil {
				// Log error but don't fail the main flow
				// TODO: Add logger
			}
		}
	}

	if u.project != nil {
		if perr := u.project.Project(ctx, a, ack.CaseID); perr != nil {
			return ack, perr
		}
	}
	return ack, nil
}

// Get loads a case by id and checks the caller.
func (u *Usecase) Get(ctx context.Context, caseID string) (*model.Case, error) {
	c, err := u.finder.FindByID(ctx, caseID)
	if err != nil {
		return nil, err
	}
	if err := authz.CanReadCase(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

// List returns one page of the tenant's cases.
func (u *Usecase) List(ctx context.Context, tenant string, state model.CaseState, pageSize int, token string) ([]model.Case, string, error) {
	return u.cases.List(ctx, tenant, state, pageSize, token)
}

// RegisterHitEvidence creates an evidence entry for a radix search hit.
func (u *Usecase) RegisterHitEvidence(ctx context.Context, tenant, caseID, hitID, sourceID string) (string, error) {
	var evidenceID string
	err := u.tx.InTx(ctx, func(ctx context.Context) error {
		c, err := u.cases.Get(ctx, tenant, caseID)
		if err != nil {
			return err
		}

		now := u.clock.Now().UTC()
		evidenceID = u.ids.New("ev")
		sub, act := actor(ctx)

		evd := model.Evidence{
			ID:    evidenceID,
			Kind:  "hit",
			RefID: sourceID,
			Summary: map[string]string{
				"hit_id": hitID,
				"source": "radix",
			},
			Status:    "retrieved",
			CreatedBy: createdBy(sub, act),
			CreatedAt: now,
		}

		c.Evidence = append(c.Evidence, evd)
		c.UpdatedAt = now

		if err := u.cases.Save(ctx, c, c.Version); err != nil {
			return err
		}

		return u.append(ctx, c, "evidence.added", sub, act, now, map[string]any{
			"evidence_id": evidenceID,
			"kind":        "hit",
			"status":      "retrieved",
		})
	})

	return evidenceID, err
}

// GetCase loads a case by tenant and id, checking authorization.
func (u *Usecase) GetCase(ctx context.Context, tenant, caseID string) (*model.Case, error) {
	c, err := u.cases.Get(ctx, tenant, caseID)
	if err != nil {
		return nil, err
	}
	if err := authz.CanReadCase(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

func (u *Usecase) append(ctx context.Context, c *model.Case, typ, sub, act string, at time.Time, payload map[string]any) error {
	return u.feed.Append(ctx, &model.Event{
		TenantID: c.TenantID,
		CaseID:   c.ID,
		Type:     typ,
		ActorSub: sub,
		ActorAct: act,
		Payload:  payload,
		At:       at,
	})
}

func validateAlert(a model.Alert) error {
	if strings.TrimSpace(a.TenantID) == "" || strings.TrimSpace(a.AlertID) == "" || strings.TrimSpace(a.CaseKey) == "" {
		return errs.InvalidAlert("alert is missing tenant, alert_id, or case_key")
	}
	if _, ok := allowedSources[a.Source]; !ok {
		return errs.InvalidAlert("alert source is empty or illegal")
	}
	return nil
}

func evidenceFromAlert(a model.Alert, id string, now time.Time) model.Evidence {
	return model.Evidence{
		ID:        id,
		Kind:      "alert",
		RefID:     a.AlertID,
		Summary:   summary(a),
		Status:    "ok",
		CreatedBy: "system",
		CreatedAt: now,
	}
}

func summary(a model.Alert) map[string]string {
	var names []string
	for _, sub := range a.Subjects {
		for _, n := range sub.Names {
			names = append(names, n.Lang+":"+n.Text)
		}
	}
	docs := make([]string, 0, len(a.Documents))
	for _, d := range a.Documents {
		docs = append(docs, d.DocID)
	}
	return map[string]string{
		"source":   a.Source,
		"subjects": strconv.Itoa(len(a.Subjects)),
		"txns":     strconv.Itoa(len(a.Txns)),
		"doc_ids":  strings.Join(docs, ","),
		"names":    strings.Join(names, ","),
	}
}

func actor(ctx context.Context) (string, string) {
	p, ok := principal.From(ctx)
	if !ok || p.Sub == "" {
		return "system", ""
	}
	return p.Sub, p.Act
}

func createdBy(sub, act string) string {
	if sub == "system" {
		return "system"
	}
	if act == "" {
		return "user:" + sub
	}
	return "agent:" + act + "(for user:" + sub + ")"
}
