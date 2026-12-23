package neo4j

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/neo4j/neo4j-go-driver/v5/neo4j"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/biz/observation"
)

const (
	// Neo4j 属性只能是基本类型/数组，seed 脚本把 PG props 打平进节点/关系属性。
	// 读取时 properties() 全量返回，再剔除保留键得到 Attrs。
	nodesQuery = `
MATCH (n {tenant_id: $tenantID, case_id: $caseID})
RETURN n.id AS id, n.kind AS kind, n.display_name AS label, properties(n) AS props
ORDER BY id`

	edgesQuery = `
MATCH (a {tenant_id: $tenantID, case_id: $caseID})-[r]->(b {tenant_id: $tenantID, case_id: $caseID})
RETURN a.id AS fromID, b.id AS toID, r.id AS id, r.kind AS kind, properties(r) AS props
ORDER BY id`
)

var nodeReserved = map[string]struct{}{
	"id": {}, "case_id": {}, "tenant_id": {}, "kind": {}, "display_name": {},
}

var edgeReserved = map[string]struct{}{
	"id": {}, "kind": {},
}

// CaseGraph returns the whole case subgraph: every node carrying the
// case (tenant_id, case_id) and every relationship between those nodes.
// The PG BFS neighborhood and this subgraph coincide for case-scoped data.
// Truncated is true when the node budget observation.HardMaxNodes was hit.
func (c *Client) CaseGraph(ctx context.Context, tenantID, caseID string) ([]model.Node, []model.Edge, bool, error) {
	if c == nil || c.driver == nil {
		return nil, nil, false, fmt.Errorf("neo4j client not initialized")
	}
	sess := c.driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer sess.Close(ctx)

	params := map[string]any{"tenantID": tenantID, "caseID": caseID}

	res, err := sess.Run(ctx, nodesQuery, params)
	if err != nil {
		return nil, nil, false, fmt.Errorf("neo4j nodes query: %w", err)
	}
	var nodes []model.Node
	for res.Next(ctx) {
		rec := res.Record()
		attrs := toStringMap(field(rec, "props"))
		deleteReserved(attrs, nodeReserved)
		nodes = append(nodes, model.Node{
			ID:    str(field(rec, "id")),
			Kind:  str(field(rec, "kind")),
			Label: str(field(rec, "label")),
			Attrs: attrs,
		})
	}
	if err := res.Err(); err != nil {
		return nil, nil, false, fmt.Errorf("neo4j nodes result: %w", err)
	}

	res, err = sess.Run(ctx, edgesQuery, params)
	if err != nil {
		return nil, nil, false, fmt.Errorf("neo4j edges query: %w", err)
	}
	var edges []model.Edge
	for res.Next(ctx) {
		rec := res.Record()
		attrs := toStringMap(field(rec, "props"))
		deleteReserved(attrs, edgeReserved)
		edges = append(edges, edgeFromAttrs(
			str(field(rec, "id")),
			str(field(rec, "kind")),
			str(field(rec, "fromID")),
			str(field(rec, "toID")),
			attrs,
		))
	}
	if err := res.Err(); err != nil {
		return nil, nil, false, fmt.Errorf("neo4j edges result: %w", err)
	}

	truncated := false
	if len(nodes) > observation.HardMaxNodes {
		nodes = nodes[:observation.HardMaxNodes]
		truncated = true
		kept := make(map[string]struct{}, len(nodes))
		for _, n := range nodes {
			kept[n.ID] = struct{}{}
		}
		kept2 := edges[:0]
		for _, e := range edges {
			if _, ok := kept[e.From]; !ok {
				continue
			}
			if _, ok := kept[e.To]; !ok {
				continue
			}
			kept2 = append(kept2, e)
		}
		edges = kept2
	}
	return nodes, edges, truncated, nil
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// field reads a record column, ignoring the presence flag: missing columns
// come back as nil and scan as empty values.
func field(rec *neo4j.Record, key string) any {
	v, _ := rec.Get(key)
	return v
}

// deleteReserved drops the structural keys Neo4j stores alongside the
// flattened business props.
func deleteReserved(m map[string]string, reserved map[string]struct{}) {
	for k := range reserved {
		delete(m, k)
	}
}

// toStringMap mirrors repo.attrsFromJSON: strings stay strings, other
// values keep their JSON text so mixed props still scan into map[string]string.
func toStringMap(v any) map[string]string {
	m, ok := v.(map[string]any)
	if !ok || len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, val := range m {
		if s, ok := val.(string); ok {
			out[k] = s
			continue
		}
		if b, err := json.Marshal(val); err == nil {
			out[k] = string(b)
		}
	}
	return out
}

// edgeFromAttrs mirrors repo.applyEdgeAttrs for the props map stored on
// each relationship by scripts/seed-rich-data.sh.
func edgeFromAttrs(id, kind, from, to string, attrs map[string]string) model.Edge {
	e := model.Edge{ID: id, Kind: kind, From: from, To: to, Attrs: attrs}
	if v, ok := attrs["amount"]; ok {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			e.AmountMinor = n
		}
	}
	if v, ok := attrs["currency"]; ok {
		e.Currency = v
	}
	if v, ok := attrs["txn_id"]; ok {
		e.TxnID = v
	}
	if v, ok := attrs["booked_at"]; ok {
		if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
			e.BookedAt = t
		}
	}
	return e
}
