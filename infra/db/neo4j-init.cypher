// 221b Neo4j Initialization
// The Neo4j image does not run this file on startup.
// Apply it from Neo4j Browser (http://localhost:7474) or cypher-shell.

CREATE CONSTRAINT account_id IF NOT EXISTS FOR (a:Account) REQUIRE a.id IS UNIQUE;
CREATE INDEX account_tenant IF NOT EXISTS FOR (a:Account) ON (a.tenant_id);

CREATE (a1:Account {id: 'HK001', tenant_id: 'bank-hk-01', name: 'ZHANG Wei'})
CREATE (a2:Account {id: 'HK002', tenant_id: 'bank-hk-01', name: 'LI Ming'})
CREATE (a3:Account {id: 'HK003', tenant_id: 'bank-hk-01', name: 'WANG Fang'})

CREATE (a1)-[:TRANSFERRED {txn_id: 't1', amount: 5000000, currency: 'HKD', booked_at: datetime('2026-03-15T10:00:00')}]->(a2)
CREATE (a2)-[:TRANSFERRED {txn_id: 't2', amount: 3000000, currency: 'HKD', booked_at: datetime('2026-03-15T14:00:00')}]->(a3);
