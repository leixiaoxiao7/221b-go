package observation

import (
	"context"
	"sort"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/pkg/authz"
	"github.com/leixiaoxiao7/221b-go/internal/biz/errs"
	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

type txManager interface {
	InTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type caseReader interface {
	Get(ctx context.Context, tenant, caseID string) (*model.Case, error)
	FindByID(ctx context.Context, caseID string) (*model.Case, error)
}

type eventAppender interface {
	Append(ctx context.Context, ev *model.Event) error
}

type subjectGraph interface {
	GraphRepo
	Subjects(ctx context.Context, tenant string) ([]model.Node, error)
}

// Usecase projects alerts and answers graph queries.
type Usecase struct {
	tx    txManager
	cases caseReader
	graph subjectGraph
	feed  eventAppender
	clock model.Clock
}

// New builds the observation usecase.
func New(tx txManager, cases caseReader, graph subjectGraph, feed eventAppender, clock model.Clock) *Usecase {
	return &Usecase{tx: tx, cases: cases, graph: graph, feed: feed, clock: clock}
}

// Project is idempotent. A later call with the same alert adds nothing.
func (u *Usecase) Project(ctx context.Context, a model.Alert, caseID string) error {
	var nodesAdded, edgesAdded, newMembers []string
	err := u.tx.InTx(ctx, func(ctx context.Context) error {
		seenNodes := map[string]struct{}{}
		touchNode := func(id, kind, label string, attrs map[string]string) error {
			if id == "" {
				return nil
			}
			if _, ok := seenNodes[id]; ok {
				return u.member(ctx, a.TenantID, caseID, id, &newMembers)
			}
			seenNodes[id] = struct{}{}
			_, exists, err := u.graph.GetNode(ctx, a.TenantID, id)
			if err != nil {
				return err
			}
			if err := u.graph.UpsertNode(ctx, a.TenantID, model.Node{ID: id, Kind: kind, Label: label, Attrs: attrs}); err != nil {
				return err
			}
			if !exists {
				nodesAdded = append(nodesAdded, id)
			}
			return u.member(ctx, a.TenantID, caseID, id, &newMembers)
		}
		touchEdge := func(e model.Edge) error {
			created, err := u.graph.UpsertEdge(ctx, a.TenantID, e)
			if err != nil {
				return err
			}
			if created {
				edgesAdded = append(edgesAdded, e.ID)
			}
			return nil
		}
		for _, sub := range a.Subjects {
			id, ok := model.SubjectNodeID(sub)
			if !ok {
				continue
			}
			attrs := map[string]string{}
			if en := model.FirstEN(sub); en != "" {
				attrs["en_norm"] = model.NormLatin(en)
			}
			label := id
			if len(sub.Names) > 0 {
				label = sub.Names[0].Text
			}
			if err := touchNode(id, "subject", label, attrs); err != nil {
				return err
			}
			for _, acct := range sub.Accounts {
				aid := model.AccountNodeID(acct)
				if err := touchNode(aid, "account", acct, nil); err != nil {
					return err
				}
				if err := touchEdge(model.Edge{
					ID:   model.OwnsEdgeID(id, aid),
					Kind: "owns",
					From: id,
					To:   aid,
				}); err != nil {
					return err
				}
			}
		}
		for _, txn := range a.Txns {
			if txn.From != "" {
				if err := touchNode(model.AccountNodeID(txn.From), "account", txn.From, nil); err != nil {
					return err
				}
			}
			if txn.To != "" {
				if err := touchNode(model.AccountNodeID(txn.To), "account", txn.To, nil); err != nil {
					return err
				}
			}
			if txn.TxnID == "" || txn.From == "" || txn.To == "" {
				continue
			}
			if err := touchEdge(model.Edge{
				ID:          model.TxnEdgeID(txn.TxnID),
				Kind:        "transacted",
				From:        model.AccountNodeID(txn.From),
				To:          model.AccountNodeID(txn.To),
				TxnID:       txn.TxnID,
				AmountMinor: txn.AmountMinor,
				Currency:    txn.Currency,
				BookedAt:    txn.BookedAt.UTC(),
			}); err != nil {
				return err
			}
		}
		subjects, err := u.graph.Subjects(ctx, a.TenantID)
		if err != nil {
			return err
		}
		for _, sub := range a.Subjects {
			if sub.IDNoHash != "" {
				continue
			}
			en := model.FirstEN(sub)
			if en == "" {
				continue
			}
			self := model.SubjectNameNode(en)
			norm := model.NormLatin(en)
			for _, other := range subjects {
				if other.ID == self || other.Attrs["en_norm"] != norm {
					continue
				}
				if err := touchEdge(model.Edge{
					ID:   model.CandEdgeID(self, other.ID),
					Kind: "same_name_candidate",
					From: minID(self, other.ID),
					To:   maxID(self, other.ID),
					Attrs: map[string]string{
						"rule":  "latin_exact",
						"score": "1.0",
					},
				}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(nodesAdded) == 0 && len(edgesAdded) == 0 && len(newMembers) == 0 {
		return nil
	}
	now := u.clock.Now().UTC()
	sub, act := actor(ctx)
	return u.tx.InTx(ctx, func(ctx context.Context) error {
		if len(nodesAdded) > 0 || len(edgesAdded) > 0 {
			if err := u.feed.Append(ctx, &model.Event{
				TenantID: a.TenantID,
				CaseID:   caseID,
				Type:     "graph.patched",
				ActorSub: sub,
				ActorAct: act,
				At:       now,
				Payload: map[string]any{
					"nodes_added": nodesAdded,
					"edges_added": edgesAdded,
				},
			}); err != nil {
				return err
			}
		}
		for _, nodeID := range newMembers {
			others, err := u.graph.CasesOfNode(ctx, a.TenantID, nodeID)
			if err != nil {
				return err
			}
			for _, otherID := range others {
				if otherID == caseID {
					continue
				}
				other, err := u.cases.Get(ctx, a.TenantID, otherID)
				if err != nil || other == nil || !other.State.Open() {
					continue
				}
				if err := u.feed.Append(ctx, &model.Event{
					TenantID: a.TenantID,
					CaseID:   caseID,
					Type:     "link.suggested",
					ActorSub: sub,
					ActorAct: act,
					At:       now,
					Payload: map[string]any{
						"other_case_id": otherID,
						"via_node":      nodeID,
					},
				}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (u *Usecase) member(ctx context.Context, tenant, caseID, nodeID string, added *[]string) error {
	ok, err := u.graph.AddCaseMember(ctx, tenant, caseID, nodeID)
	if err != nil {
		return err
	}
	if ok {
		*added = append(*added, nodeID)
	}
	return nil
}

// Graph is one neighborhood.
type Graph struct {
	Nodes     []model.Node
	Edges     []model.Edge
	Truncated bool
}

// GetGraph returns the neighborhood around center, capped at HardMaxNodes.
func (u *Usecase) GetGraph(ctx context.Context, caseID, center string, maxHops int) (Graph, error) {
	c, err := u.cases.FindByID(ctx, caseID)
	if err != nil {
		return Graph{}, err
	}
	if err := authz.CanReadCase(ctx, c); err != nil {
		return Graph{}, err
	}
	if maxHops == 0 {
		maxHops = DefaultHops
	}
	if maxHops > HardMaxHopsGraph {
		return Graph{}, errs.QueryBudgetExceeded("max_hops exceeds the hard limit")
	}
	members, err := u.graph.CaseMembers(ctx, c.TenantID, c.ID)
	if err != nil {
		return Graph{}, err
	}
	memberSet := map[string]struct{}{}
	for _, id := range members {
		memberSet[id] = struct{}{}
	}
	if center == "" && len(members) > 0 {
		center = members[0]
	}
	if center == "" {
		return Graph{}, nil
	}
	type item struct {
		id    string
		depth int
	}
	queue := []item{{id: center, depth: 0}}
	seen := map[string]struct{}{center: {}}
	var nodes []model.Node
	edgeIDs := map[string]model.Edge{}
	truncated := false
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if len(nodes) >= HardMaxNodes {
			truncated = true
			break
		}
		if n, ok, err := u.graph.GetNode(ctx, c.TenantID, cur.id); err != nil {
			return Graph{}, err
		} else if ok {
			nodes = append(nodes, n)
		}
		if cur.depth >= maxHops {
			continue
		}
		edges, err := u.graph.Edges(ctx, c.TenantID, cur.id)
		if err != nil {
			return Graph{}, err
		}
		for _, e := range edges {
			edgeIDs[e.ID] = e
			other := e.To
			if other == cur.id {
				other = e.From
			}
			if _, ok := memberSet[other]; !ok {
				continue
			}
			if _, ok := seen[other]; ok {
				continue
			}
			seen[other] = struct{}{}
			queue = append(queue, item{id: other, depth: cur.depth + 1})
		}
	}
	if len(queue) > 0 {
		truncated = true
	}
	edges := make([]model.Edge, 0, len(edgeIDs))
	selected := map[string]struct{}{}
	for _, n := range nodes {
		selected[n.ID] = struct{}{}
	}
	for _, e := range edgeIDs {
		if _, ok := selected[e.From]; !ok {
			continue
		}
		if _, ok := selected[e.To]; !ok {
			continue
		}
		edges = append(edges, e)
	}
	return Graph{Nodes: nodes, Edges: edges, Truncated: truncated}, nil
}

// TraceQuery is a funds trace.
type TraceQuery struct {
	CaseID, FromAccount, ToAccount string
	Since, Until                   time.Time
	MinAmount                      int64
	Currency                       string
	MaxHops, MaxPaths              int
}

// TraceResult is the ordered path list.
type TraceResult struct {
	Paths     []model.Path
	Truncated bool
}

// Trace walks transacted edges forward in time.
func (u *Usecase) Trace(ctx context.Context, q TraceQuery) (TraceResult, error) {
	c, err := u.cases.FindByID(ctx, q.CaseID)
	if err != nil {
		return TraceResult{}, err
	}
	if err := authz.CanReadCase(ctx, c); err != nil {
		return TraceResult{}, err
	}
	hops := q.MaxHops
	if hops == 0 {
		hops = DefaultTraceHops
	}
	if hops > HardMaxTraceHops {
		return TraceResult{}, errs.QueryBudgetExceeded("max_hops exceeds the hard limit")
	}
	maxPaths := q.MaxPaths
	if maxPaths == 0 {
		maxPaths = DefaultPaths
	}
	if maxPaths > HardMaxPaths {
		return TraceResult{}, errs.QueryBudgetExceeded("max_paths exceeds the hard limit")
	}
	if !q.Since.IsZero() && !q.Until.IsZero() && q.Until.Sub(q.Since) > HardMaxWindow {
		return TraceResult{}, errs.QueryBudgetExceeded("time window exceeds the hard limit")
	}
	fromID := model.AccountNodeID(q.FromAccount)
	members, err := u.graph.CaseMembers(ctx, c.TenantID, c.ID)
	if err != nil {
		return TraceResult{}, err
	}
	member := false
	for _, id := range members {
		if id == fromID {
			member = true
			break
		}
	}
	if !member {
		return TraceResult{}, errs.ForbiddenCase()
	}

	var (
		found     [][]traceStep
		truncated bool
		expands   int
	)
	var walk func(account string, path []traceStep, visited map[string]bool)
	walk = func(account string, path []traceStep, visited map[string]bool) {
		if expands >= HardMaxExpand {
			truncated = true
			return
		}
		expands++
		if q.ToAccount != "" && account == q.ToAccount && len(path) > 0 {
			found = append(found, append([]traceStep(nil), path...))
			return
		}
		if q.ToAccount == "" && len(path) > 0 {
			found = append(found, append([]traceStep(nil), path...))
		}
		if len(path) >= hops {
			return
		}
		after := q.Since
		if len(path) > 0 {
			after = path[len(path)-1].booked
		}
		edges, err := u.graph.OutTransacted(ctx, c.TenantID, account, after, q.Until, q.MinAmount, q.Currency, 0)
		if err != nil {
			truncated = true
			return
		}
		for _, e := range edges {
			if expands >= HardMaxExpand {
				truncated = true
				return
			}
			if visited[e.To] {
				continue
			}
			visited[e.To] = true
			next := accountName(e.To)
			walk(next, append(path, traceStep{nodeID: e.To, edgeID: e.ID, txnID: e.TxnID, booked: e.BookedAt}), visited)
			delete(visited, e.To)
		}
	}
	walk(q.FromAccount, nil, map[string]bool{fromID: true})
	sortTrace(found)
	if len(found) > maxPaths {
		found = found[:maxPaths]
		truncated = true
	}
	paths := make([]model.Path, 0, len(found))
	for _, steps := range found {
		p := model.Path{NodeIDs: []string{fromID}}
		for _, st := range steps {
			p.NodeIDs = append(p.NodeIDs, st.nodeID)
			p.EdgeIDs = append(p.EdgeIDs, st.edgeID)
			p.TxnIDs = append(p.TxnIDs, st.txnID)
		}
		paths = append(paths, p)
	}
	return TraceResult{Paths: paths, Truncated: truncated}, nil
}

type traceStep struct {
	nodeID, edgeID, txnID string
	booked                time.Time
}

func sortTrace(found [][]traceStep) {
	sort.Slice(found, func(i, j int) bool {
		if len(found[i]) != len(found[j]) {
			return len(found[i]) < len(found[j])
		}
		for k := 0; k < len(found[i]); k++ {
			if !found[i][k].booked.Equal(found[j][k].booked) {
				return found[i][k].booked.Before(found[j][k].booked)
			}
			if found[i][k].txnID != found[j][k].txnID {
				return found[i][k].txnID < found[j][k].txnID
			}
		}
		return false
	})
}

func accountName(nodeID string) string {
	const prefix = "acct:"
	if len(nodeID) >= len(prefix) && nodeID[:len(prefix)] == prefix {
		return nodeID[len(prefix):]
	}
	return nodeID
}

func minID(a, b string) string {
	if a < b {
		return a
	}
	return b
}

// GetCaseMembers returns the list of nodes that belong to a case.
func (u *Usecase) GetCaseMembers(ctx context.Context, tenant, caseID string) ([]model.Node, error) {
	c, err := u.cases.Get(ctx, tenant, caseID)
	if err != nil {
		return nil, err
	}
	if err := authz.CanReadCase(ctx, c); err != nil {
		return nil, err
	}

	memberIDs, err := u.graph.CaseMembers(ctx, tenant, caseID)
	if err != nil {
		return nil, err
	}

	nodes := make([]model.Node, 0, len(memberIDs))
	for _, id := range memberIDs {
		if n, ok, err := u.graph.GetNode(ctx, tenant, id); err != nil {
			return nil, err
		} else if ok {
			nodes = append(nodes, n)
		}
	}

	return nodes, nil
}

func maxID(a, b string) string {
	if a > b {
		return a
	}
	return b
}

func actor(ctx context.Context) (string, string) {
	p, ok := principal.From(ctx)
	if !ok || p.Sub == "" {
		return "system", ""
	}
	return p.Sub, p.Act
}
