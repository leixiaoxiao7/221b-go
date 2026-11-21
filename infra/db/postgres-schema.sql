-- 221b PostgreSQL Schema
-- Target schema. The current 221b-go process does not use this database.

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

CREATE TABLE cases (
    case_id VARCHAR(64) PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL,
    case_key VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'open',
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    UNIQUE(tenant_id, case_key)
);

CREATE INDEX idx_cases_tenant ON cases(tenant_id);
CREATE INDEX idx_cases_status ON cases(status);

CREATE TABLE transactions (
    txn_id VARCHAR(64) PRIMARY KEY,
    case_id VARCHAR(64) REFERENCES cases(case_id),
    from_account VARCHAR(128) NOT NULL,
    to_account VARCHAR(128) NOT NULL,
    amount_minor BIGINT NOT NULL,
    currency VARCHAR(8) NOT NULL,
    booked_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_txns_case ON transactions(case_id);
CREATE INDEX idx_txns_from ON transactions(from_account);
CREATE INDEX idx_txns_to ON transactions(to_account);

CREATE TABLE subjects (
    subject_id VARCHAR(64) PRIMARY KEY,
    case_id VARCHAR(64) REFERENCES cases(case_id),
    name_zh VARCHAR(256),
    name_en VARCHAR(256),
    account VARCHAR(128) NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_subjects_case ON subjects(case_id);
