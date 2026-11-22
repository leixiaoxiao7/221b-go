# 221b-Go 冻结契约 (基于重构数据库与架构 v3.0)
## Opus 5.5 完整实现规范

> **版本**: v3.0 (2026-11-22)  
> **状态**: 🔒 冻结 - 本文档定义的接口、模型、proto不可修改  
> **依据**: 重构后的PostgreSQL数据库设计 + Kratos v3架构  
> **目的**: 为Sonnet-5.5提供稳定的开发契约

---

## 📋 目录

1. [Proto定义（API契约）](#1-proto定义api契约)
2. [Domain Models（Go领域模型）](#2-domain-modelsgo领域模型)
3. [Repository接口（Biz层依赖）](#3-repository接口biz层依赖)
4. [数据库Schema（PostgreSQL）](#4-数据库schemapostgresql)
5. [事件类型目录](#5-事件类型目录)
6. [状态机定义](#6-状态机定义)
7. [安全模型](#7-安全模型)
8. [配置契约](#8-配置契约)

---

## 1. Proto定义（API契约）

### 1.1 文件结构

```
api/b221/v1/investigation.proto  # 唯一proto文件
```

### 1.2 Service定义

```protobuf
syntax = "proto3";

package b221.v1;

option go_package = "github.com/yourorg/b221/api/b221/v1;v1";

import "google/api/annotations.proto";
import "google/protobuf/timestamp.proto";
import "google/protobuf/empty.proto";

// ============ Investigation Service ============
service InvestigationService {
  // --- Case Management ---
  rpc CreateCase(CreateCaseRequest) returns (Case) {
    option (google.api.http) = { post: "/v1/cases" body: "*" };
  }
  
  rpc GetCase(GetCaseRequest) returns (Case) {
    option (google.api.http) = { get: "/v1/cases/{case_id}" };
  }
  
  rpc ListCases(ListCasesRequest) returns (ListCasesResponse) {
    option (google.api.http) = { get: "/v1/cases" };
  }
  
  rpc UpdateCase(UpdateCaseRequest) returns (Case) {
    option (google.api.http) = { patch: "/v1/cases/{case_id}" body: "*" };
  }
  
  // --- Alert Ingestion ---
  rpc IngestAlert(IngestAlertRequest) returns (IngestAlertResponse) {
    option (google.api.http) = { post: "/v1/alerts/ingest" body: "*" };
  }
  
  // --- Evidence Management ---
  rpc AddEvidence(AddEvidenceRequest) returns (Evidence) {
    option (google.api.http) = { post: "/v1/cases/{case_id}/evidence" body: "*" };
  }
  
  rpc ListEvidence(ListEvidenceRequest) returns (ListEvidenceResponse) {
    option (google.api.http) = { get: "/v1/cases/{case_id}/evidence" };
  }
  
  // --- Graph Operations ---
  rpc GetGraph(GetGraphRequest) returns (Graph) {
    option (google.api.http) = { get: "/v1/cases/{case_id}/graph" };
  }
  
  rpc TraceFunds(TraceFundsRequest) returns (TraceFundsResponse) {
    option (google.api.http) = { post: "/v1/cases/{case_id}/trace" body: "*" };
  }
  
  // --- Agent Integration ---
  rpc StartInvestigation(StartInvestigationRequest) returns (AgentRun) {
    option (google.api.http) = { post: "/v1/cases/{case_id}/investigate" body: "*" };
  }
  
  // --- Audit & Events ---
  rpc ListAuditEvents(ListAuditEventsRequest) returns (ListAuditEventsResponse) {
    option (google.api.http) = { get: "/v1/cases/{case_id}/audit" };
  }
  
  rpc WatchCase(WatchCaseRequest) returns (stream CaseEvent) {
    option (google.api.http) = { get: "/v1/cases/{case_id}/watch" };
  }
}
```

### 1.3 Message定义

```protobuf
// ============ Case Messages ============
message Case {
  string case_id = 1;
  string tenant_id = 2;
  string case_key = 3;
  string state = 4;  // pending | running | completed | closed
  string priority = 5;  // low | medium | high | critical
  string assigned_to = 6;
  string risk_suggestion = 7;
  string report_draft = 8;
  int64 version = 9;  // Optimistic lock
  google.protobuf.Timestamp created_at = 10;
  google.protobuf.Timestamp updated_at = 11;
}

message CreateCaseRequest {
  string tenant_id = 1;
  string case_key = 2;
  string priority = 3;
}

message GetCaseRequest {
  string case_id = 1;
}

message ListCasesRequest {
  string state = 1;  // Optional filter
  int32 page_size = 2;
  string page_token = 3;
}

message ListCasesResponse {
  repeated Case cases = 1;
  string next_page_token = 2;
}

message UpdateCaseRequest {
  string case_id = 1;
  string state = 2;
  string assigned_to = 3;
  string risk_suggestion = 4;
  int64 expected_version = 5;  // For optimistic locking
}

// ============ Alert Messages ============
message Alert {
  string alert_id = 1;
  string tenant_id = 2;
  string alert_type = 3;
  string severity = 4;
  string account_no = 5;
  string subject_name = 6;
  string counterparty = 7;
  int64 amount_minor = 8;
  string currency = 9;
  google.protobuf.Timestamp alert_time = 10;
  string raw_data_json = 11;  // JSON string
}

message IngestAlertRequest {
  Alert alert = 1;
  string case_key = 2;  // For case routing/creation
}

message IngestAlertResponse {
  string case_id = 1;
  bool created = 2;  // true if new case created
}

// ============ Evidence Messages ============
message Evidence {
  string evidence_id = 1;
  string tenant_id = 2;
  string case_id = 3;
  string evidence_type = 4;  // document | screenshot | api_response | agent_finding
  string title = 5;
  string content = 6;
  string metadata_json = 7;  // JSON string
  string source = 8;  // human | agent | system
  string created_by = 9;
  google.protobuf.Timestamp created_at = 10;
}

message AddEvidenceRequest {
  string case_id = 1;
  string evidence_type = 2;
  string title = 3;
  string content = 4;
  string metadata_json = 5;
}

message ListEvidenceRequest {
  string case_id = 1;
  string evidence_type = 2;  // Optional filter
}

message ListEvidenceResponse {
  repeated Evidence evidence = 1;
}

// ============ Graph Messages ============
message GraphNode {
  string node_id = 1;
  string node_key = 2;  // Business key
  string kind = 3;  // account | subject | address | phone | email | company
  string label = 4;
  string properties_json = 5;  // JSON string
}

message GraphEdge {
  string edge_id = 1;
  string from_node_id = 2;
  string to_node_id = 3;
  string edge_type = 4;  // transaction | ownership | same_name | same_address
  int64 amount_minor = 5;  // For transaction edges
  string currency = 6;
  google.protobuf.Timestamp txn_time = 7;
  string properties_json = 8;  // JSON string
}

message Graph {
  string case_id = 1;
  repeated GraphNode nodes = 2;
  repeated GraphEdge edges = 3;
  bool truncated = 4;
}

message GetGraphRequest {
  string case_id = 1;
  int32 max_nodes = 2;  // Optional limit
}

message TraceFundsRequest {
  string case_id = 1;
  string from_account = 2;
  string to_account = 3;  // Empty for open-ended trace
  google.protobuf.Timestamp since = 4;
  google.protobuf.Timestamp until = 5;
  int64 min_amount_minor = 6;
  string currency = 7;
  int32 max_hops = 8;
  int32 max_paths = 9;
}

message FundsPath {
  repeated string node_ids = 1;
  repeated string edge_ids = 2;
  repeated string txn_ids = 3;
  int64 total_amount_minor = 4;
  string currency = 5;
}

message TraceFundsResponse {
  repeated FundsPath paths = 1;
  bool truncated = 2;
}

// ============ Agent Messages ============
message AgentRun {
  string run_id = 1;
  string case_id = 2;
  string thread_id = 3;  // For LangGraph checkpointer
  string status = 4;  // accepted | running | completed | failed
  string question = 5;
  google.protobuf.Timestamp started_at = 6;
  google.protobuf.Timestamp completed_at = 7;
}

message StartInvestigationRequest {
  string case_id = 1;
  string question = 2;  // Investigation prompt
}

// ============ Audit Messages ============
message AuditEvent {
  string event_id = 1;
  string tenant_id = 2;
  string case_id = 3;
  string operator_kind = 4;  // system | human | agent
  string operator_id = 5;
  string action_type = 6;
  string payload_json = 7;  // JSON string
  google.protobuf.Timestamp timestamp = 8;
}

message ListAuditEventsRequest {
  string case_id = 1;
  int64 after_seq = 2;  // For pagination
  int32 limit = 3;
}

message ListAuditEventsResponse {
  repeated AuditEvent events = 1;
}

message WatchCaseRequest {
  string case_id = 1;
  int64 after_seq = 2;  // Resume from sequence
}

message CaseEvent {
  int64 seq = 1;
  string case_id = 2;
  string event_type = 3;
  string actor_sub = 4;
  string actor_act = 5;  // For agent delegation
  string payload_json = 6;
  bool ephemeral = 7;  // Temporary events (not persisted)
  google.protobuf.Timestamp at = 8;
}
```

---

## 2. Domain Models（Go领域模型）

### 2.1 `internal/biz/model/model.go`

```go
package model

import "time"

// ============ Case ============
type Case struct {
    CaseID         string
    TenantID       string
    CaseKey        string
    State          string  // pending | running | completed | closed
    Priority       string  // low | medium | high | critical
    AssignedTo     string
    RiskSuggestion string
    ReportDraft    string
    Version        int64   // Optimistic lock
    CreatedAt      time.Time
    UpdatedAt      time.Time
}

var (
    ErrCaseNotFound        = errors.New("case not found")
    ErrCaseVersionConflict = errors.New("case version conflict")
)

// ============ Alert ============
type Alert struct {
    AlertID      string
    TenantID     string
    CaseID       string
    AlertType    string
    Severity     string
    AccountNo    string
    SubjectName  string
    Counterparty string
    AmountMinor  int64
    Currency     string
    AlertTime    time.Time
    RawData      map[string]interface{}  // JSONB
    CreatedAt    time.Time
}

// ============ Order (Transaction) ============
type Order struct {
    OrderID      string
    TenantID     string
    CaseID       string
    TxnID        string
    AmountMinor  int64
    Currency     string
    FromAccount  string
    ToAccount    string
    TxnTime      time.Time
    DataSource   string  // alert_embedded | bank_api | manual
    RawData      map[string]interface{}  // JSONB
    CreatedAt    time.Time
    UpdatedAt    time.Time
}

// ============ Evidence ============
type Evidence struct {
    EvidenceID   string
    TenantID     string
    CaseID       string
    EvidenceType string  // document | screenshot | api_response | agent_finding
    Title        string
    Content      string
    Metadata     map[string]interface{}  // JSONB
    Source       string  // human | agent | system
    CreatedBy    string
    CreatedAt    time.Time
}

// ============ Graph ============
type GraphNode struct {
    NodeID     string
    TenantID   string
    CaseID     string
    NodeKey    string  // Business key (e.g., account number)
    Kind       string  // account | subject | address | phone | email | company
    Label      string
    Properties map[string]interface{}  // JSONB
    CreatedAt  time.Time
    UpdatedAt  time.Time
}

type GraphEdge struct {
    EdgeID      string
    TenantID    string
    CaseID      string
    FromNodeID  string
    ToNodeID    string
    EdgeType    string  // transaction | ownership | same_name | same_address
    AmountMinor int64   // For transaction edges
    Currency    string
    TxnTime     time.Time
    Properties  map[string]interface{}  // JSONB
    CreatedAt   time.Time
}

type Path struct {
    NodeIDs []string
    EdgeIDs []string
    TxnIDs  []string
}

// ============ Audit ============
type AuditEvent struct {
    EventID      string
    TenantID     string
    CaseID       string
    OperatorKind string  // system | human | agent
    OperatorID   string
    ActionType   string
    Payload      map[string]interface{}  // JSONB
    Timestamp    time.Time
}

// ============ Agent ============
type AgentRun struct {
    RunID       string
    CaseID      string
    ThreadID    string  // For LangGraph checkpointer
    Status      string  // accepted | running | completed | failed
    Question    string
    StartedAt   time.Time
    CompletedAt *time.Time
}

// ============ Utilities ============
type Clock interface {
    Now() time.Time
}

type IDGen interface {
    New(prefix string) string  // uuid for production, seq for testing
}
```

---

## 3. Repository接口（Biz层依赖）

### 3.1 `internal/biz/adler/repo.go`

```go
package adler

import (
    "context"
    "github.com/yourorg/b221/internal/biz/model"
)

// TxManager manages database transactions
type TxManager interface {
    InTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// CaseRepo manages case persistence
type CaseRepo interface {
    Create(ctx context.Context, c *model.Case) error
    Get(ctx context.Context, tenantID, caseID string) (*model.Case, error)
    FindByCaseKey(ctx context.Context, tenantID, caseKey string) (*model.Case, error)
    Update(ctx context.Context, c *model.Case, expectedVersion int64) error
    List(ctx context.Context, tenantID string, state string, pageSize int, pageToken string) ([]*model.Case, string, error)
}

// AlertRepo manages alert persistence
type AlertRepo interface {
    Create(ctx context.Context, a *model.Alert) error
    ListByCaseID(ctx context.Context, caseID string) ([]*model.Alert, error)
}

// OrderRepo manages transaction order persistence
type OrderRepo interface {
    Upsert(ctx context.Context, o *model.Order) error
    ListByCaseID(ctx context.Context, caseID string) ([]*model.Order, error)
    GetByTxnID(ctx context.Context, tenantID, txnID string) (*model.Order, error)
}

// AlertSeenRepo tracks processed alerts for idempotency
type AlertSeenRepo interface {
    Get(ctx context.Context, tenantID, alertID string) (string, bool, error)  // caseID, exists
    Put(ctx context.Context, tenantID, alertID, caseID string) error
}
```

### 3.2 `internal/biz/observation/repo.go`

```go
package observation

import (
    "context"
    "time"
    "github.com/yourorg/b221/internal/biz/model"
)

// GraphRepo manages graph data
type GraphRepo interface {
    // Node operations
    UpsertNode(ctx context.Context, n *model.GraphNode) error
    GetNode(ctx context.Context, tenantID, nodeID string) (*model.GraphNode, error)
    FindNodeByKey(ctx context.Context, tenantID, caseID, nodeKey string) (*model.GraphNode, error)
    ListNodesByCaseID(ctx context.Context, caseID string) ([]*model.GraphNode, error)
    
    // Edge operations
    UpsertEdge(ctx context.Context, e *model.GraphEdge) (created bool, err error)
    GetEdgeByTxn(ctx context.Context, tenantID, txnID string) (*model.GraphEdge, error)
    ListEdgesByCaseID(ctx context.Context, caseID string) ([]*model.GraphEdge, error)
    ListEdgesByNode(ctx context.Context, nodeID string) ([]*model.GraphEdge, error)
    
    // Trace operations
    OutTransacted(ctx context.Context, tenantID, fromAccount string, 
                  since, until time.Time, minAmount int64, currency string, 
                  limit int) ([]*model.GraphEdge, error)
}

// Projector converts alerts into graph structures (must be idempotent)
type Projector interface {
    Project(ctx context.Context, alert *model.Alert, caseID string) error
}
```

### 3.3 `internal/biz/copilot/repo.go`

```go
package copilot

import (
    "context"
    "github.com/yourorg/b221/internal/biz/model"
)

// EvidenceRepo manages evidence
type EvidenceRepo interface {
    Create(ctx context.Context, e *model.Evidence) error
    List(ctx context.Context, caseID string, evidenceType string) ([]*model.Evidence, error)
}

// AgentRunner triggers agent investigation
type AgentRunner interface {
    Start(ctx context.Context, run *model.AgentRun, delegatedToken, question string) error
}

// RunRepo manages agent runs
type RunRepo interface {
    ActiveByCase(ctx context.Context, tenantID, caseID string) (*model.AgentRun, error)
    Get(ctx context.Context, runID string) (*model.AgentRun, error)
    Save(ctx context.Context, r *model.AgentRun) error
}
```

### 3.4 `internal/biz/casefeed/repo.go`

```go
package casefeed

import (
    "context"
    "github.com/yourorg/b221/internal/biz/model"
)

// EventStore manages audit events
type EventStore interface {
    Append(ctx context.Context, ev *model.AuditEvent) error  // Must be called in InTx
    ListAfter(ctx context.Context, tenantID, caseID string, afterSeq int64, limit int) ([]*model.AuditEvent, error)
    ListAll(ctx context.Context, tenantID, caseID string) ([]*model.AuditEvent, error)
}

// Hub manages real-time event distribution
type Hub interface {
    Subscribe(tenantID, caseID string) (<-chan model.CaseEvent, func())  // returns channel and unsubscribe func
    Publish(ev model.CaseEvent)  // For ephemeral events
}
```

---

## 4. 数据库Schema（PostgreSQL）

### 4.1 核心表定义

参见 `deploy/db/business-schema.sql`:

1. **cases** - 案件主表 (RLS enabled, version for optimistic locking)
2. **alerts** - 告警表 (RLS enabled)
3. **orders** - 交易订单表 (RLS enabled, UNIQUE on txn_id)
4. **evidences** - 证据表 (RLS enabled)
5. **graph_nodes** - 图节点表 (RLS enabled, UNIQUE on case_id + node_key)
6. **graph_edges** - 图边表 (RLS enabled)
7. **audit_events** - 审计日志表 (RLS enabled, seq for ordering)
8. **users** - 用户表 (RLS enabled)
9. **roles** - 角色表
10. **user_roles** - 用户角色关联 (RLS enabled)
11. **review_requests** - 审批请求表 (RLS enabled)

### 4.2 RLS策略

所有表使用统一的RLS策略：
```sql
CREATE POLICY {table}_tenant_isolation ON {table}
    FOR ALL
    USING (tenant_id = current_setting('app.tenant_id', true));
```

### 4.3 索引策略

- `tenant_id` 索引（所有表）
- `case_id` 索引（关联表）
- `created_at DESC` 索引（时间序列查询）
- JSONB GIN索引（raw_data、properties、metadata）

---

## 5. 事件类型目录

| Event Type | Persistent | Producer | Payload Keys |
|------------|------------|----------|--------------|
| `case.created` | ✅ | adler | case_id, case_key, alert_id |
| `case.state_changed` | ✅ | adler | from_state, to_state |
| `alert.ingested` | ✅ | adler | alert_id, alert_type |
| `evidence.added` | ✅ | copilot | evidence_id, evidence_type, source |
| `graph.node_added` | ✅ | observation | node_id, kind, label |
| `graph.edge_added` | ✅ | observation | edge_id, edge_type, from_node_id, to_node_id |
| `agent.run_started` | ✅ | copilot | run_id, question |
| `agent.run_completed` | ✅ | copilot | run_id, status |
| `agent.run_failed` | ✅ | copilot | run_id, error |
| `agent.tool_called` | ✅ | mcphandler | tool, args_digest, ok |
| `agent.text_delta` | ❌ (ephemeral) | agent | text |
| `heartbeat` | ❌ (ephemeral) | WatchCase | - |

---

## 6. 状态机定义

### 6.1 Case State Transitions

```
   pending ──StartInvestigation──> running
                                       │
                   ┌───────────────────┤
                   │                   │
          (manual close)         (agent completes)
                   │                   │
                   ▼                   ▼
               closed <───────── completed
```

| From | To | Trigger | Actor |
|------|-----|---------|-------|
| pending | running | StartInvestigation | analyst |
| running | completed | agent completes successfully | agent |
| running | closed | manual close | analyst/mlro |
| completed | closed | human review | mlro |
| * | closed | force close | admin |

### 6.2 Agent Run States

```
accepted ──> running ──┬──> completed
                       └──> failed
```

---

## 7. 安全模型

### 7.1 Principal结构

```go
// internal/pkg/principal/principal.go
package principal

type Principal struct {
    Sub      string   // Username
    Act      string   // "agent-sim" for MCP delegation
    Aud      string   // "b221-api" for users, "b221-agent" for MCP
    TenantID string
    Roles    []string // analyst, mlro, admin
    CaseID   string   // MCP delegation: bound to single case
}

func (p *Principal) IsAgent() bool {
    return p.Act == "agent-sim"
}

func (p *Principal) HasRole(role string) bool {
    for _, r := range p.Roles {
        if r == role {
            return true
        }
    }
    return false
}

func With(ctx context.Context, p Principal) context.Context
func From(ctx context.Context) (Principal, bool)
```

### 7.2 JWT Claims

**User Token**:
```json
{
  "sub": "alice",
  "aud": "b221-api",
  "tenant_id": "bank-hk-01",
  "roles": ["analyst"],
  "exp": 1700000000
}
```

**MCP Delegation Token**:
```json
{
  "sub": "alice",
  "act": "agent-sim",
  "aud": "b221-agent",
  "tenant_id": "bank-hk-01",
  "case_id": "case-demo-002",
  "run_id": "run-uuid-123",
  "exp": 1700000600
}
```

### 7.3 Authorization Rules

1. **Tenant Isolation**: All repos check `tenantID` matches principal
2. **Case Binding**: MCP tokens can only access their bound `case_id`
3. **Role Requirements**:
   - `IngestAlert`: requires `ingestor` role
   - `StartInvestigation`: requires `analyst` role
   - Review/Approve: requires `mlro` role
4. **Agent Restrictions**: MCP tools extract `case_id` from token, not from args

---

## 8. 配置契约

### 8.1 `configs/config.yaml`

```yaml
server:
  http:  { addr: 0.0.0.0:8000, timeout: 10s }
  grpc:  { addr: 0.0.0.0:9000, timeout: 10s }
  agent: { addr: 0.0.0.0:8100, timeout: 30s }  # MCP gateway

auth:
  dev_secret: "${B221_DEV_JWT_SECRET:dev-only-change-me}"
  user_audience: b221-api
  agent_audience: b221-agent
  allowed_agents: [agent-sim]
  delegation_ttl: 600s  # 10 minutes

database:
  host: localhost
  port: 5432
  database: 221b_business
  username: b221
  password: dev-password-business
  max_open_conns: 50
  max_idle_conns: 10

redis:
  addr: localhost:6379
  password: dev-password-redis
  db: 0

kafka:
  enabled: false
  brokers: [localhost:9092]
  consumer_group: b221-consumer
  alert_topic: alerts.v1
  dlq_topic: alerts.dlq.v1
  max_retries: 3

rabbitmq:
  url: amqp://guest:guest@localhost:5672/
  exchange: investigation
  queue: investigation.start

agent:
  endpoint: http://localhost:7000
  timeout: 3s

watch:
  heartbeat: 15s
  max_lifetime: 30m
```

### 8.2 环境变量

| Variable | Default | Purpose |
|----------|---------|---------|
| `B221_DEV_JWT_SECRET` | dev-only-change-me | JWT signing key |
| `DB_HOST` | localhost | PostgreSQL host |
| `DB_PASSWORD` | dev-password-business | Database password |
| `KAFKA_BROKERS` | localhost:9092 | Kafka broker list |
| `AGENT_ENDPOINT` | http://localhost:7000 | Python agent URL |

---

## 9. MCP工具白名单（冻结）

MCP Gateway只暴露以下5个工具：

| Tool Name | Input | Output | Case ID Source |
|-----------|-------|--------|----------------|
| `get_case_brief` | - | CaseBrief JSON | token.case_id |
| `expand_neighborhood` | node_id, depth? | nodes[], edges[] | token.case_id |
| `trace_funds` | from_account, to_account?, since, until, min_amount?, max_hops?, max_paths? | paths[], truncated | token.case_id |
| `radix_search` | name, name_lang?, kinds[] | hits[] + evidence_id | token.case_id |
| `propose_finding` | claim, reasoning, refs[] | accepted, issues[] | token.case_id |

**安全约束**:
- 所有工具的入参**不包含** `uid`、`tenant_id`、`case_id` 字段
- `case_id` 从 `token.claims.case_id` 强制提取
- 工具白名单外的调用返回 403

---

## 10. 依赖版本锁定

| Dependency | Version | Notes |
|------------|---------|-------|
| Go | 1.26+ | Required by franz-go v1.22.3 |
| Kratos | v3.0.x | 2026-06 release |
| franz-go | v1.22.3 | Kafka client + kfake |
| MCP go-sdk | ≥ v1.7.0 | Must set `Stateless: true` |
| jwt/v5 | v5.3.x | JWT signing/parsing |
| uuid | latest | ID generation |
| lib/pq | latest | PostgreSQL driver |
| testify | latest | Testing only |

---

## 11. 测试数据（Fixture）

### 11.1 测试租户

```
tenant_id: bank-hk-01
```

### 11.2 测试用户

```
alice: analyst role
bob:   mlro role
```

### 11.3 测试案件

```
case_key: mule-001
case_key: layer-001
case_key: smurf-001
```

参见 `testdata/scenario_*.json` 完整数据。

---

## 12. 实施检查清单

### Phase 0 完成标准
- [x] Principal & JWT认证实现
- [x] PostgreSQL连接 & 事务管理
- [x] 基础Repository实现（Case/Alert/Order/Graph）
- [x] RLS策略生效验证
- [x] 单元测试通过

### Phase 1 待实现（Sonnet-5.5）
- [ ] Kafka消费者 (franz-go + DLQ)
- [ ] OpenOrAppend立案逻辑
- [ ] Projector图投影
- [ ] Redis幂等检查

### Phase 2 待实现
- [ ] RabbitMQ Worker
- [ ] MCP Token签发
- [ ] Agent回调

### Phase 3 待实现
- [ ] MCP Gateway Server
- [ ] 5个MCP工具实现
- [ ] 证据闸门

### Phase 4 待实现
- [ ] HTTP接口完善
- [ ] SSE事件流
- [ ] 前端对接

---

## 附录A: 快速命令参考

```bash
# 启动基础设施
cd deploy && ./start.sh

# 验证数据库
cd scripts && ./verify-db.sh

# 构建
make build

# 生成JWT
./bin/devtoken --user alice --tenant bank-hk-01

# 发送测试告警
./bin/alert-sim --case-key mule-001

# 查询案件
psql -U b221 -d 221b_business -c "SELECT * FROM cases;"

# 运行测试
go test -v ./internal/...
```

---

**版本**: v3.0  
**生成时间**: 2026-11-22  
**维护者**: Claude Opus 5.5  
**配套文档**: 
- `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md`
- `docs/IMPLEMENTATION_GUIDE.md`
- `FAST_TRACK_DEVELOPMENT.md`

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
