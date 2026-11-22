package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/leixiaoxiao7/221b-go/internal/pkg/principal"
)

// setRLSContext sets PostgreSQL RLS (Row Level Security) context parameters
// This enables automatic tenant isolation at the database level
func setRLSContext(ctx context.Context, tx *sql.Tx, prin *principal.Principal) error {
	// set_config is required. SET LOCAL does not accept bind parameters.
	if tenant := prin.EffectiveTenant(); tenant != "" {
		if err := setConfig(ctx, tx, "app.tenant_id", tenant); err != nil {
			return fmt.Errorf("failed to set app.tenant_id: %w", err)
		}
	}

	// supervisor 是跨租户只读角色；RLS 策略以 app.cross_tenant=1 放行他租户行。
	if prin.HasRole("supervisor") {
		if err := setConfig(ctx, tx, "app.cross_tenant", "1"); err != nil {
			return fmt.Errorf("failed to set app.cross_tenant: %w", err)
		}
	}

	if prin.Sub != "" {
		if err := setConfig(ctx, tx, "app.user_id", prin.Sub); err != nil {
			return fmt.Errorf("failed to set app.user_id: %w", err)
		}
	}

	// Set operator kind (human/agent/system) for audit trails
	operatorKind := "human"
	if prin.IsAgent() {
		operatorKind = "agent"
	}
	if prin.Sub == "system" {
		operatorKind = "system"
	}

	if err := setConfig(ctx, tx, "app.operator_kind", operatorKind); err != nil {
		return fmt.Errorf("failed to set app.operator_kind: %w", err)
	}

	return nil
}

func setConfig(ctx context.Context, tx *sql.Tx, key, value string) error {
	var out string
	err := tx.QueryRowContext(ctx, `SELECT set_config($1, $2, true)`, key, value).Scan(&out)
	if err != nil {
		return err
	}
	return nil
}

// ClearRLSContext clears RLS context parameters
// This should be called at the end of a transaction if needed
func ClearRLSContext(ctx context.Context, tx *sql.Tx) error {
	// PostgreSQL automatically clears SET LOCAL variables at transaction end
	// This function is provided for explicit clearing if needed

	_, err := tx.ExecContext(ctx, "RESET app.tenant_id")
	if err != nil {
		return fmt.Errorf("failed to reset app.tenant_id: %w", err)
	}

	_, err = tx.ExecContext(ctx, "RESET app.user_id")
	if err != nil {
		return fmt.Errorf("failed to reset app.user_id: %w", err)
	}

	_, err = tx.ExecContext(ctx, "RESET app.operator_kind")
	if err != nil {
		return fmt.Errorf("failed to reset app.operator_kind: %w", err)
	}

	return nil
}

// GetRLSContext retrieves current RLS context settings
// Useful for debugging and verification
func GetRLSContext(ctx context.Context, db Executor) (map[string]string, error) {
	result := make(map[string]string)

	// Get tenant_id
	var tenantID sql.NullString
	err := db.QueryRowContext(ctx, "SELECT current_setting('app.tenant_id', true)").Scan(&tenantID)
	if err == nil && tenantID.Valid {
		result["tenant_id"] = tenantID.String
	}

	// Get user_id
	var userID sql.NullString
	err = db.QueryRowContext(ctx, "SELECT current_setting('app.user_id', true)").Scan(&userID)
	if err == nil && userID.Valid {
		result["user_id"] = userID.String
	}

	// Get operator_kind
	var operatorKind sql.NullString
	err = db.QueryRowContext(ctx, "SELECT current_setting('app.operator_kind', true)").Scan(&operatorKind)
	if err == nil && operatorKind.Valid {
		result["operator_kind"] = operatorKind.String
	}

	return result, nil
}

// Executor interface for database operations
type Executor interface {
	ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row
}

// SetTenant sets the RLS tenant context for the current transaction or connection.
// This must be called at the start of each transaction that accesses tenant-scoped tables.
func SetTenant(ctx context.Context, exec Executor, tenantID string) error {
	if tenantID == "" {
		return fmt.Errorf("tenant_id cannot be empty")
	}
	var out string
	err := exec.QueryRowContext(ctx, `SELECT set_config($1, $2, true)`, "app.tenant_id", tenantID).Scan(&out)
	if err != nil {
		return fmt.Errorf("failed to set app.tenant_id: %w", err)
	}
	return nil
}
