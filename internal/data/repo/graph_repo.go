package repo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/leixiaoxiao7/221b-go/internal/data/postgres"
)

// GraphRepo implements observation.GraphRepo with PostgreSQL storage.
type GraphRepo struct {
	d  *data.Data
	tx postgres.TxManager
}

// NewGraphRepo creates a graph repository.
// Returns concrete type to allow access to all interface methods.
func NewGraphRepo(d *data.Data, tx postgres.TxManager) *GraphRepo {
	return &GraphRepo{d: d, tx: tx}
}

func (r *GraphRepo) inTx(ctx context.Context, fn func(context.Context) error) error {
	if data.TxFromContext(ctx) != nil {
		return fn(ctx)
	}
	return r.tx.InTx(ctx, fn)
}

// UpsertNode inserts or updates a graph node.
func (r *GraphRepo) UpsertNode(ctx context.Context, tenant string, n model.Node) error {
	return r.inTx(ctx, func(ctx context.Context) error {
		attrsJSON, err := json.Marshal(n.Attrs)
		if err != nil {
			return fmt.Errorf("marshal node attrs: %w", err)
		}

		// We need case_id, but it's not in the Node model
		// For now, derive it from context or use a placeholder
		// This is a design limitation we'll need to address
		caseID := "unknown" // FIXME: Need to pass caseID

		query := `
			INSERT INTO graph_nodes (node_id, tenant_id, case_id, node_key, kind, label, properties, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8, $9)
			ON CONFLICT (tenant_id, case_id, node_key) DO UPDATE
			SET label = EXCLUDED.label, properties = EXCLUDED.properties, updated_at = EXCLUDED.updated_at
		`
		now := time.Now().UTC()
		_, err = r.d.GetExecutor(ctx).ExecContext(ctx, query,
			n.ID, tenant, caseID, n.ID, n.Kind, n.Label, attrsJSON, now, now,
		)
		if err != nil {
			return fmt.Errorf("upsert node: %w", err)
		}
		return nil
	})
}

// UpsertEdge inserts or updates a graph edge. Returns true if a new edge was created.
func (r *GraphRepo) UpsertEdge(ctx context.Context, tenant string, e model.Edge) (bool, error) {
	var created bool
	err := r.inTx(ctx, func(ctx context.Context) error {
		attrsJSON, err := json.Marshal(e.Attrs)
		if err != nil {
			return fmt.Errorf("marshal edge attrs: %w", err)
		}

		// Check if edge exists
		var exists bool
		err = r.d.GetExecutor(ctx).QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM graph_edges WHERE edge_id = $1 AND tenant_id = $2)`,
			e.ID, tenant).Scan(&exists)
		if err != nil {
			return fmt.Errorf("check edge existence: %w", err)
		}

		if exists {
			created = false
			return nil // Edge already exists, skip
		}

		// Get case_id from one of the nodes
		var caseID string
		err = r.d.GetExecutor(ctx).QueryRowContext(ctx,
			`SELECT case_id FROM graph_nodes WHERE node_id = $1 AND tenant_id = $2 LIMIT 1`,
			e.From, tenant).Scan(&caseID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("from node not found: %s", e.From)
			}
			return fmt.Errorf("get case_id from node: %w", err)
		}

		// Insert edge
		query := `
			INSERT INTO graph_edges (edge_id, tenant_id, case_id, from_node_id, to_node_id, kind, properties, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8)
			ON CONFLICT (edge_id) DO NOTHING
		`
		_, err = r.d.GetExecutor(ctx).ExecContext(ctx, query,
			e.ID, tenant, caseID, e.From, e.To, e.Kind, attrsJSON, time.Now().UTC(),
		)
		if err != nil {
			var pqErr *pq.Error
			if errors.As(err, &pqErr) && pqErr.Code == "23503" {
				// Foreign key violation - nodes don't exist
				return fmt.Errorf("edge references non-existent nodes")
			}
			return fmt.Errorf("insert edge: %w", err)
		}

		created = true
		return nil
	})
	return created, err
}

// AddCaseMember adds a node to a case's member list. Returns true if added (wasn't there before).
func (r *GraphRepo) AddCaseMember(ctx context.Context, tenant, caseID, nodeID string) (bool, error) {
	var added bool
	err := r.inTx(ctx, func(ctx context.Context) error {
		query := `
			INSERT INTO case_members (tenant_id, case_id, node_id, added_at)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (tenant_id, case_id, node_id) DO NOTHING
		`
		result, err := r.d.GetExecutor(ctx).ExecContext(ctx, query,
			tenant, caseID, nodeID, time.Now().UTC(),
		)
		if err != nil {
			return fmt.Errorf("add case member: %w", err)
		}

		rows, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("rows affected: %w", err)
		}

		added = rows > 0
		return nil
	})
	return added, err
}

// CasesOfNode returns all case IDs that contain this node.
func (r *GraphRepo) CasesOfNode(ctx context.Context, tenant, nodeID string) ([]string, error) {
	var caseIDs []string
	err := r.inTx(ctx, func(ctx context.Context) error {
		query := `
			SELECT case_id FROM case_members
			WHERE tenant_id = $1 AND node_id = $2
			ORDER BY added_at DESC
		`
		rows, err := r.d.GetExecutor(ctx).QueryContext(ctx, query, tenant, nodeID)
		if err != nil {
			return fmt.Errorf("cases of node: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var caseID string
			if err := rows.Scan(&caseID); err != nil {
				return fmt.Errorf("scan case id: %w", err)
			}
			caseIDs = append(caseIDs, caseID)
		}

		return rows.Err()
	})
	return caseIDs, err
}

// CaseMembers returns all node IDs in a case.
func (r *GraphRepo) CaseMembers(ctx context.Context, tenant, caseID string) ([]string, error) {
	var nodeIDs []string
	err := r.inTx(ctx, func(ctx context.Context) error {
		// Live rows hang off graph_nodes.case_id. case_members is the older
		// membership table and is empty in the running database.
		seen := map[string]struct{}{}
		collect := func(query string, args ...any) error {
			rows, err := r.d.GetExecutor(ctx).QueryContext(ctx, query, args...)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var nodeID string
				if err := rows.Scan(&nodeID); err != nil {
					return fmt.Errorf("scan node id: %w", err)
				}
				if _, ok := seen[nodeID]; ok {
					continue
				}
				seen[nodeID] = struct{}{}
				nodeIDs = append(nodeIDs, nodeID)
			}
			return rows.Err()
		}
		if err := collect(`
			SELECT node_id FROM graph_nodes
			WHERE tenant_id = $1 AND case_id = $2
			ORDER BY created_at, node_id
		`, tenant, caseID); err != nil {
			return fmt.Errorf("case graph nodes: %w", err)
		}
		if err := collect(`
			SELECT node_id FROM case_members
			WHERE tenant_id = $1 AND case_id = $2
			ORDER BY added_at, node_id
		`, tenant, caseID); err != nil {
			return fmt.Errorf("case members: %w", err)
		}
		return nil
	})
	return nodeIDs, err
}

// GetNode retrieves a node by ID.
func (r *GraphRepo) GetNode(ctx context.Context, tenant, id string) (model.Node, bool, error) {
	var node model.Node
	var found bool

	err := r.inTx(ctx, func(ctx context.Context) error {
		query := `
			SELECT node_id, kind, display_name, props
			FROM graph_nodes
			WHERE tenant_id = $1 AND node_id = $2
		`
		row := r.d.GetExecutor(ctx).QueryRowContext(ctx, query, tenant, id)

		var attrsJSON []byte
		err := row.Scan(&node.ID, &node.Kind, &node.Label, &attrsJSON)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				found = false
				return nil
			}
			return fmt.Errorf("get node: %w", err)
		}

		attrs, err := attrsFromJSON(attrsJSON)
		if err != nil {
			return fmt.Errorf("unmarshal node attrs: %w", err)
		}
		node.Attrs = attrs

		found = true
		return nil
	})

	return node, found, err
}

// EdgeByTxn finds an edge by transaction ID.
func (r *GraphRepo) EdgeByTxn(ctx context.Context, tenant, txnID string) (model.Edge, bool, error) {
	var edge model.Edge
	var found bool

	err := r.inTx(ctx, func(ctx context.Context) error {
		query := `
			SELECT edge_id, kind, from_node_id, to_node_id, props
			FROM graph_edges
			WHERE tenant_id = $1 AND edge_id = $2
		`
		edgeID := model.TxnEdgeID(txnID)
		row := r.d.GetExecutor(ctx).QueryRowContext(ctx, query, tenant, edgeID)

		var attrsJSON []byte
		err := row.Scan(&edge.ID, &edge.Kind, &edge.From, &edge.To, &attrsJSON)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				found = false
				return nil
			}
			return fmt.Errorf("edge by txn: %w", err)
		}

		attrs, err := attrsFromJSON(attrsJSON)
		if err != nil {
			return fmt.Errorf("unmarshal edge attrs: %w", err)
		}
		applyEdgeAttrs(&edge, attrs)
		edge.TxnID = txnID

		found = true
		return nil
	})

	return edge, found, err
}

// Edges returns all edges connected to a node.
func (r *GraphRepo) Edges(ctx context.Context, tenant, nodeID string) ([]model.Edge, error) {
	var edges []model.Edge

	err := r.inTx(ctx, func(ctx context.Context) error {
		query := `
			SELECT edge_id, kind, from_node_id, to_node_id, props
			FROM graph_edges
			WHERE tenant_id = $1 AND (from_node_id = $2 OR to_node_id = $2)
			ORDER BY created_at
		`
		rows, err := r.d.GetExecutor(ctx).QueryContext(ctx, query, tenant, nodeID)
		if err != nil {
			return fmt.Errorf("edges: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var e model.Edge
			var attrsJSON []byte
			err := rows.Scan(&e.ID, &e.Kind, &e.From, &e.To, &attrsJSON)
			if err != nil {
				return fmt.Errorf("scan edge: %w", err)
			}

			attrs, err := attrsFromJSON(attrsJSON)
			if err != nil {
				return fmt.Errorf("unmarshal edge attrs: %w", err)
			}
			applyEdgeAttrs(&e, attrs)

			edges = append(edges, e)
		}

		return rows.Err()
	})

	return edges, err
}

// OutTransacted returns outgoing transaction edges from an account within a time window.
func (r *GraphRepo) OutTransacted(ctx context.Context, tenant, account string, after, until time.Time, minAmount int64, currency string, limit int) ([]model.Edge, error) {
	var edges []model.Edge

	err := r.inTx(ctx, func(ctx context.Context) error {
		accountNodeID := model.AccountNodeID(account)

		// This is a simplified implementation
		// In production, you'd want to index transaction attributes
		baseQuery := `
			SELECT edge_id, kind, from_node_id, to_node_id, props
			FROM graph_edges
			WHERE tenant_id = $1
			  AND from_node_id = $2
			  AND kind = 'transacted'
			ORDER BY created_at DESC
		`
		var rows *sql.Rows
		var err error
		if limit > 0 {
			rows, err = r.d.GetExecutor(ctx).QueryContext(
				ctx, baseQuery+` LIMIT $3`, tenant, accountNodeID, limit,
			)
		} else {
			rows, err = r.d.GetExecutor(ctx).QueryContext(ctx, baseQuery, tenant, accountNodeID)
		}
		if err != nil {
			return fmt.Errorf("out transacted: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var e model.Edge
			var attrsJSON []byte
			err := rows.Scan(&e.ID, &e.Kind, &e.From, &e.To, &attrsJSON)
			if err != nil {
				return fmt.Errorf("scan edge: %w", err)
			}

			attrs, err := attrsFromJSON(attrsJSON)
			if err != nil {
				return fmt.Errorf("unmarshal edge attrs: %w", err)
			}
			applyEdgeAttrs(&e, attrs)

			// Filter by time and amount
			if !e.BookedAt.IsZero() {
				if e.BookedAt.Before(after) || e.BookedAt.After(until) {
					continue
				}
			}
			if e.AmountMinor < minAmount {
				continue
			}
			if currency != "" && e.Currency != currency {
				continue
			}

			edges = append(edges, e)
		}

		return rows.Err()
	})

	return edges, err
}

// Subjects returns all subject nodes for a tenant (for observation.subjectGraph interface).
func (r *GraphRepo) Subjects(ctx context.Context, tenant string) ([]model.Node, error) {
	var nodes []model.Node

	err := r.inTx(ctx, func(ctx context.Context) error {
		query := `
			SELECT node_id, kind, display_name, props
			FROM graph_nodes
			WHERE tenant_id = $1 AND kind = 'subject'
			ORDER BY created_at
		`
		rows, err := r.d.GetExecutor(ctx).QueryContext(ctx, query, tenant)
		if err != nil {
			return fmt.Errorf("subjects: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var n model.Node
			var attrsJSON []byte
			err := rows.Scan(&n.ID, &n.Kind, &n.Label, &attrsJSON)
			if err != nil {
				return fmt.Errorf("scan node: %w", err)
			}

			attrs, err := attrsFromJSON(attrsJSON)
			if err != nil {
				return fmt.Errorf("unmarshal node attrs: %w", err)
			}
			n.Attrs = attrs

			nodes = append(nodes, n)
		}

		return rows.Err()
	})

	return nodes, err
}
