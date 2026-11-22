-- =====================================================
-- 221b Business Database Schema
-- Database: 221b_business
-- Owner: b221
-- Description: AML Investigation System - Business Database
-- =====================================================

-- Enable extensions
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- =====================================================
-- 1. CASES TABLE (案件表)
-- =====================================================
CREATE TABLE IF NOT EXISTS cases (
    case_id VARCHAR(64) PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL,
    case_key VARCHAR(128) NOT NULL,
    state VARCHAR(32) NOT NULL DEFAULT 'pending', -- pending, running, completed, closed
    priority VARCHAR(32) NOT NULL DEFAULT 'medium', -- low, medium, high, critical
    assigned_to VARCHAR(64),
    risk_suggestion TEXT,
    report_draft TEXT,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    version INTEGER NOT NULL DEFAULT 1, -- Optimistic locking
    UNIQUE(tenant_id, case_key)
);

CREATE INDEX idx_cases_tenant_id ON cases(tenant_id);
CREATE INDEX idx_cases_state ON cases(state);
CREATE INDEX idx_cases_assigned_to ON cases(assigned_to);
CREATE INDEX idx_cases_created_at ON cases(created_at DESC);

-- Enable RLS
ALTER TABLE cases ENABLE ROW LEVEL SECURITY;

-- RLS Policy: Users can only access their tenant's cases
CREATE POLICY cases_tenant_isolation ON cases
    FOR ALL
    USING (tenant_id = current_setting('app.tenant_id', true));

-- =====================================================
-- 2. ALERTS TABLE (告警表)
-- =====================================================
CREATE TABLE IF NOT EXISTS alerts (
    alert_id VARCHAR(64) PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL,
    case_id VARCHAR(64) NOT NULL REFERENCES cases(case_id) ON DELETE CASCADE,
    alert_type VARCHAR(64) NOT NULL,
    severity VARCHAR(32) NOT NULL,
    account_no VARCHAR(128),
    subject_name VARCHAR(256),
    counterparty VARCHAR(256),
    amount_minor BIGINT,
    currency VARCHAR(16),
    alert_time TIMESTAMP NOT NULL,
    raw_data JSONB,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(tenant_id, alert_id)
);

CREATE INDEX idx_alerts_tenant_id ON alerts(tenant_id);
CREATE INDEX idx_alerts_case_id ON alerts(case_id);
CREATE INDEX idx_alerts_alert_type ON alerts(alert_type);
CREATE INDEX idx_alerts_alert_time ON alerts(alert_time DESC);
CREATE INDEX idx_alerts_raw_data ON alerts USING GIN(raw_data);

-- Enable RLS
ALTER TABLE alerts ENABLE ROW LEVEL SECURITY;

CREATE POLICY alerts_tenant_isolation ON alerts
    FOR ALL
    USING (tenant_id = current_setting('app.tenant_id', true));

-- =====================================================
-- 3. ORDERS TABLE (交易订单表)
-- =====================================================
CREATE TABLE IF NOT EXISTS orders (
    order_id VARCHAR(64) PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL,
    case_id VARCHAR(64) NOT NULL REFERENCES cases(case_id) ON DELETE CASCADE,
    txn_id VARCHAR(128) NOT NULL,
    amount_minor BIGINT NOT NULL,
    currency VARCHAR(16) NOT NULL,
    from_account VARCHAR(128),
    to_account VARCHAR(128),
    txn_time TIMESTAMP,
    data_source VARCHAR(64) NOT NULL, -- alert_embedded, bank_api, manual
    raw_data JSONB,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(tenant_id, txn_id)
);

CREATE INDEX idx_orders_tenant_id ON orders(tenant_id);
CREATE INDEX idx_orders_case_id ON orders(case_id);
CREATE INDEX idx_orders_from_account ON orders(from_account);
CREATE INDEX idx_orders_to_account ON orders(to_account);
CREATE INDEX idx_orders_txn_time ON orders(txn_time DESC);

-- Enable RLS
ALTER TABLE orders ENABLE ROW LEVEL SECURITY;

CREATE POLICY orders_tenant_isolation ON orders
    FOR ALL
    USING (tenant_id = current_setting('app.tenant_id', true));

-- =====================================================
-- 4. EVIDENCES TABLE (证据表)
-- =====================================================
CREATE TABLE IF NOT EXISTS evidences (
    evidence_id VARCHAR(64) PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL,
    case_id VARCHAR(64) NOT NULL REFERENCES cases(case_id) ON DELETE CASCADE,
    evidence_type VARCHAR(64) NOT NULL, -- document, screenshot, api_response, agent_finding
    title VARCHAR(256) NOT NULL,
    content TEXT,
    metadata JSONB,
    source VARCHAR(64) NOT NULL, -- human, agent, system
    created_by VARCHAR(64) NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_evidences_tenant_id ON evidences(tenant_id);
CREATE INDEX idx_evidences_case_id ON evidences(case_id);
CREATE INDEX idx_evidences_evidence_type ON evidences(evidence_type);
CREATE INDEX idx_evidences_source ON evidences(source);

-- Enable RLS
ALTER TABLE evidences ENABLE ROW LEVEL SECURITY;

CREATE POLICY evidences_tenant_isolation ON evidences
    FOR ALL
    USING (tenant_id = current_setting('app.tenant_id', true));

-- =====================================================
-- 5. GRAPH_NODES TABLE (图节点表)
-- =====================================================
CREATE TABLE IF NOT EXISTS graph_nodes (
    node_id VARCHAR(64) PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL,
    case_id VARCHAR(64) NOT NULL REFERENCES cases(case_id) ON DELETE CASCADE,
    node_key VARCHAR(256) NOT NULL, -- Unique business key (e.g., account number)
    kind VARCHAR(64) NOT NULL, -- account, subject, address, phone, email, company
    label VARCHAR(256),
    properties JSONB,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(tenant_id, case_id, node_key)
);

CREATE INDEX idx_graph_nodes_tenant_id ON graph_nodes(tenant_id);
CREATE INDEX idx_graph_nodes_case_id ON graph_nodes(case_id);
CREATE INDEX idx_graph_nodes_kind ON graph_nodes(kind);
CREATE INDEX idx_graph_nodes_node_key ON graph_nodes(node_key);
CREATE INDEX idx_graph_nodes_properties ON graph_nodes USING GIN(properties);

-- Enable RLS
ALTER TABLE graph_nodes ENABLE ROW LEVEL SECURITY;

CREATE POLICY graph_nodes_tenant_isolation ON graph_nodes
    FOR ALL
    USING (tenant_id = current_setting('app.tenant_id', true));

-- =====================================================
-- 6. GRAPH_EDGES TABLE (图边表)
-- =====================================================
CREATE TABLE IF NOT EXISTS graph_edges (
    edge_id VARCHAR(64) PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL,
    case_id VARCHAR(64) NOT NULL REFERENCES cases(case_id) ON DELETE CASCADE,
    from_node_id VARCHAR(64) NOT NULL REFERENCES graph_nodes(node_id) ON DELETE CASCADE,
    to_node_id VARCHAR(64) NOT NULL REFERENCES graph_nodes(node_id) ON DELETE CASCADE,
    kind VARCHAR(64) NOT NULL, -- transacted, owns, controls, related_to
    properties JSONB,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_graph_edges_tenant_id ON graph_edges(tenant_id);
CREATE INDEX idx_graph_edges_case_id ON graph_edges(case_id);
CREATE INDEX idx_graph_edges_from_node ON graph_edges(from_node_id);
CREATE INDEX idx_graph_edges_to_node ON graph_edges(to_node_id);
CREATE INDEX idx_graph_edges_kind ON graph_edges(kind);

-- Enable RLS
ALTER TABLE graph_edges ENABLE ROW LEVEL SECURITY;

CREATE POLICY graph_edges_tenant_isolation ON graph_edges
    FOR ALL
    USING (tenant_id = current_setting('app.tenant_id', true));

-- =====================================================
-- 7. AUDIT_EVENTS TABLE (审计日志表)
-- =====================================================
CREATE TABLE IF NOT EXISTS audit_events (
    event_id BIGSERIAL PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL,
    case_id VARCHAR(64),
    operator_kind VARCHAR(32) NOT NULL, -- human, agent, system
    operator_id VARCHAR(64) NOT NULL,
    action VARCHAR(128) NOT NULL,
    target_type VARCHAR(64),
    target_id VARCHAR(64),
    result VARCHAR(32) NOT NULL, -- success, failure
    error_message TEXT,
    metadata JSONB,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_audit_events_tenant_id ON audit_events(tenant_id);
CREATE INDEX idx_audit_events_case_id ON audit_events(case_id);
CREATE INDEX idx_audit_events_operator_kind ON audit_events(operator_kind);
CREATE INDEX idx_audit_events_action ON audit_events(action);
CREATE INDEX idx_audit_events_created_at ON audit_events(created_at DESC);

-- Enable RLS
ALTER TABLE audit_events ENABLE ROW LEVEL SECURITY;

CREATE POLICY audit_events_tenant_isolation ON audit_events
    FOR ALL
    USING (tenant_id = current_setting('app.tenant_id', true));

-- =====================================================
-- 8. USERS TABLE (用户表)
-- =====================================================
CREATE TABLE IF NOT EXISTS users (
    user_id VARCHAR(64) PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL,
    username VARCHAR(128) NOT NULL,
    email VARCHAR(256),
    full_name VARCHAR(256),
    status VARCHAR(32) NOT NULL DEFAULT 'active', -- active, inactive, suspended
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(tenant_id, username)
);

CREATE INDEX idx_users_tenant_id ON users(tenant_id);
CREATE INDEX idx_users_username ON users(username);
CREATE INDEX idx_users_email ON users(email);

-- Enable RLS
ALTER TABLE users ENABLE ROW LEVEL SECURITY;

CREATE POLICY users_tenant_isolation ON users
    FOR ALL
    USING (tenant_id = current_setting('app.tenant_id', true));

-- =====================================================
-- 9. ROLES TABLE (角色表)
-- =====================================================
CREATE TABLE IF NOT EXISTS roles (
    role_id VARCHAR(64) PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL,
    role_name VARCHAR(128) NOT NULL,
    description TEXT,
    permissions JSONB,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(tenant_id, role_name)
);

CREATE INDEX idx_roles_tenant_id ON roles(tenant_id);

-- Enable RLS
ALTER TABLE roles ENABLE ROW LEVEL SECURITY;

CREATE POLICY roles_tenant_isolation ON roles
    FOR ALL
    USING (tenant_id = current_setting('app.tenant_id', true));

-- =====================================================
-- 10. USER_ROLES TABLE (用户角色关联表)
-- =====================================================
CREATE TABLE IF NOT EXISTS user_roles (
    user_id VARCHAR(64) NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    role_id VARCHAR(64) NOT NULL REFERENCES roles(role_id) ON DELETE CASCADE,
    tenant_id VARCHAR(64) NOT NULL,
    granted_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY(user_id, role_id)
);

CREATE INDEX idx_user_roles_user_id ON user_roles(user_id);
CREATE INDEX idx_user_roles_role_id ON user_roles(role_id);
CREATE INDEX idx_user_roles_tenant_id ON user_roles(tenant_id);

-- Enable RLS
ALTER TABLE user_roles ENABLE ROW LEVEL SECURITY;

CREATE POLICY user_roles_tenant_isolation ON user_roles
    FOR ALL
    USING (tenant_id = current_setting('app.tenant_id', true));

-- =====================================================
-- 11. REVIEW_REQUESTS TABLE (审批请求表 - 四眼原则)
-- =====================================================
CREATE TABLE IF NOT EXISTS review_requests (
    request_id VARCHAR(64) PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL,
    case_id VARCHAR(64) NOT NULL REFERENCES cases(case_id) ON DELETE CASCADE,
    requester_id VARCHAR(64) NOT NULL,
    reviewer_id VARCHAR(64),
    request_type VARCHAR(64) NOT NULL, -- close_case, escalate, dismiss
    status VARCHAR(32) NOT NULL DEFAULT 'pending', -- pending, approved, rejected
    reason TEXT,
    decision_note TEXT,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    reviewed_at TIMESTAMP
);

CREATE INDEX idx_review_requests_tenant_id ON review_requests(tenant_id);
CREATE INDEX idx_review_requests_case_id ON review_requests(case_id);
CREATE INDEX idx_review_requests_status ON review_requests(status);
CREATE INDEX idx_review_requests_reviewer_id ON review_requests(reviewer_id);

-- Enable RLS
ALTER TABLE review_requests ENABLE ROW LEVEL SECURITY;

CREATE POLICY review_requests_tenant_isolation ON review_requests
    FOR ALL
    USING (tenant_id = current_setting('app.tenant_id', true));

-- =====================================================
-- INITIAL DATA: Test Tenant and Users
-- =====================================================

-- Insert test tenant users
INSERT INTO users (user_id, tenant_id, username, email, full_name, status) VALUES
    ('user-alice', 'bank-hk-01', 'alice', 'alice@bank-hk.com', 'Alice Chen', 'active'),
    ('user-bob', 'bank-hk-01', 'bob', 'bob@bank-hk.com', 'Bob Wang', 'active'),
    ('user-charlie', 'bank-sg-01', 'charlie', 'charlie@bank-sg.com', 'Charlie Lee', 'active')
ON CONFLICT DO NOTHING;

-- Insert test roles
INSERT INTO roles (role_id, tenant_id, role_name, description, permissions) VALUES
    ('role-analyst', 'bank-hk-01', 'analyst', 'Investigation Analyst', '{"read": true, "write": true, "submit_review": false}'::jsonb),
    ('role-reviewer', 'bank-hk-01', 'reviewer', 'Case Reviewer', '{"read": true, "write": true, "submit_review": true, "approve_review": true}'::jsonb),
    ('role-admin', 'bank-hk-01', 'admin', 'System Administrator', '{"read": true, "write": true, "submit_review": true, "approve_review": true, "manage_users": true}'::jsonb)
ON CONFLICT DO NOTHING;

-- Assign roles
INSERT INTO user_roles (user_id, role_id, tenant_id) VALUES
    ('user-alice', 'role-analyst', 'bank-hk-01'),
    ('user-bob', 'role-reviewer', 'bank-hk-01')
ON CONFLICT DO NOTHING;

-- =====================================================
-- VERIFICATION QUERIES
-- =====================================================

-- Check RLS is enabled
-- SELECT schemaname, tablename, rowsecurity FROM pg_tables WHERE schemaname = 'public';

-- Check policies
-- SELECT * FROM pg_policies WHERE schemaname = 'public';

-- Test tenant isolation
-- SET app.tenant_id = 'bank-hk-01';
-- SELECT * FROM cases;

-- =====================================================
-- END OF SCHEMA
-- =====================================================
