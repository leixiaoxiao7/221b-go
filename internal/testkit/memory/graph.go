package memory

import (
	"context"
	"sort"
	"time"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
)

// UpsertNode inserts or replaces a node.
func (s *Store) UpsertNode(ctx context.Context, tenant string, n model.Node) error {
	unlock := s.lock(ctx, true)
	defer unlock()
	key := nodeKey(tenant, n.ID)
	prev, existed := s.nodes[key]
	s.nodes[key] = cloneNode(n)
	s.pushUndo(ctx, func() {
		if !existed {
			delete(s.nodes, key)
			return
		}
		s.nodes[key] = prev
	})
	return nil
}

// UpsertEdge inserts an edge. created is false when the id already exists.
func (s *Store) UpsertEdge(ctx context.Context, tenant string, e model.Edge) (bool, error) {
	unlock := s.lock(ctx, true)
	defer unlock()
	key := edgeKey(tenant, e.ID)
	if _, exists := s.edges[key]; exists {
		return false, nil
	}
	stored := cloneEdge(e)
	s.edges[key] = stored
	if e.TxnID != "" {
		s.txnIndex[nodeKey(tenant, e.TxnID)] = e.ID
	}
	outK := nodeKey(tenant, e.From)
	inK := nodeKey(tenant, e.To)
	s.outIndex[outK] = append(s.outIndex[outK], e.ID)
	s.inIndex[inK] = append(s.inIndex[inK], e.ID)
	s.pushUndo(ctx, func() {
		delete(s.edges, key)
		if e.TxnID != "" {
			delete(s.txnIndex, nodeKey(tenant, e.TxnID))
		}
		s.outIndex[outK] = removeID(s.outIndex[outK], e.ID)
		s.inIndex[inK] = removeID(s.inIndex[inK], e.ID)
	})
	return true, nil
}

// AddCaseMember links nodeID to caseID. added is false when the link already exists.
func (s *Store) AddCaseMember(ctx context.Context, tenant, caseID, nodeID string) (bool, error) {
	unlock := s.lock(ctx, true)
	defer unlock()
	ck := eventKey(tenant, caseID)
	nk := nodeKey(tenant, nodeID)
	if s.members[ck] == nil {
		s.members[ck] = map[string]struct{}{}
	}
	if _, ok := s.members[ck][nodeID]; ok {
		return false, nil
	}
	if s.nodeCase[nk] == nil {
		s.nodeCase[nk] = map[string]struct{}{}
	}
	s.members[ck][nodeID] = struct{}{}
	s.nodeCase[nk][caseID] = struct{}{}
	s.pushUndo(ctx, func() {
		delete(s.members[ck], nodeID)
		delete(s.nodeCase[nk], caseID)
	})
	return true, nil
}

// CasesOfNode returns case ids that include the node.
func (s *Store) CasesOfNode(ctx context.Context, tenant, nodeID string) ([]string, error) {
	unlock := s.lock(ctx, false)
	defer unlock()
	set := s.nodeCase[nodeKey(tenant, nodeID)]
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Strings(out)
	return out, nil
}

// CaseMembers returns node ids in the case.
func (s *Store) CaseMembers(ctx context.Context, tenant, caseID string) ([]string, error) {
	unlock := s.lock(ctx, false)
	defer unlock()
	set := s.members[eventKey(tenant, caseID)]
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Strings(out)
	return out, nil
}

// GetNode returns a node.
func (s *Store) GetNode(ctx context.Context, tenant, id string) (model.Node, bool, error) {
	unlock := s.lock(ctx, false)
	defer unlock()
	n, ok := s.nodes[nodeKey(tenant, id)]
	if !ok {
		return model.Node{}, false, nil
	}
	return cloneNode(n), true, nil
}

// EdgeByTxn returns the transacted edge for a transaction id.
func (s *Store) EdgeByTxn(ctx context.Context, tenant, txnID string) (model.Edge, bool, error) {
	unlock := s.lock(ctx, false)
	defer unlock()
	id, ok := s.txnIndex[nodeKey(tenant, txnID)]
	if !ok {
		return model.Edge{}, false, nil
	}
	e, ok := s.edges[edgeKey(tenant, id)]
	if !ok {
		return model.Edge{}, false, nil
	}
	return cloneEdge(e), true, nil
}

// Edges returns inbound and outbound edges of a node.
func (s *Store) Edges(ctx context.Context, tenant, nodeID string) ([]model.Edge, error) {
	unlock := s.lock(ctx, false)
	defer unlock()
	return s.edgesOf(tenant, nodeID), nil
}

func (s *Store) edgesOf(tenant, nodeID string) []model.Edge {
	k := nodeKey(tenant, nodeID)
	ids := append([]string{}, s.outIndex[k]...)
	ids = append(ids, s.inIndex[k]...)
	seen := map[string]struct{}{}
	var out []model.Edge
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		if e, ok := s.edges[edgeKey(tenant, id)]; ok {
			out = append(out, cloneEdge(e))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// OutTransacted returns outgoing transacted edges, booked time ascending.
// after is inclusive. A zero until means no upper bound. limit 0 means no limit.
func (s *Store) OutTransacted(ctx context.Context, tenant, account string, after, until time.Time, minAmount int64, currency string, limit int) ([]model.Edge, error) {
	unlock := s.lock(ctx, false)
	defer unlock()
	from := model.AccountNodeID(account)
	var out []model.Edge
	for _, id := range s.outIndex[nodeKey(tenant, from)] {
		e, ok := s.edges[edgeKey(tenant, id)]
		if !ok || e.Kind != "transacted" {
			continue
		}
		if !after.IsZero() && e.BookedAt.Before(after) {
			continue
		}
		if !until.IsZero() && e.BookedAt.After(until) {
			continue
		}
		if e.AmountMinor < minAmount {
			continue
		}
		if currency != "" && e.Currency != currency {
			continue
		}
		out = append(out, cloneEdge(e))
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].BookedAt.Equal(out[j].BookedAt) {
			return out[i].BookedAt.Before(out[j].BookedAt)
		}
		return out[i].ID < out[j].ID
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// Subjects returns subject nodes in the tenant.
func (s *Store) Subjects(ctx context.Context, tenant string) ([]model.Node, error) {
	unlock := s.lock(ctx, false)
	defer unlock()
	prefix := tenant + "\x00"
	var out []model.Node
	for key, n := range s.nodes {
		if len(key) < len(prefix) || key[:len(prefix)] != prefix {
			continue
		}
		if n.Kind != "subject" {
			continue
		}
		out = append(out, cloneNode(n))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func removeID(ids []string, id string) []string {
	for i, cur := range ids {
		if cur == id {
			return append(ids[:i], ids[i+1:]...)
		}
	}
	return ids
}

// NewGraphRepo returns a graph repo backed by the store.
func NewGraphRepo(s *Store) *Store {
	return s
}
