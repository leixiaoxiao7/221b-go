package mcphandler

import (
	"context"
	"fmt"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/biz/adler"
	"github.com/leixiaoxiao7/221b-go/internal/biz/copilot"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/biz/observation"
	"github.com/leixiaoxiao7/221b-go/internal/biz/radix"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

// Tools provides MCP tool implementations.
type Tools struct {
	adler       *adler.Usecase
	observation *observation.Usecase
	radix       *radix.Usecase
	gate        *copilot.Gate
	eventStore  copilot.EventStore
	clock       model.Clock
}

// NewTools builds the MCP tools handler.
func NewTools(
	adlerUC *adler.Usecase,
	observationUC *observation.Usecase,
	radixUC *radix.Usecase,
	gate *copilot.Gate,
	eventStore copilot.EventStore,
	clock model.Clock,
) *Tools {
	return &Tools{
		adler:       adlerUC,
		observation: observationUC,
		radix:       radixUC,
		gate:        gate,
		eventStore:  eventStore,
		clock:       clock,
	}
}

// GetCaseBriefInput is the input for get_case_brief.
type GetCaseBriefInput struct {
	CaseID string `json:"case_id"`
}

// GetCaseBriefOutput is the output for get_case_brief.
type GetCaseBriefOutput struct {
	CaseID   string              `json:"case_id"`
	State    string              `json:"state"`
	Evidence []EvidenceBrief     `json:"evidence"`
	Members  []NodeBrief         `json:"members"`
}

type EvidenceBrief struct {
	ID      string            `json:"id"`
	Kind    string            `json:"kind"`
	Status  string            `json:"status"`
	Summary map[string]string `json:"summary"`
}

type NodeBrief struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

// GetCaseBrief implements the get_case_brief tool.
func (t *Tools) GetCaseBrief(ctx context.Context, input GetCaseBriefInput) (*GetCaseBriefOutput, error) {
	p, _ := principal.From(ctx)

	// Log tool call
	t.logToolCall(ctx, p, "get_case_brief", input.CaseID, true, "")

	cs, err := t.adler.GetCase(ctx, p.Tenant, input.CaseID)
	if err != nil {
		t.logToolCall(ctx, p, "get_case_brief", input.CaseID, false, err.Error())
		return nil, err
	}

	output := &GetCaseBriefOutput{
		CaseID:   cs.ID,
		State:    string(cs.State),
		Evidence: make([]EvidenceBrief, len(cs.Evidence)),
	}

	for i, ev := range cs.Evidence {
		output.Evidence[i] = EvidenceBrief{
			ID:      ev.ID,
			Kind:    ev.Kind,
			Status:  ev.Status,
			Summary: ev.Summary,
		}
	}

	// Get case members
	members, err := t.observation.GetCaseMembers(ctx, p.Tenant, input.CaseID)
	if err != nil {
		return nil, err
	}

	output.Members = make([]NodeBrief, len(members))
	for i, m := range members {
		output.Members[i] = NodeBrief{
			ID:    m.ID,
			Kind:  m.Kind,
			Label: m.Label,
		}
	}

	return output, nil
}

// ExpandNeighborhoodInput is the input for expand_neighborhood.
type ExpandNeighborhoodInput struct {
	CaseID   string  `json:"case_id"`
	NodeID   *string `json:"node_id,omitempty"`
	MaxHops  *int32  `json:"max_hops,omitempty"`
}

// ExpandNeighborhoodOutput is the output for expand_neighborhood.
type ExpandNeighborhoodOutput struct {
	Nodes     []NodeDetail `json:"nodes"`
	Edges     []EdgeDetail `json:"edges"`
	Truncated bool         `json:"truncated"`
}

type NodeDetail struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

type EdgeDetail struct {
	ID          string  `json:"id"`
	Kind        string  `json:"kind"`
	From        string  `json:"from"`
	To          string  `json:"to"`
	TxnID       *string `json:"txn_id,omitempty"`
	AmountMinor *int64  `json:"amount_minor,omitempty"`
	Currency    *string `json:"currency,omitempty"`
	BookedAt    *string `json:"booked_at,omitempty"`
}

// ExpandNeighborhood implements the expand_neighborhood tool.
func (t *Tools) ExpandNeighborhood(ctx context.Context, input ExpandNeighborhoodInput) (*ExpandNeighborhoodOutput, error) {
	p, _ := principal.From(ctx)

	t.logToolCall(ctx, p, "expand_neighborhood", input.CaseID, true, "")

	centerNode := ""
	if input.NodeID != nil {
		centerNode = *input.NodeID
	}

	maxHops := 1
	if input.MaxHops != nil {
		maxHops = int(*input.MaxHops)
	}

	graph, err := t.observation.GetGraph(ctx, input.CaseID, centerNode, maxHops)
	if err != nil {
		t.logToolCall(ctx, p, "expand_neighborhood", input.CaseID, false, err.Error())
		return nil, err
	}

	output := &ExpandNeighborhoodOutput{
		Nodes:     make([]NodeDetail, len(graph.Nodes)),
		Edges:     make([]EdgeDetail, len(graph.Edges)),
		Truncated: graph.Truncated,
	}

	for i, n := range graph.Nodes {
		output.Nodes[i] = NodeDetail{
			ID:    n.ID,
			Kind:  n.Kind,
			Label: n.Label,
		}
	}

	for i, e := range graph.Edges {
		ed := EdgeDetail{
			ID:   e.ID,
			Kind: e.Kind,
			From: e.From,
			To:   e.To,
		}
		if e.TxnID != "" {
			ed.TxnID = &e.TxnID
			ed.AmountMinor = &e.AmountMinor
			ed.Currency = &e.Currency
			booked := e.BookedAt.Format("2006-01-02T15:04:05Z07:00")
			ed.BookedAt = &booked
		}
		output.Edges[i] = ed
	}

	return output, nil
}

// TraceFundsInput is the input for trace_funds.
type TraceFundsInput struct {
	CaseID        string  `json:"case_id"`
	FromAccount   string  `json:"from_account"`
	ToAccount     *string `json:"to_account,omitempty"`
	Since         string  `json:"since"`
	Until         string  `json:"until"`
	MinAmountMinor *int64  `json:"min_amount_minor,omitempty"`
	MaxHops       *int32  `json:"max_hops,omitempty"`
	MaxPaths      *int32  `json:"max_paths,omitempty"`
}

// TraceFundsOutput is the output for trace_funds.
type TraceFundsOutput struct {
	Paths     []PathDetail `json:"paths"`
	Truncated bool         `json:"truncated"`
}

type PathDetail struct {
	NodeIDs []string `json:"node_ids"`
	TxnIDs  []string `json:"txn_ids"`
}

// TraceFunds implements the trace_funds tool.
func (t *Tools) TraceFunds(ctx context.Context, input TraceFundsInput) (*TraceFundsOutput, error) {
	p, _ := principal.From(ctx)

	t.logToolCall(ctx, p, "trace_funds", input.CaseID, true, "")

	// Parse timestamps
	since, err := time.Parse(time.RFC3339, input.Since)
	if err != nil {
		t.logToolCall(ctx, p, "trace_funds", input.CaseID, false, "invalid since timestamp")
		return nil, err
	}

	until, err := time.Parse(time.RFC3339, input.Until)
	if err != nil {
		t.logToolCall(ctx, p, "trace_funds", input.CaseID, false, "invalid until timestamp")
		return nil, err
	}

	toAccount := ""
	if input.ToAccount != nil {
		toAccount = *input.ToAccount
	}

	minAmount := int64(0)
	if input.MinAmountMinor != nil {
		minAmount = *input.MinAmountMinor
	}

	maxHops := 4 // default
	if input.MaxHops != nil {
		maxHops = int(*input.MaxHops)
	}

	maxPaths := 10 // default
	if input.MaxPaths != nil {
		maxPaths = int(*input.MaxPaths)
	}

	query := observation.TraceQuery{
		CaseID:      input.CaseID,
		FromAccount: input.FromAccount,
		ToAccount:   toAccount,
		Since:       since,
		Until:       until,
		MinAmount:   minAmount,
		Currency:    "HKD", // TODO: get from input?
		MaxHops:     maxHops,
		MaxPaths:    maxPaths,
	}

	result, err := t.observation.Trace(ctx, query)
	if err != nil {
		t.logToolCall(ctx, p, "trace_funds", input.CaseID, false, err.Error())
		return nil, err
	}

	output := &TraceFundsOutput{
		Paths:     make([]PathDetail, len(result.Paths)),
		Truncated: result.Truncated,
	}

	for i, path := range result.Paths {
		output.Paths[i] = PathDetail{
			NodeIDs: path.NodeIDs,
			TxnIDs:  path.TxnIDs,
		}
	}

	return output, nil
}

// RadixSearchInput is the input for radix_search.
type RadixSearchInput struct {
	CaseID   string   `json:"case_id"`
	Name     string   `json:"name"`
	NameLang *string  `json:"name_lang,omitempty"`
	Kinds    []string `json:"kinds"`
}

// RadixSearchOutput is the output for radix_search.
type RadixSearchOutput struct {
	Hits []HitWithEvidence `json:"hits"`
}

type HitWithEvidence struct {
	HitID       string `json:"hit_id"`
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Date        string `json:"date"`
	Counterparty string `json:"counterparty"`
	Relation    string `json:"relation"`
	Source      string `json:"source"`
	SourceID    string `json:"source_id"`
	EvidenceID  string `json:"evidence_id"`
}

// RadixSearch implements the radix_search tool.
func (t *Tools) RadixSearch(ctx context.Context, input RadixSearchInput) (*RadixSearchOutput, error) {
	p, _ := principal.From(ctx)

	t.logToolCall(ctx, p, "radix_search", input.CaseID, true, "")

	nameLang := "en"
	if input.NameLang != nil {
		nameLang = *input.NameLang
	}

	query := radix.SearchQuery{
		CaseID:   input.CaseID,
		Name:     input.Name,
		NameLang: nameLang,
		Kinds:    input.Kinds,
	}

	hits, err := t.radix.Search(ctx, query)
	if err != nil {
		t.logToolCall(ctx, p, "radix_search", input.CaseID, false, err.Error())
		return nil, err
	}

	output := &RadixSearchOutput{
		Hits: make([]HitWithEvidence, len(hits)),
	}

	for i, hit := range hits {
		// Auto-register evidence
		evidenceID, err := t.adler.RegisterHitEvidence(ctx, p.Tenant, input.CaseID, hit.HitID, hit.SourceID)
		if err != nil {
			return nil, err
		}

		output.Hits[i] = HitWithEvidence{
			HitID:        hit.HitID,
			Kind:         hit.Kind,
			Title:        hit.Title,
			Date:         hit.Date,
			Counterparty: hit.Counterparty,
			Relation:     hit.Relation,
			Source:       hit.Source,
			SourceID:     hit.SourceID,
			EvidenceID:   evidenceID,
		}
	}

	return output, nil
}

// ProposeFindingInput is the input for propose_finding.
type ProposeFindingInput struct {
	CaseID        string       `json:"case_id"`
	Typology      string       `json:"typology"`
	Claims        []ClaimInput `json:"claims"`
	ReportDraftMD *string      `json:"report_draft_md,omitempty"`
}

type ClaimInput struct {
	Text string     `json:"text"`
	Refs []RefInput `json:"refs"`
}

type RefInput struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// ProposeFindingOutput is the output for propose_finding.
type ProposeFindingOutput struct {
	Accepted bool         `json:"accepted"`
	Issues   []IssueDetail `json:"issues,omitempty"`
}

type IssueDetail struct {
	ClaimIndex int    `json:"claim_index"`
	Reason     string `json:"reason"`
	Detail     string `json:"detail"`
}

// ProposeFinding implements the propose_finding tool.
func (t *Tools) ProposeFinding(ctx context.Context, input ProposeFindingInput) (*ProposeFindingOutput, error) {
	p, _ := principal.From(ctx)
	runID, _ := principal.RunIDFrom(ctx) // VERIFY: need to add this helper

	t.logToolCall(ctx, p, "propose_finding", input.CaseID, true, "")

	// Convert input to model.Finding
	finding := model.Finding{
		RunID:    runID,
		Typology: input.Typology,
		Claims:   make([]model.Claim, len(input.Claims)),
	}
	if input.ReportDraftMD != nil {
		finding.ReportDraftMD = *input.ReportDraftMD
	}

	for i, claim := range input.Claims {
		finding.Claims[i] = model.Claim{
			Text: claim.Text,
			Refs: make([]model.Ref, len(claim.Refs)),
		}
		for j, ref := range claim.Refs {
			finding.Claims[i].Refs[j] = model.Ref{
				Kind: ref.Kind,
				ID:   ref.ID,
			}
		}
	}

	verdict, err := t.gate.ProposeFinding(ctx, p.Tenant, input.CaseID, finding)
	if err != nil {
		t.logToolCall(ctx, p, "propose_finding", input.CaseID, false, err.Error())
		return nil, err
	}

	output := &ProposeFindingOutput{
		Accepted: verdict.Accepted,
		Issues:   make([]IssueDetail, len(verdict.Issues)),
	}

	for i, iss := range verdict.Issues {
		output.Issues[i] = IssueDetail{
			ClaimIndex: iss.ClaimIndex,
			Reason:     iss.Reason,
			Detail:     iss.Detail,
		}
	}

	return output, nil
}

func (t *Tools) logToolCall(ctx context.Context, p principal.Principal, tool, caseID string, ok bool, reason string) {
	// TODO: Extract args digest
	argsDigest := fmt.Sprintf("%s:%s", tool, caseID)

	_ = t.eventStore.Append(ctx, &model.Event{
		TenantID: p.Tenant,
		CaseID:   caseID,
		Type:     "agent.tool_called",
		ActorSub: p.Sub,
		ActorAct: p.Act,
		Payload: map[string]any{
			"tool":         tool,
			"args_digest":  argsDigest,
			"ok":           ok,
			"reason":       reason,
		},
		Ephemeral: false,
		At:        t.clock.Now(),
	})
}
