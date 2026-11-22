package phase1

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/leixiaoxiao7/221b-go/internal/biz/model"
	"github.com/leixiaoxiao7/221b-go/internal/data"
	"github.com/leixiaoxiao7/221b-go/internal/data/postgres"
)

// PgGraphProjector projects alerts into graph_nodes and graph_edges.
type PgGraphProjector struct {
	db *data.Data
	tx postgres.TxManager
}

// NewPgGraphProjector creates a graph projector.
func NewPgGraphProjector(db *data.Data, tx postgres.TxManager) *PgGraphProjector {
	return &PgGraphProjector{db: db, tx: tx}
}

// Project idempotently creates graph nodes and edges from an alert.
// Must be called after the alert transaction commits to allow retries.
func (p *PgGraphProjector) Project(ctx context.Context, tenantID, caseID string, alert model.Alert) error {
	return p.tx.InTx(ctx, func(txCtx context.Context) error {
		if err := postgres.SetTenant(txCtx, p.db.GetExecutor(txCtx), tenantID); err != nil {
			return fmt.Errorf("set RLS tenant: %w", err)
		}

		// Project subjects as nodes
		for _, subj := range alert.Subjects {
			nodeKey, ok := model.SubjectNodeID(subj)
			if !ok {
				continue
			}
			label := model.FirstEN(subj)
			if label == "" {
				label = subj.IDNoHash
			}
			if err := p.upsertNode(txCtx, tenantID, caseID, nodeKey, "subject", label); err != nil {
				return err
			}

			// Project accounts owned by this subject
			for _, account := range subj.Accounts {
				acctNodeKey := model.AccountNodeID(account)
				if err := p.upsertNode(txCtx, tenantID, caseID, acctNodeKey, "account", account); err != nil {
					return err
				}
				// Create ownership edge
				edgeKey := model.OwnsEdgeID(nodeKey, acctNodeKey)
				if err := p.upsertEdge(txCtx, tenantID, caseID, edgeKey, nodeKey, acctNodeKey, "owns"); err != nil {
					return err
				}
			}
		}

		// Project transactions as edges between accounts
		for _, txn := range alert.Txns {
			if txn.From == "" || txn.To == "" {
				continue
			}
			fromNode := model.AccountNodeID(txn.From)
			toNode := model.AccountNodeID(txn.To)

			// Ensure both accounts exist as nodes
			if err := p.upsertNode(txCtx, tenantID, caseID, fromNode, "account", txn.From); err != nil {
				return err
			}
			if err := p.upsertNode(txCtx, tenantID, caseID, toNode, "account", txn.To); err != nil {
				return err
			}

			// Create transaction edge
			edgeKey := model.TxnEdgeID(txn.TxnID)
			if err := p.upsertEdge(txCtx, tenantID, caseID, edgeKey, fromNode, toNode, "transacted"); err != nil {
				return err
			}
		}

		return nil
	})
}

func (p *PgGraphProjector) upsertNode(ctx context.Context, tenantID, caseID, nodeKey, kind, label string) error {
	nodeID := nodeKey // Use nodeKey as globally unique nodeID

	query := `
		INSERT INTO graph_nodes (node_id, tenant_id, case_id, kind, display_name, props, created_at)
		VALUES ($1, $2, $3, $4, $5, '{}', NOW())
		ON CONFLICT (node_id) DO NOTHING
	`
	_, err := p.db.GetExecutor(ctx).ExecContext(ctx, query,
		nodeID, tenantID, caseID, kind, sql.NullString{String: label, Valid: label != ""})
	return err
}

func (p *PgGraphProjector) upsertEdge(ctx context.Context, tenantID, caseID, edgeKey, fromNode, toNode, kind string) error {
	// fromNode and toNode are already node_ids (same as nodeKey)
	insertQuery := `
		INSERT INTO graph_edges (edge_id, tenant_id, case_id, from_node_id, to_node_id, kind, props, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, '{}', NOW())
		ON CONFLICT (edge_id) DO NOTHING
	`
	_, err := p.db.GetExecutor(ctx).ExecContext(ctx, insertQuery,
		edgeKey, tenantID, caseID, fromNode, toNode, kind)
	return err
}
