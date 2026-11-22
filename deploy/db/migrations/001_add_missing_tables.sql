-- =====================================================
-- Migration: Add Missing Tables for 221b
-- Version: 001
-- Description: Add alert_idempotency, agent_runs, and case_members tables
-- =====================================================

-- =====================================================
-- 1. ALERT_IDEMPOTENCY TABLE (告警去重表)
-- Purpose: Track which alerts have been processed to prevent duplicate case creation
-- =====================================================
CREATE TABLE IF NOT EXISTS alert_idempotency (
    tenant_id VARCHAR(64) NOT NULL,
    source VARCHAR(64) NOT NULL,
    alert_id VARCHAR(128) NOT NULL,
    case_id VARCHAR(64) NOT NULL,
    acked_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (tenant_id, source, alert_id)
);

CREATE INDEX idx_alert_idempotency_case_id ON alert_idempotency(case_id);
CREATE INDEX idx_alert_idempotency_acked_at ON alert_idempotency(acked_at DESC);

-- Enable RLS
ALTER TABLE alert_idempotency ENABLE ROW LEVEL SECURITY;

CREATE POLICY alert_idempotency_tenant_isolation ON alert_idempotency
    FOR ALL
    USING (tenant_id = current_setting('app.tenant_id', true));

-- =====================================================
-- 2. AGENT_RUNS TABLE (Agent 运行记录表)
-- Purpose: Track agent execution lifecycle for copilot and other agents
-- =====================================================
CREATE TABLE IF NOT EXISTS agent_runs (
    run_id VARCHAR(64) PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL,
    case_id VARCHAR(64) NOT NULL REFERENCES cases(case_id) ON DELETE CASCADE,
    thread_id VARCHAR(64),
    agent_kind VARCHAR(64) NOT NULL DEFAULT 'copilot', -- copilot, tracer, analyst
    status VARCHAR(32) NOT NULL DEFAULT 'accepted', -- accepted, running, completed, failed, cancelled
    started_by VARCHAR(64) NOT NULL,
    started_at TIMESTAMP NOT NULL,
    completed_at TIMESTAMP,
    error_message TEXT,
    context JSONB,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_agent_runs_tenant_id ON agent_runs(tenant_id);
CREATE INDEX idx_agent_runs_case_id ON agent_runs(case_id);
CREATE INDEX idx_agent_runs_status ON agent_runs(status);
CREATE INDEX idx_agent_runs_started_at ON agent_runs(started_at DESC);

-- Enable RLS
ALTER TABLE agent_runs ENABLE ROW LEVEL SECURITY;

CREATE POLICY agent_runs_tenant_isolation ON agent_runs
    FOR ALL
    USING (tenant_id = current_setting('app.tenant_id', true));

-- =====================================================
-- 3. CASE_MEMBERS TABLE (案件成员关联表)
-- Purpose: Materialized view for fast graph queries (CasesOfNode)
-- Avoids expensive JOINs across graph_nodes table
-- =====================================================
CREATE TABLE IF NOT EXISTS case_members (
    tenant_id VARCHAR(64) NOT NULL,
    case_id VARCHAR(64) NOT NULL REFERENCES cases(case_id) ON DELETE CASCADE,
    node_id VARCHAR(64) NOT NULL REFERENCES graph_nodes(node_id) ON DELETE CASCADE,
    added_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (tenant_id, case_id, node_id)
);

CREATE INDEX idx_case_members_node_id ON case_members(node_id);
CREATE INDEX idx_case_members_case_id ON case_members(case_id);

-- Enable RLS
ALTER TABLE case_members ENABLE ROW LEVEL SECURITY;

CREATE POLICY case_members_tenant_isolation ON case_members
    FOR ALL
    USING (tenant_id = current_setting('app.tenant_id', true));

-- =====================================================
-- 4. ALTER CASES TABLE - Add missing fields
-- =====================================================
DO $$
BEGIN
    -- Add closed_at field if it doesn't exist
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'cases' AND column_name = 'closed_at'
    ) THEN
        ALTER TABLE cases ADD COLUMN closed_at TIMESTAMP;
    END IF;

    -- Add submitted_by field if it doesn't exist
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'cases' AND column_name = 'submitted_by'
    ) THEN
        ALTER TABLE cases ADD COLUMN submitted_by VARCHAR(64);
    END IF;

    -- Add approved_by field if it doesn't exist
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'cases' AND column_name = 'approved_by'
    ) THEN
        ALTER TABLE cases ADD COLUMN approved_by VARCHAR(64);
    END IF;
END $$;

-- =====================================================
-- VERIFICATION
-- =====================================================
-- SELECT tablename, pg_size_pretty(pg_total_relation_size(schemaname||'.'||tablename))
-- FROM pg_tables WHERE schemaname = 'public' AND tablename IN ('alert_idempotency', 'agent_runs', 'case_members');
