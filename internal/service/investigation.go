package service

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	v1 "github.com/leixiaoxiao7/221b-go/api/b221/v1"
	"github.com/leixiaoxiao7/221b-go/internal/biz/adler"
	"github.com/leixiaoxiao7/221b-go/internal/biz/casefeed"
	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/biz/observation"
	"github.com/leixiaoxiao7/221b-go/internal/biz/radix"
	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/authz"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"

	"google.golang.org/protobuf/types/known/timestamppb"
)

// GraphSource serves a whole case subgraph. The Neo4j client implements it;
// a nil source keeps GetGraph on the PostgreSQL BFS.
type GraphSource interface {
	CaseGraph(ctx context.Context, tenantID, caseID string) ([]model.Node, []model.Edge, bool, error)
}

// InvestigationService adapts the M1 usecases. Later RPCs stay unimplemented.
type InvestigationService struct {
	v1.UnimplementedInvestigationServer
	adler    *adler.Usecase
	obs      *observation.Usecase
	radix    *radix.Usecase
	verifier *casefeed.AuditVerifier
	cases    model.BusinessCaseRepo
	events   casefeed.EventStore
	data     *data.Data // For direct queries

	graphSource GraphSource
}

// NewInvestigationService returns the transport adapter.
func NewInvestigationService(a *adler.Usecase, o *observation.Usecase, r *radix.Usecase, v *casefeed.AuditVerifier) *InvestigationService {
	return &InvestigationService{adler: a, obs: o, radix: r, verifier: v}
}

// NewPostgresInvestigationService serves case reads and writes from PostgreSQL.
func NewPostgresInvestigationService(cases model.BusinessCaseRepo) *InvestigationService {
	return &InvestigationService{cases: cases}
}

// WithData adds database access for alerts/evidences queries.
func (s *InvestigationService) WithData(d *data.Data) *InvestigationService {
	s.data = d
	return s
}

// WithCases serves ListCases and GetCase from the live cases table.
func (s *InvestigationService) WithCases(cases model.BusinessCaseRepo) *InvestigationService {
	s.cases = cases
	return s
}

// WithEvents serves WatchCase from the live audit_events table.
func (s *InvestigationService) WithEvents(events casefeed.EventStore) *InvestigationService {
	s.events = events
	return s
}

// WithGraphSource prefers the Neo4j graph for GetGraph; nil keeps PG.
func (s *InvestigationService) WithGraphSource(src GraphSource) *InvestigationService {
	s.graphSource = src
	return s
}

func (s *InvestigationService) OpenOrAppend(ctx context.Context, req *v1.OpenOrAppendRequest) (*v1.CaseAck, error) {
	if err := authz.RequireRole(ctx, "ingestor"); err != nil {
		return nil, err
	}
	p, _ := principal.From(ctx)
	alert := alertFromProto(req.GetAlert())
	if p.Tenant != "" && alert.TenantID != p.Tenant {
		return nil, authz.CanReadCase(ctx, &model.Case{ID: "", TenantID: alert.TenantID})
	}
	ack, err := s.adler.OpenOrAppend(ctx, alert)
	if err != nil && ack.CaseID == "" {
		return nil, err
	}
	out := &v1.CaseAck{CaseId: ack.CaseID, Outcome: ack.Outcome}
	return out, err
}

func (s *InvestigationService) GetCase(ctx context.Context, req *v1.GetCaseRequest) (*v1.Case, error) {
	if err := authz.RequireRole(ctx, "analyst", "mlro", "external_client", "supervisor"); err != nil {
		return nil, err
	}
	if s.cases != nil {
		c, err := s.cases.GetByID(ctx, req.GetCaseId())
		if err != nil {
			return nil, err
		}
		out := businessCaseToProto(c)
		evs, err := s.cases.ListEvidenceByCase(ctx, req.GetCaseId())
		if err != nil {
			return nil, err
		}
		for _, ev := range evs {
			out.Evidence = append(out.Evidence, evidenceToProto(ev))
		}
		return out, nil
	}
	c, err := s.adler.Get(ctx, req.GetCaseId())
	if err != nil {
		return nil, err
	}
	return caseToProto(c), nil
}

func (s *InvestigationService) ListCases(ctx context.Context, req *v1.ListCasesRequest) (*v1.ListCasesResponse, error) {
	if err := authz.RequireRole(ctx, "analyst", "mlro", "external_client", "supervisor"); err != nil {
		return nil, err
	}
	p, _ := principal.From(ctx)
	if s.cases != nil {
		offset := 0
		if req.GetPageToken() != "" {
			n, err := strconv.Atoi(req.GetPageToken())
			if err != nil || n < 0 {
				return nil, errs.InvalidArgument("page_token")
			}
			offset = n
		}
		limit := int(req.GetPageSize())
		if limit <= 0 || limit > 200 {
			limit = 50
		}
		tenant := p.Tenant
		if p.Has("supervisor") {
			// 全租户列表；RLS 以 app.cross_tenant 放行跨租户行。
			tenant = ""
		}
		rows, err := s.cases.List(ctx, tenant, dbStateFilter(req.GetState()), offset, limit)
		if err != nil {
			return nil, err
		}
		out := &v1.ListCasesResponse{Cases: make([]*v1.Case, 0, len(rows))}
		if len(rows) == limit {
			out.NextPageToken = strconv.Itoa(offset + limit)
		}
		for _, row := range rows {
			out.Cases = append(out.Cases, businessCaseToProto(row))
		}
		return out, nil
	}
	cases, next, err := s.adler.List(ctx, p.Tenant, stateFromProto(req.GetState()), int(req.GetPageSize()), req.GetPageToken())
	if err != nil {
		return nil, err
	}
	out := &v1.ListCasesResponse{NextPageToken: next, Cases: make([]*v1.Case, 0, len(cases))}
	for i := range cases {
		out.Cases = append(out.Cases, caseToProto(&cases[i]))
	}
	return out, nil
}

func (s *InvestigationService) GetGraph(ctx context.Context, req *v1.GetGraphRequest) (*v1.Graph, error) {
	if err := authz.RequireRole(ctx, "analyst", "mlro", "external_client", "supervisor"); err != nil {
		return nil, err
	}
	// Neo4j 优先：返回案件整图。权限/案件错误直接透出；只有图源故障才回落 PG BFS。
	if s.graphSource != nil && s.cases != nil {
		out, fallback, err := s.graphFromSource(ctx, req)
		if !fallback {
			if err != nil {
				return nil, err
			}
			return out, nil
		}
		// fallback=true：图源故障，走下方 PG BFS。
	}
	g, err := s.obs.GetGraph(ctx, req.GetCaseId(), req.GetCenterNodeId(), int(req.GetMaxHops()))
	if err != nil {
		return nil, err
	}
	out := &v1.Graph{CaseId: req.GetCaseId(), Truncated: g.Truncated}
	for _, n := range g.Nodes {
		out.Nodes = append(out.Nodes, &v1.Node{Id: n.ID, Kind: n.Kind, Label: n.Label, Attrs: n.Attrs})
	}
	for _, e := range g.Edges {
		out.Edges = append(out.Edges, edgeToProto(e))
	}
	return out, nil
}

// graphFromSource serves GetGraph from the Neo4j graph source. maxHops is
// not applied: the source returns the whole case subgraph, which matches the
// PG BFS neighborhood for case-scoped data. fallback=true marks a graph
// source failure; authz and case-lookup errors are returned to the caller.
func (s *InvestigationService) graphFromSource(ctx context.Context, req *v1.GetGraphRequest) (*v1.Graph, bool, error) {
	bc, err := s.cases.GetByID(ctx, req.GetCaseId())
	if err != nil {
		return nil, false, err
	}
	if err := authz.CanReadCase(ctx, &model.Case{ID: bc.CaseID, TenantID: bc.TenantID}); err != nil {
		return nil, false, err
	}
	nodes, edges, truncated, err := s.graphSource.CaseGraph(ctx, bc.TenantID, bc.CaseID)
	if err != nil {
		return nil, true, err
	}
	out := &v1.Graph{CaseId: req.GetCaseId(), Truncated: truncated}
	for _, n := range nodes {
		out.Nodes = append(out.Nodes, &v1.Node{Id: n.ID, Kind: n.Kind, Label: n.Label, Attrs: n.Attrs})
	}
	for _, e := range edges {
		out.Edges = append(out.Edges, edgeToProto(e))
	}
	return out, false, nil
}

func (s *InvestigationService) TraceFunds(ctx context.Context, req *v1.TraceFundsRequest) (*v1.TraceFundsResponse, error) {
	if err := authz.RequireRole(ctx, "analyst", "mlro"); err != nil {
		return nil, err
	}
	res, err := s.obs.Trace(ctx, observation.TraceQuery{
		CaseID:      req.GetCaseId(),
		FromAccount: req.GetFromAccount(),
		ToAccount:   req.GetToAccount(),
		Since:       ts(req.GetSince()),
		Until:       ts(req.GetUntil()),
		MinAmount:   req.GetMinAmountMinor(),
		Currency:    req.GetCurrency(),
		MaxHops:     int(req.GetMaxHops()),
		MaxPaths:    int(req.GetMaxPaths()),
	})
	if err != nil {
		return nil, err
	}
	out := &v1.TraceFundsResponse{Truncated: res.Truncated}
	for _, p := range res.Paths {
		out.Paths = append(out.Paths, &v1.Path{NodeIds: p.NodeIDs, EdgeIds: p.EdgeIDs, TxnIds: p.TxnIDs})
	}
	return out, nil
}

func (s *InvestigationService) Search(ctx context.Context, req *v1.SearchRequest) (*v1.SearchResult, error) {
	if err := authz.RequireRole(ctx, "analyst", "mlro", "supervisor"); err != nil {
		return nil, err
	}
	hits, err := s.radix.Search(ctx, radix.SearchQuery{
		CaseID:    req.GetCaseId(),
		Name:      req.GetName(),
		NameLang:  req.GetNameLang(),
		IDNoHash:  req.GetIdNoHash(),
		CompanyNo: req.GetCompanyNo(),
		Kinds:     req.GetKinds(),
	})
	if err != nil {
		return nil, err
	}
	out := &v1.SearchResult{}
	for _, h := range hits {
		out.Hits = append(out.Hits, hitToProto(h))
	}
	return out, nil
}

func (s *InvestigationService) AdoptHit(ctx context.Context, req *v1.AdoptHitRequest) (*v1.Evidence, error) {
	if err := authz.RequireRole(ctx, "analyst", "mlro"); err != nil {
		return nil, err
	}
	ev, err := s.radix.AdoptHit(ctx, req.GetCaseId(), req.GetHitId())
	if err != nil {
		return nil, err
	}
	return evidenceToProto(ev), nil
}

func (s *InvestigationService) SubmitReview(ctx context.Context, req *v1.SubmitReviewRequest) (*v1.Case, error) {
	if err := authz.RequireRole(ctx, "analyst", "mlro"); err != nil {
		return nil, err
	}
	p, _ := principal.From(ctx)
	c, err := s.adler.SubmitReview(ctx, p.Tenant, req.GetCaseId(), req.GetRecommendation(), req.GetNote(), req.GetExpectedVersion())
	if err != nil {
		return nil, err
	}
	return caseToProto(c), nil
}

func (s *InvestigationService) ApproveReview(ctx context.Context, req *v1.ApproveReviewRequest) (*v1.Case, error) {
	if err := authz.RequireRole(ctx, "mlro"); err != nil {
		return nil, err
	}
	p, _ := principal.From(ctx)
	c, err := s.adler.ApproveReview(ctx, p.Tenant, req.GetCaseId(), req.GetDecision(), req.GetNote(), req.GetExpectedVersion())
	if err != nil {
		return nil, err
	}
	return caseToProto(c), nil
}

func (s *InvestigationService) VerifyAudit(ctx context.Context, req *v1.VerifyAuditRequest) (*v1.VerifyAuditResponse, error) {
	if err := authz.RequireRole(ctx, "analyst", "mlro"); err != nil {
		return nil, err
	}
	p, _ := principal.From(ctx)
	ok, events, brokenAt, err := s.verifier.Verify(ctx, p.Tenant, req.GetCaseId())
	if err != nil {
		return nil, err
	}
	return &v1.VerifyAuditResponse{
		Ok:          ok,
		Events:      events,
		BrokenAtSeq: brokenAt,
	}, nil
}

// WatchCase replays audit_events and then heartbeats until the client leaves.
// The public HTTP timeout cancels this stream; the whiteboard reconnects.
func (s *InvestigationService) WatchCase(req *v1.WatchCaseRequest, stream v1.Investigation_WatchCaseServer) error {
	ctx := stream.Context()
	if err := authz.RequireRole(ctx, "analyst", "mlro", "external_client", "supervisor"); err != nil {
		return err
	}
	p, ok := principal.From(ctx)
	if !ok {
		return errs.Unauthenticated()
	}
	if req.GetCaseId() == "" {
		return errs.InvalidArgument("case_id")
	}
	caseTenant, err := s.readableCase(ctx, p, req.GetCaseId())
	if err != nil {
		return err
	}
	if s.events == nil {
		return errs.Internal()
	}
	history, err := s.events.ListAfter(ctx, caseTenant, req.GetCaseId(), req.GetAfterSeq(), 0)
	if err != nil {
		return err
	}
	for i := range history {
		if err := stream.Send(eventToProto(history[i])); err != nil {
			return err
		}
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := stream.Send(&v1.CaseEvent{
				CaseId:    req.GetCaseId(),
				Type:      "heartbeat",
				Ephemeral: true,
				At:        timestamppb.Now(),
			}); err != nil {
				return err
			}
		}
	}
}

// readableCase checks the case is visible to p and returns the tenant that
// owns it. supervisor may read across tenants; the returned tenant scopes the
// event query so RLS rows still resolve.
func (s *InvestigationService) readableCase(ctx context.Context, p principal.Principal, caseID string) (string, error) {
	if s.cases != nil {
		c, err := s.cases.GetByID(ctx, caseID)
		if err != nil {
			return "", err
		}
		if c.TenantID != p.Tenant && !p.Has("supervisor") {
			return "", errs.ForbiddenCase()
		}
		return c.TenantID, nil
	}
	if s.adler == nil {
		return "", errs.Internal()
	}
	if _, err := s.adler.Get(ctx, caseID); err != nil {
		return "", err
	}
	return p.Tenant, nil
}

func eventToProto(ev model.Event) *v1.CaseEvent {
	out := &v1.CaseEvent{
		Seq:       ev.Seq,
		CaseId:    ev.CaseID,
		Type:      ev.Type,
		ActorSub:  ev.ActorSub,
		ActorAct:  ev.ActorAct,
		Ephemeral: ev.Ephemeral,
	}
	if !ev.At.IsZero() {
		out.At = timestamppb.New(ev.At)
	}
	if len(ev.Payload) > 0 {
		if b, err := json.Marshal(ev.Payload); err == nil {
			out.PayloadJson = string(b)
		}
	}
	return out
}

func alertFromProto(a *v1.Alert) model.Alert {
	if a == nil {
		return model.Alert{}
	}
	out := model.Alert{
		AlertID:    a.GetAlertId(),
		TenantID:   a.GetTenantId(),
		Source:     a.GetSource(),
		CaseKey:    a.GetCaseKey(),
		OccurredAt: ts(a.GetOccurredAt()),
	}
	for _, sub := range a.GetSubjects() {
		ms := model.Subject{IDNoHash: sub.GetIdNoHash(), Accounts: append([]string(nil), sub.GetAccounts()...)}
		for _, n := range sub.GetNames() {
			ms.Names = append(ms.Names, model.Name{Text: n.GetText(), Lang: n.GetLang()})
		}
		out.Subjects = append(out.Subjects, ms)
	}
	for _, txn := range a.GetTxns() {
		out.Txns = append(out.Txns, model.Txn{
			TxnID:       txn.GetTxnId(),
			From:        txn.GetFromAccount(),
			To:          txn.GetToAccount(),
			AmountMinor: txn.GetAmountMinor(),
			Currency:    txn.GetCurrency(),
			BookedAt:    ts(txn.GetBookedAt()),
		})
	}
	for _, doc := range a.GetDocuments() {
		out.Documents = append(out.Documents, model.Document{DocID: doc.GetDocId(), Languages: append([]string(nil), doc.GetLanguages()...)})
	}
	return out
}

func businessCaseToProto(c *model.BusinessCase) *v1.Case {
	if c == nil {
		return nil
	}
	return &v1.Case{
		CaseId:    c.CaseID,
		TenantId:  c.TenantID,
		CaseKey:   c.CaseKey,
		State:     dbStateToProto(c.State),
		Version:   int64(c.Version),
		CreatedAt: timestamppb.New(c.CreatedAt),
		UpdatedAt: timestamppb.New(c.UpdatedAt),
	}
}

func dbStateFilter(s v1.CaseState) string {
	switch s {
	case v1.CaseState_CASE_STATE_NEW:
		return "pending"
	case v1.CaseState_CASE_STATE_INVESTIGATING:
		return "running"
	case v1.CaseState_CASE_STATE_WAITING_HUMAN:
		return "waiting_human"
	case v1.CaseState_CASE_STATE_CLOSED_STR, v1.CaseState_CASE_STATE_CLOSED_FP:
		return "done"
	default:
		return ""
	}
}

func dbStateToProto(state string) v1.CaseState {
	switch state {
	case "pending":
		return v1.CaseState_CASE_STATE_NEW
	case "running":
		return v1.CaseState_CASE_STATE_INVESTIGATING
	case "waiting_human":
		return v1.CaseState_CASE_STATE_WAITING_HUMAN
	case "done":
		return v1.CaseState_CASE_STATE_CLOSED_FP
	default:
		return v1.CaseState_CASE_STATE_UNSPECIFIED
	}
}

func caseToProto(c *model.Case) *v1.Case {
	if c == nil {
		return nil
	}
	out := &v1.Case{
		CaseId:         c.ID,
		TenantId:       c.TenantID,
		CaseKey:        c.CaseKey,
		State:          stateToProto(c.State),
		Version:        c.Version,
		SubmittedBy:    c.SubmittedBy,
		Recommendation: c.Recommendation,
		CreatedAt:      timestamppb.New(c.CreatedAt),
		UpdatedAt:      timestamppb.New(c.UpdatedAt),
	}
	for _, ev := range c.Evidence {
		out.Evidence = append(out.Evidence, evidenceToProto(ev))
	}
	return out
}

func evidenceToProto(ev model.Evidence) *v1.Evidence {
	return &v1.Evidence{
		EvidenceId: ev.ID,
		Kind:       ev.Kind,
		RefId:      ev.RefID,
		Summary:    ev.Summary,
		Status:     ev.Status,
		CreatedBy:  ev.CreatedBy,
		CreatedAt:  timestamppb.New(ev.CreatedAt),
	}
}

func edgeToProto(e model.Edge) *v1.Edge {
	var booked *timestamppb.Timestamp
	if !e.BookedAt.IsZero() {
		booked = timestamppb.New(e.BookedAt)
	}
	return &v1.Edge{
		Id:          e.ID,
		Kind:        e.Kind,
		From:        e.From,
		To:          e.To,
		TxnId:       e.TxnID,
		AmountMinor: e.AmountMinor,
		Currency:    e.Currency,
		BookedAt:    booked,
		Attrs:       e.Attrs,
	}
}

func hitToProto(h radix.Hit) *v1.Hit {
	return &v1.Hit{
		HitId:        h.HitID,
		Kind:         h.Kind,
		Title:        h.Title,
		Date:         h.Date,
		Counterparty: h.Counterparty,
		Relation:     h.Relation,
		Source:       h.Source,
		SourceId:     h.SourceID,
	}
}

func stateToProto(s model.CaseState) v1.CaseState {
	switch s {
	case model.StateNew:
		return v1.CaseState_CASE_STATE_NEW
	case model.StateInvestigating:
		return v1.CaseState_CASE_STATE_INVESTIGATING
	case model.StatePendingReview:
		return v1.CaseState_CASE_STATE_PENDING_REVIEW
	case model.StatePendingApproval:
		return v1.CaseState_CASE_STATE_PENDING_APPROVAL
	case model.StateClosedSTR:
		return v1.CaseState_CASE_STATE_CLOSED_STR
	case model.StateClosedFP:
		return v1.CaseState_CASE_STATE_CLOSED_FP
	default:
		return v1.CaseState_CASE_STATE_UNSPECIFIED
	}
}

func stateFromProto(s v1.CaseState) model.CaseState {
	switch s {
	case v1.CaseState_CASE_STATE_NEW:
		return model.StateNew
	case v1.CaseState_CASE_STATE_INVESTIGATING:
		return model.StateInvestigating
	case v1.CaseState_CASE_STATE_PENDING_REVIEW:
		return model.StatePendingReview
	case v1.CaseState_CASE_STATE_PENDING_APPROVAL:
		return model.StatePendingApproval
	case v1.CaseState_CASE_STATE_CLOSED_STR:
		return model.StateClosedSTR
	case v1.CaseState_CASE_STATE_CLOSED_FP:
		return model.StateClosedFP
	default:
		return ""
	}
}

func ts(t *timestamppb.Timestamp) time.Time {
	if t == nil {
		return time.Time{}
	}
	return t.AsTime()
}

// Phase 4: Placeholder methods for alerts/evidences lists
// These would require proto additions to fully implement
// Commenting out until proto is regenerated

/*
// ListAlerts returns alerts for a case (Phase 4 addition - requires proto update).
func (s *InvestigationService) ListAlerts(ctx context.Context, req *v1.ListAlertsRequest) (*v1.ListAlertsResponse, error) {
	if err := authz.RequireRole(ctx, "analyst", "mlro"); err != nil {
		return nil, err
	}

	// Verify case exists and user has access
	if s.cases != nil {
		if _, err := s.cases.GetByID(ctx, req.GetCaseId()); err != nil {
			return nil, err
		}
	}

	// If no data access, return empty list
	if s.data == nil {
		return &v1.ListAlertsResponse{Alerts: []*v1.Alert{}}, nil
	}

	// Query alerts table
	query := `
		SELECT alert_id, tenant_id, case_id, alert_type, severity,
		       account_no, subject_name, counterparty, amount_minor, currency, alert_time
		FROM alerts
		WHERE case_id = $1
		ORDER BY alert_time DESC
	`

	rows, err := s.data.GetExecutor(ctx).QueryContext(ctx, query, req.GetCaseId())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	alerts := []*v1.Alert{}
	for rows.Next() {
		var alertId, tenantId, caseId, alertType, severity string
		var accountNo, subjectName, counterparty, currency sql.NullString
		var amountMinor sql.NullInt64
		var alertTime time.Time

		err := rows.Scan(&alertId, &tenantId, &caseId, &alertType, &severity,
			&accountNo, &subjectName, &counterparty, &amountMinor, &currency, &alertTime)
		if err != nil {
			return nil, err
		}

		// Would need to populate v1.Alert properly
		// alerts = append(alerts, &v1.Alert{...})
	}

	return &v1.ListAlertsResponse{Alerts: alerts}, nil
}

// ListEvidences returns evidences for a case (Phase 4 addition - requires proto update).
func (s *InvestigationService) ListEvidences(ctx context.Context, req *v1.ListEvidencesRequest) (*v1.ListEvidencesResponse, error) {
	if err := authz.RequireRole(ctx, "analyst", "mlro"); err != nil {
		return nil, err
	}

	// Verify case exists and user has access
	if s.cases != nil {
		if _, err := s.cases.GetByID(ctx, req.GetCaseId()); err != nil {
			return nil, err
		}
	}

	// If no data access, return empty list
	if s.data == nil {
		return &v1.ListEvidencesResponse{Evidence: []*v1.Evidence{}}, nil
	}

	// Query evidences table
	query := `
		SELECT evidence_id, evidence_type, title, content, source, created_by, created_at
		FROM evidences
		WHERE case_id = $1
		ORDER BY created_at DESC
	`

	rows, err := s.data.GetExecutor(ctx).QueryContext(ctx, query, req.GetCaseId())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	evidences := []*v1.Evidence{}
	for rows.Next() {
		var evidenceId, evidenceType, source, createdBy string
		var title, content sql.NullString
		var createdAt time.Time

		err := rows.Scan(&evidenceId, &evidenceType, &title, &content, &source, &createdBy, &createdAt)
		if err != nil {
			return nil, err
		}

		// Would need to populate v1.Evidence properly with RefID, etc.
		e := &v1.Evidence{
			EvidenceId: evidenceId,
			Kind:       evidenceType,
			CreatedBy:  createdBy,
			CreatedAt:  timestamppb.New(createdAt),
		}
		evidences = append(evidences, e)
	}

	return &v1.ListEvidencesResponse{Evidence: evidences}, nil
}
*/
