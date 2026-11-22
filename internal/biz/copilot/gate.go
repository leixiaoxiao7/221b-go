package copilot

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
)

// GraphRepo provides graph queries.
type GraphRepo interface {
	EdgeByTxn(ctx context.Context, tenant, txnID string) (model.Edge, bool, error)
	CaseMembers(ctx context.Context, tenant, caseID string) ([]string, error)
}

// ClaimIssue describes a problem with a claim.
type ClaimIssue struct {
	ClaimIndex int
	Reason     string
	Detail     string
}

// FindingVerdict is the result of gate validation.
type FindingVerdict struct {
	Accepted bool
	Issues   []ClaimIssue
}

// Gate validates findings before accepting them.
type Gate struct {
	caseRepo   CaseRepo
	graphRepo  GraphRepo
	eventStore EventStore
	txm        TxManager
	clock      model.Clock
}

// NewGate builds a gate.
func NewGate(
	caseRepo CaseRepo,
	graphRepo GraphRepo,
	eventStore EventStore,
	txm TxManager,
	clock model.Clock,
) *Gate {
	return &Gate{
		caseRepo:   caseRepo,
		graphRepo:  graphRepo,
		eventStore: eventStore,
		txm:        txm,
		clock:      clock,
	}
}

var amountRegex = regexp.MustCompile(`(?i)\b(HKD|USD|CNY|THB)\s?([0-9][0-9,]*(?:\.[0-9]{1,2})?)`)

// ProposeFinding validates and accepts or rejects a finding.
func (g *Gate) ProposeFinding(ctx context.Context, tenant, caseID string, finding model.Finding) (FindingVerdict, error) {
	cs, err := g.caseRepo.Get(ctx, tenant, caseID)
	if err != nil {
		return FindingVerdict{}, err
	}

	if cs.State != model.StateInvestigating {
		return FindingVerdict{}, errs.ErrIllegalStateTransition
	}

	// Get case members for validation
	members, err := g.graphRepo.CaseMembers(ctx, tenant, caseID)
	if err != nil {
		return FindingVerdict{}, err
	}
	memberSet := make(map[string]bool)
	for _, m := range members {
		memberSet[m] = true
	}

	// Build evidence set
	evidenceSet := make(map[string]bool)
	for _, ev := range cs.Evidence {
		if ev.Status == "retrieved" || ev.Status == "adopted" || ev.Status == "ok" {
			evidenceSet[ev.ID] = true
		}
	}

	var issues []ClaimIssue

	for i, claim := range finding.Claims {
		// Check uncited
		if len(claim.Refs) == 0 {
			issues = append(issues, ClaimIssue{
				ClaimIndex: i,
				Reason:     "CLAIM_UNCITED",
				Detail:     "",
			})
			continue
		}

		// Check refs exist in case
		refNotFound := false
		var txnAmounts []int64
		var txnCurrency string
		for _, ref := range claim.Refs {
			switch ref.Kind {
			case "TXN":
				edge, ok, err := g.graphRepo.EdgeByTxn(ctx, tenant, ref.ID)
				if err != nil {
					return FindingVerdict{}, err
				}
				if !ok {
					issues = append(issues, ClaimIssue{
						ClaimIndex: i,
						Reason:     "CLAIM_REF_NOT_IN_CASE",
						Detail:     fmt.Sprintf("TXN:%s", ref.ID),
					})
					refNotFound = true
					break
				}
				// Check that at least one end is a case member
				if !memberSet[edge.From] && !memberSet[edge.To] {
					issues = append(issues, ClaimIssue{
						ClaimIndex: i,
						Reason:     "CLAIM_REF_NOT_IN_CASE",
						Detail:     fmt.Sprintf("TXN:%s", ref.ID),
					})
					refNotFound = true
					break
				}
				txnAmounts = append(txnAmounts, edge.AmountMinor)
				if txnCurrency == "" {
					txnCurrency = edge.Currency
				}

			case "NODE":
				if !memberSet[ref.ID] {
					issues = append(issues, ClaimIssue{
						ClaimIndex: i,
						Reason:     "CLAIM_REF_NOT_IN_CASE",
						Detail:     fmt.Sprintf("NODE:%s", ref.ID),
					})
					refNotFound = true
					break
				}

			case "EVIDENCE":
				if !evidenceSet[ref.ID] {
					issues = append(issues, ClaimIssue{
						ClaimIndex: i,
						Reason:     "CLAIM_REF_NOT_IN_CASE",
						Detail:     fmt.Sprintf("EVIDENCE:%s", ref.ID),
					})
					refNotFound = true
					break
				}
			}
		}

		if refNotFound {
			continue
		}

		// Check amount matching
		if len(txnAmounts) > 0 {
			matches := amountRegex.FindAllStringSubmatch(claim.Text, -1)
			for _, match := range matches {
				currency := match[1]
				amountStr := strings.ReplaceAll(match[2], ",", "")
				amountFloat, err := strconv.ParseFloat(amountStr, 64)
				if err != nil {
					continue
				}
				amountMinor := int64(amountFloat * 100)

				// Check if this amount matches any individual txn or the sum
				foundMatch := false
				var sum int64
				for _, amt := range txnAmounts {
					if amt == amountMinor {
						foundMatch = true
						break
					}
					sum += amt
				}
				if !foundMatch && sum == amountMinor {
					foundMatch = true
				}

				// Check currency match
				if strings.EqualFold(currency, txnCurrency) && !foundMatch {
					issues = append(issues, ClaimIssue{
						ClaimIndex: i,
						Reason:     "CLAIM_AMOUNT_MISMATCH",
						Detail:     fmt.Sprintf("%s %s", currency, match[2]),
					})
					break
				} else if !strings.EqualFold(currency, txnCurrency) {
					issues = append(issues, ClaimIssue{
						ClaimIndex: i,
						Reason:     "CLAIM_AMOUNT_MISMATCH",
						Detail:     fmt.Sprintf("%s %s", currency, match[2]),
					})
					break
				}
			}
		}
	}

	verdict := FindingVerdict{
		Accepted: len(issues) == 0,
		Issues:   issues,
	}

	// Apply result
	now := g.clock.Now()
	if verdict.Accepted {
		err = g.txm.InTx(ctx, func(txCtx context.Context) error {
			cs.Finding = &finding
			cs.State = model.StatePendingReview
			cs.UpdatedAt = now
			if err := g.caseRepo.Save(txCtx, cs, cs.Version); err != nil {
				return err
			}
			return g.eventStore.Append(txCtx, &model.Event{
				TenantID: tenant,
				CaseID:   caseID,
				Type:     "finding.accepted",
				ActorSub: "system",
				ActorAct: "",
				Payload: map[string]any{
					"run_id":       finding.RunID,
					"claims_count": len(finding.Claims),
				},
				Ephemeral: false,
				At:        now,
			})
		})
		if err != nil {
			return FindingVerdict{}, err
		}
	} else {
		// Rejected - just log event, don't change state
		err = g.txm.InTx(ctx, func(txCtx context.Context) error {
			issueData := make([]map[string]any, len(issues))
			for i, iss := range issues {
				issueData[i] = map[string]any{
					"claim_index": iss.ClaimIndex,
					"reason":      iss.Reason,
					"detail":      iss.Detail,
				}
			}
			return g.eventStore.Append(txCtx, &model.Event{
				TenantID: tenant,
				CaseID:   caseID,
				Type:     "finding.rejected",
				ActorSub: "system",
				ActorAct: "",
				Payload: map[string]any{
					"run_id": finding.RunID,
					"issues": issueData,
				},
				Ephemeral: false,
				At:        now,
			})
		})
		if err != nil {
			return FindingVerdict{}, err
		}
	}

	return verdict, nil
}
