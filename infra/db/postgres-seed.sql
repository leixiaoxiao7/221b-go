-- 221b PostgreSQL Seed Data (for demo)

INSERT INTO cases (case_id, tenant_id, case_key, status) VALUES
('case-demo-001', 'bank-hk-01', 'HK001', 'open');

INSERT INTO transactions (txn_id, case_id, from_account, to_account, amount_minor, currency, booked_at) VALUES
('t1', 'case-demo-001', 'HK001', 'HK002', 5000000, 'HKD', '2026-03-15 10:00:00'),
('t2', 'case-demo-001', 'HK002', 'HK003', 3000000, 'HKD', '2026-03-15 14:00:00');

INSERT INTO subjects (subject_id, case_id, name_zh, name_en, account) VALUES
('subj-1', 'case-demo-001', '张伟', 'ZHANG Wei', 'HK001');
