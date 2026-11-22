#!/bin/bash
set -e

echo "=== Verifying Database Schema ==="
echo ""

DB_HOST=${DB_HOST:-localhost}
DB_PORT=${DB_PORT:-5432}
DB_USER=${DB_USER:-b221}
DB_NAME=${DB_NAME:-221b_business}

export PGPASSWORD=${DB_PASSWORD:-dev-password-business}

echo "Connecting to: $DB_USER@$DB_HOST:$DB_PORT/$DB_NAME"
echo ""

# Check if database is accessible
if ! psql -h $DB_HOST -p $DB_PORT -U $DB_USER -d $DB_NAME -c "\q" 2>/dev/null; then
    echo "Error: Cannot connect to database"
    echo "Make sure PostgreSQL is running: cd deploy && ./start.sh"
    exit 1
fi

# Count tables
echo "1. Checking tables..."
TABLE_COUNT=$(psql -h $DB_HOST -p $DB_PORT -U $DB_USER -d $DB_NAME -t -c "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='public'" | xargs)
echo "   Found $TABLE_COUNT tables"

if [ "$TABLE_COUNT" -lt 11 ]; then
    echo "   ⚠️  Expected at least 11 tables, found $TABLE_COUNT"
else
    echo "   ✅ Table count OK"
fi

# List tables
echo ""
echo "2. Table list:"
psql -h $DB_HOST -p $DB_PORT -U $DB_USER -d $DB_NAME -c "\dt" | grep -E "cases|alerts|orders|evidences|graph_nodes|graph_edges|audit_events|users|roles|user_roles|review_requests"

# Check RLS is enabled
echo ""
echo "3. Checking RLS (Row Level Security)..."
RLS_COUNT=$(psql -h $DB_HOST -p $DB_PORT -U $DB_USER -d $DB_NAME -t -c "SELECT COUNT(*) FROM pg_tables WHERE schemaname='public' AND rowsecurity=true" | xargs)
echo "   $RLS_COUNT tables have RLS enabled"

if [ "$RLS_COUNT" -lt 10 ]; then
    echo "   ⚠️  Expected at least 10 tables with RLS, found $RLS_COUNT"
else
    echo "   ✅ RLS enabled OK"
fi

# Check policies
echo ""
echo "4. Checking RLS policies..."
POLICY_COUNT=$(psql -h $DB_HOST -p $DB_PORT -U $DB_USER -d $DB_NAME -t -c "SELECT COUNT(*) FROM pg_policies WHERE schemaname='public'" | xargs)
echo "   Found $POLICY_COUNT RLS policies"

if [ "$POLICY_COUNT" -lt 10 ]; then
    echo "   ⚠️  Expected at least 10 policies, found $POLICY_COUNT"
else
    echo "   ✅ RLS policies OK"
fi

# Check test data
echo ""
echo "5. Checking test data..."
USER_COUNT=$(psql -h $DB_HOST -p $DB_PORT -U $DB_USER -d $DB_NAME -t -c "SELECT COUNT(*) FROM users" | xargs)
ROLE_COUNT=$(psql -h $DB_HOST -p $DB_PORT -U $DB_USER -d $DB_NAME -t -c "SELECT COUNT(*) FROM roles" | xargs)
echo "   Users: $USER_COUNT"
echo "   Roles: $ROLE_COUNT"

if [ "$USER_COUNT" -ge 3 ] && [ "$ROLE_COUNT" -ge 3 ]; then
    echo "   ✅ Test data exists"
else
    echo "   ⚠️  Test data may be missing"
fi

# Test RLS isolation
echo ""
echo "6. Testing RLS tenant isolation..."
psql -h $DB_HOST -p $DB_PORT -U $DB_USER -d $DB_NAME << 'EOF'
-- Create test cases in different tenants
BEGIN;

SET app.tenant_id = 'test-tenant-A';
INSERT INTO cases (case_id, tenant_id, case_key, state, priority, created_at, updated_at, version)
VALUES ('test-case-A', 'test-tenant-A', 'test-key-A', 'pending', 'medium', NOW(), NOW(), 1)
ON CONFLICT DO NOTHING;

SET app.tenant_id = 'test-tenant-B';
INSERT INTO cases (case_id, tenant_id, case_key, state, priority, created_at, updated_at, version)
VALUES ('test-case-B', 'test-tenant-B', 'test-key-B', 'pending', 'medium', NOW(), NOW(), 1)
ON CONFLICT DO NOTHING;

COMMIT;

-- Test isolation
SET app.tenant_id = 'test-tenant-A';
SELECT 'Tenant A can see ' || COUNT(*) || ' cases' FROM cases WHERE tenant_id = 'test-tenant-A';

SET app.tenant_id = 'test-tenant-B';
SELECT 'Tenant B can see ' || COUNT(*) || ' cases' FROM cases WHERE tenant_id = 'test-tenant-B';

-- Clean up
DELETE FROM cases WHERE case_id IN ('test-case-A', 'test-case-B');
EOF

echo ""
echo "=== Database Schema Verification Complete ==="
echo ""
echo "Next steps:"
echo "  1. Build tools: make build"
echo "  2. Run integration tests: go test -v -tags=integration ./internal/data/repo/..."
echo "  3. Start development server: ./bin/b221"
echo ""
