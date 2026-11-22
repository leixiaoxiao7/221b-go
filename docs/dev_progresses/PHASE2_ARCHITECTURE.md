# Phase 2 Architecture Diagram

## System Overview: Alert Ingestion → Investigation Trigger

```
┌─────────────────────────────────────────────────────────────────────────┐
│                        External Alert Sources                            │
│  (Banks, Screening Systems, Transaction Monitoring, KYC, Case Systems)  │
└────────────────┬────────────────────────────────────────────────────────┘
                 │
                 │ JSON Alert
                 ↓
┌─────────────────────────────────────────────────────────────────────────┐
│                            KAFKA / HTTP API                              │
│                         (Port 9092 / 8000)                              │
└────────────────┬────────────────────────────────────────────────────────┘
                 │
                 │ Consume
                 ↓
    ┌────────────────────────────────────────────────────────┐
    │             Phase 1: Kafka Consumer                     │
    │         internal/biz/phase1/ingester.go                 │
    │                                                          │
    │  1. Redis Idempotency Check                            │
    │     • Key: alert:processed:{tenant}:{source}:{alert}   │
    │     • TTL: 7 days                                      │
    │                                                          │
    │  2. PostgreSQL Transaction:                            │
    │     ┌─────────────────────────────────────┐           │
    │     │ • Find or Create Case               │           │
    │     │   (by case_key, state=pending)      │           │
    │     │ • Insert Alert                       │           │
    │     │ • Insert Orders (transactions)       │           │
    │     │ • Insert Audit Event                │           │
    │     └─────────────────────────────────────┘           │
    │     ↓ COMMIT                                           │
    │                                                          │
    │  3. Graph Projection (idempotent, outside TX)          │
    │     • Create graph_nodes (accounts, subjects)          │
    │     • Create graph_edges (transactions, links)         │
    │                                                          │
    │  4. Mark in Redis (after projection)                   │
    │                                                          │
    └──────┬──────────────────────────────────────────────────┘
           │
           │ IF outcome == "created"
           │
           ↓
    ┌──────────────────────────────────────────────────────────┐
    │         🆕 Phase 2: RabbitMQ Publisher                   │
    │      internal/biz/phase1/publisher.go                    │
    │                                                           │
    │  Publish InvestigationMessage:                           │
    │  {                                                        │
    │    "case_id": "case-xyz",                                │
    │    "tenant_id": "bank-hk-01",                            │
    │    "trigger_at": "2026-11-22T12:34:56Z"                 │
    │  }                                                        │
    └──────┬───────────────────────────────────────────────────┘
           │
           │ AMQP Persistent Publish
           ↓
    ┌──────────────────────────────────────────────────────────┐
    │           RabbitMQ (localhost:5672)                      │
    │   Queue: investigation.start (durable)                   │
    │                                                           │
    │   [ msg1 | msg2 | msg3 | ... ]                          │
    │                                                           │
    │   Management UI: http://localhost:15672                  │
    └──────┬───────────────────────────────────────────────────┘
           │
           │ Consume (with manual ACK)
           ↓
    ┌──────────────────────────────────────────────────────────┐
    │       🆕 Phase 2: RabbitMQ Worker                        │
    │      internal/biz/phase1/worker.go                       │
    │                                                           │
    │  1. Parse InvestigationMessage                           │
    │                                                           │
    │  2. PostgreSQL Transaction:                              │
    │     ┌─────────────────────────────────────┐             │
    │     │ • Set RLS tenant context            │             │
    │     │ • Fetch Case by ID                  │             │
    │     │ • Validate state == "pending"       │             │
    │     │ • Update state → "running"          │             │
    │     │   (optimistic lock: version++)      │             │
    │     └─────────────────────────────────────┘             │
    │     ↓ COMMIT                                             │
    │                                                           │
    │  3. 🆕 Sign MCP Delegation Token:                        │
    │     ┌─────────────────────────────────────┐             │
    │     │ Claims:                              │             │
    │     │   sub: "system"                      │             │
    │     │   tenant_id: "bank-hk-01"            │             │
    │     │   case_id: "case-xyz"                │             │
    │     │   exp: now + 10min                   │             │
    │     │   token_type: "mcp_delegation"       │             │
    │     │   tool_whitelist: [...]              │             │
    │     └─────────────────────────────────────┘             │
    │                                                           │
    │  4. ACK RabbitMQ message                                 │
    │                                                           │
    │  5. TODO (Phase 3): Call Python Agent                    │
    │     POST http://agent:7000/investigate                   │
    │     Authorization: Bearer <MCP Token>                    │
    │     Body: {"case_id": "..."}                             │
    └──────────────────────────────────────────────────────────┘
           │
           │ (Phase 3: Agent calls back via MCP gateway)
           ↓
    [ Phase 3: MCP Agent Gateway - To Be Implemented ]
```

---

## Database Schema (PostgreSQL)

```
┌─────────────────────────────────────────────────────────────────────────┐
│                     PostgreSQL: 221b_business                            │
│                       (localhost:5432)                                   │
├─────────────────────────────────────────────────────────────────────────┤
│                                                                          │
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐                 │
│  │    cases     │  │   alerts     │  │    orders    │                 │
│  ├──────────────┤  ├──────────────┤  ├──────────────┤                 │
│  │ case_id (PK) │  │ alert_id(PK) │  │ order_id(PK) │                 │
│  │ tenant_id    │◄─┤ tenant_id    │  │ tenant_id    │                 │
│  │ case_key     │  │ case_id (FK) ├─►│ case_id (FK) │                 │
│  │ state ───────┼──► source       │  │ txn_id       │                 │
│  │   ├─pending  │  │ severity     │  │ from_account │                 │
│  │   ├─running  │  │ occurred_at  │  │ to_account   │                 │
│  │   ├─waiting  │  │ raw (JSONB)  │  │ amount_minor │                 │
│  │   └─closed   │  │ created_at   │  │ currency     │                 │
│  │ priority     │  └──────────────┘  │ txn_time     │                 │
│  │ version      │                     │ created_at   │                 │
│  │ created_at   │  ┌──────────────┐  └──────────────┘                 │
│  │ updated_at   │  │audit_events  │                                    │
│  └──────────────┘  ├──────────────┤  ┌──────────────┐                 │
│                    │ event_id(PK) │  │ graph_nodes  │                 │
│  ┌──────────────┐  │ tenant_id    │  ├──────────────┤                 │
│  │  evidences   │  │ case_id (FK) ├─►│ node_id (PK) │                 │
│  ├──────────────┤  │ operator_kind│  │ tenant_id    │                 │
│  │evidence_id PK│  │ operator_id  │  │ case_id (FK) │                 │
│  │ tenant_id    │  │ action_type  │  │ node_key     │                 │
│  │ case_id (FK) ├─►│ payload(JSONB│  │ kind         │                 │
│  │ kind         │  │ timestamp    │  │ label        │                 │
│  │ ref_id       │  └──────────────┘  │ properties   │                 │
│  │ summary      │                     └──────┬───────┘                 │
│  │ status       │  ┌──────────────┐         │                         │
│  │ created_at   │  │ graph_edges  │         │                         │
│  └──────────────┘  ├──────────────┤         │                         │
│                    │ edge_id (PK) │         │                         │
│                    │ tenant_id    │         │                         │
│                    │ case_id (FK) ├─────────┤                         │
│                    │ from_node_id ├─────────┘                         │
│                    │ to_node_id   │                                    │
│                    │ edge_type    │                                    │
│                    │ amount_minor │                                    │
│                    │ txn_time     │                                    │
│                    └──────────────┘                                    │
│                                                                          │
│  All tables have RLS (Row Level Security) enabled                      │
│  Tenant isolation via: SET app.tenant_id = 'bank-hk-01'               │
└─────────────────────────────────────────────────────────────────────────┘
```

---

## Phase 2 Components Detail

### 1. MCP Token Structure

```
┌─────────────────────────────────────────────────────────────────────────┐
│                       MCP Delegation Token                               │
│                   (JWT, HS256, 10min expiry)                            │
├─────────────────────────────────────────────────────────────────────────┤
│                                                                          │
│  Header:                                                                 │
│    { "alg": "HS256", "typ": "JWT" }                                    │
│                                                                          │
│  Payload (Claims):                                                       │
│    {                                                                     │
│      "iss": "221b-system",                                              │
│      "sub": "case-xyz",                                                 │
│      "exp": 1732281296,                    ← 10 minutes from now       │
│      "iat": 1732280696,                                                 │
│      "nbf": 1732280696,                                                 │
│      "tenant_id": "bank-hk-01",            ← Tenant isolation          │
│      "case_id": "case-xyz",                ← Case binding              │
│      "token_type": "mcp_delegation",       ← Type validation           │
│      "tool_whitelist": [                   ← Security constraint       │
│        "get_case_detail",                                               │
│        "list_alerts",                                                   │
│        "list_orders",                                                   │
│        "query_graph",                                                   │
│        "append_evidence"                                                │
│      ]                                                                   │
│    }                                                                     │
│                                                                          │
│  Signature:                                                              │
│    HMACSHA256(                                                           │
│      base64UrlEncode(header) + "." +                                   │
│      base64UrlEncode(payload),                                          │
│      secret                                                              │
│    )                                                                     │
│                                                                          │
└─────────────────────────────────────────────────────────────────────────┘

Usage in Agent Call (Phase 3):
  POST http://agent:7000/investigate
  Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJpc3M...
  Content-Type: application/json
  
  {
    "case_id": "case-xyz",
    "question": "Investigate this case for money laundering"
  }
```

### 2. RabbitMQ Message Flow

```
┌─────────────────────────────────────────────────────────────────────────┐
│                      RabbitMQ Message Structure                          │
├─────────────────────────────────────────────────────────────────────────┤
│                                                                          │
│  Queue: investigation.start                                             │
│  Properties:                                                             │
│    • Durable: true          (survives broker restart)                  │
│    • Auto-delete: false     (persists after consumers disconnect)      │
│    • Exclusive: false        (multiple consumers allowed)               │
│                                                                          │
│  Message Body (JSON):                                                    │
│  {                                                                       │
│    "case_id": "case-xyz",                                               │
│    "tenant_id": "bank-hk-01",                                           │
│    "trigger_at": "2026-11-22T12:34:56.789Z"                            │
│  }                                                                       │
│                                                                          │
│  Publishing Properties:                                                  │
│    • DeliveryMode: Persistent (2)                                       │
│    • ContentType: "application/json"                                    │
│    • Timestamp: <publish time>                                          │
│                                                                          │
│  Consumer ACK Strategy:                                                  │
│    • Manual ACK (not auto-ack)                                          │
│    • ACK after successful processing                                     │
│    • NACK + requeue on transient errors                                 │
│    • ACK + discard on permanent errors                                   │
│    • Max retries: 3 (via x-retry-count header)                         │
│                                                                          │
└─────────────────────────────────────────────────────────────────────────┘

Failure Scenarios:
  1. Case not found → ACK (discard, case may have been deleted)
  2. Case not pending → ACK (skip, already processed)
  3. DB connection error → NACK + requeue (retry)
  4. Token signing error → ACK (state already updated, log error)
```

### 3. State Machine

```
┌─────────────────────────────────────────────────────────────────────────┐
│                         Case State Transitions                           │
├─────────────────────────────────────────────────────────────────────────┤
│                                                                          │
│                         ┌───────────┐                                   │
│           Alert Ingest  │           │                                   │
│              ───────────►│  pending  │                                   │
│           (Phase 1)      │  (new)    │                                   │
│                         └─────┬─────┘                                   │
│                               │                                          │
│                               │ Worker processes                         │
│                               │ RabbitMQ message                        │
│                               │ (Phase 2)                               │
│                               ↓                                          │
│                         ┌───────────┐                                   │
│                         │  running  │                                   │
│                         │           │◄─────┐                            │
│                         └─────┬─────┘      │                            │
│                               │            │                            │
│                               │            │ Agent callback             │
│                               │            │ with intermediate          │
│                               │            │ findings (Phase 3)         │
│                               │            │                            │
│                               ↓            │                            │
│                         ┌────────────┐     │                            │
│     Agent completes     │  waiting_  ├─────┘                            │
│     investigation       │   human    │                                  │
│     ────────────────────►│  (review)  │                                  │
│     (Phase 3)           └─────┬──────┘                                  │
│                               │                                          │
│                               │ Human analyst                           │
│                               │ reviews & closes                        │
│                               │                                          │
│                               ↓                                          │
│                         ┌───────────┐                                   │
│                         │  closed   │                                   │
│                         │   (final) │                                   │
│                         └───────────┘                                   │
│                                                                          │
│  Optimistic Locking:                                                    │
│    UPDATE cases SET state='running', version=version+1                 │
│    WHERE case_id='...' AND version=<expected>                          │
│                                                                          │
│    → Prevents race conditions if multiple workers process same case    │
│                                                                          │
└─────────────────────────────────────────────────────────────────────────┘
```

---

## File Structure Map

```
221b-go/
├── cmd/
│   └── b221/
│       └── main.go ─────────────────────► Wires Phase 2 components
│                                          • Creates RabbitPublisher
│                                          • Starts RabbitWorker
│                                          • Passes to Ingester
│
├── internal/
│   ├── authn/
│   │   └── delegation.go ───────────────► 🆕 MCPTokenClaims
│   │                                      🆕 DelegationTokenIssuer
│   │                                      🆕 IssueMCPToken()
│   │                                      🆕 ValidateMCPToken()
│   │
│   ├── biz/
│   │   ├── adler/
│   │   │   └── usecase.go ──────────────► Extended with interfaces
│   │   │                                  • DelegationIssuer
│   │   │                                  • TaskPublisher
│   │   │
│   │   └── phase1/
│   │       ├── ingester.go ─────────────► Publishes to RabbitMQ
│   │       │                              (on case creation)
│   │       ├── publisher.go ────────────► RabbitPublisher interface
│   │       │                              InvestigationMessage struct
│   │       └── worker.go ───────────────► 🆕 Consumes from RabbitMQ
│   │                                      🆕 Signs MCP token
│   │                                      🆕 Updates case state
│   │
│   └── server/
│       └── rabbitmq/
│           └── publisher.go ────────────► 🆕 TaskPublisher impl
│                                          🆕 TaskMessage struct
│                                          🆕 Queue management
│
├── scripts/
│   └── phase2-dod.sh ───────────────────► 🆕 DoD verification
│
├── PHASE2_COMPLETION.md ───────────────► 🆕 Detailed summary
├── PHASE2_QUICK_REFERENCE.md ──────────► 🆕 Quick reference
└── PHASE2_ARCHITECTURE.md ─────────────► 🆕 This file

🆕 = New in Phase 2
```

---

## Sequence Diagram: End-to-End Flow

```
Alert Source   Kafka    Ingester   PostgreSQL   RabbitMQ   Worker    Agent(Phase3)
     │           │          │           │           │         │           │
     │  Alert    │          │           │           │         │           │
     ├──────────►│          │           │           │         │           │
     │           │          │           │           │         │           │
     │           │ Consume  │           │           │         │           │
     │           ├─────────►│           │           │         │           │
     │           │          │           │           │         │           │
     │           │          │ Redis: Check           │         │           │
     │           │          │ Already processed?     │         │           │
     │           │          ├───────────X           │         │           │
     │           │          │           │           │         │           │
     │           │          │ BEGIN TX  │           │         │           │
     │           │          ├──────────►│           │         │           │
     │           │          │           │           │         │           │
     │           │          │ Create Case           │         │           │
     │           │          ├──────────►│           │         │           │
     │           │          │◄──────────┤           │         │           │
     │           │          │ case_id   │           │         │           │
     │           │          │           │           │         │           │
     │           │          │ Insert Alert          │         │           │
     │           │          ├──────────►│           │         │           │
     │           │          │           │           │         │           │
     │           │          │ Insert Orders         │         │           │
     │           │          ├──────────►│           │         │           │
     │           │          │           │           │         │           │
     │           │          │ Insert Audit          │         │           │
     │           │          ├──────────►│           │         │           │
     │           │          │           │           │         │           │
     │           │          │ COMMIT    │           │         │           │
     │           │          ├──────────►│           │         │           │
     │           │          │◄──────────┤           │         │           │
     │           │          │  OK       │           │         │           │
     │           │          │           │           │         │           │
     │           │          │ Graph Projection      │         │           │
     │           │          ├──────────►│           │         │           │
     │           │          │           │           │         │           │
     │           │          │ 🆕 Publish           │         │           │
     │           │          │ InvestigationMessage  │         │           │
     │           │          ├──────────────────────►│         │           │
     │           │          │           │           │         │           │
     │           │          │ Redis: Mark processed │         │           │
     │           │          ├───────────X           │         │           │
     │           │          │           │           │         │           │
     │           │◄─────────┤           │           │         │           │
     │           │  ACK     │           │           │         │           │
     │           │          │           │           │         │           │
     │           │          │           │           │ 🆕 Consume          │
     │           │          │           │           ├────────►│           │
     │           │          │           │           │         │           │
     │           │          │           │           │    Parse message    │
     │           │          │           │           │    ┌────┴────┐      │
     │           │          │           │           │    │ case_id │      │
     │           │          │           │           │    │tenant_id│      │
     │           │          │           │           │    └─────────┘      │
     │           │          │           │           │         │           │
     │           │          │           │           │    BEGIN TX         │
     │           │          │           │           │    ├───────►│       │
     │           │          │           │           │         │           │
     │           │          │           │           │    Get Case         │
     │           │          │           │    ┌──────┤    (with RLS)      │
     │           │          │           │◄───┼──────┤         │           │
     │           │          │           │    └──────┤◄────────┤           │
     │           │          │           │           │ state=pending?      │
     │           │          │           │           │         │           │
     │           │          │           │           │    Update state     │
     │           │          │           │           │    pending→running  │
     │           │          │           │    ┌──────┤         │           │
     │           │          │           │◄───┼──────┤    (version++)      │
     │           │          │           │    └──────┤         │           │
     │           │          │           │           │         │           │
     │           │          │           │           │    COMMIT           │
     │           │          │           │    ┌──────┤         │           │
     │           │          │           │◄───┼──────┤         │           │
     │           │          │           │    └──────┤◄────────┤           │
     │           │          │           │           │    OK               │
     │           │          │           │           │         │           │
     │           │          │           │           │    🆕 Sign MCP Token│
     │           │          │           │           │    ┌────┴────┐      │
     │           │          │           │           │    │ Claims: │      │
     │           │          │           │           │    │ tenant  │      │
     │           │          │           │           │    │ case_id │      │
     │           │          │           │           │    │ expiry  │      │
     │           │          │           │           │    │ tools[] │      │
     │           │          │           │           │    └─────────┘      │
     │           │          │           │           │         │           │
     │           │          │           │           │    🆕 ACK Message   │
     │           │          │           │           │◄────────┤           │
     │           │          │           │           │         │           │
     │           │          │           │           │    TODO: Call Agent │
     │           │          │           │           │    (Phase 3)        │
     │           │          │           │           │    ├────────────────►│
     │           │          │           │           │         │           │
     │           │          │           │           │         │   POST /investigate
     │           │          │           │           │         │   Auth: Bearer <token>
     │           │          │           │           │         │           │
     │           │          │           │           │         │◄──────────┤
     │           │          │           │           │         │   202 Accepted
```

---

## Error Handling Matrix

| Error Type | Location | Action | Rationale |
|------------|----------|--------|-----------|
| **Redis unavailable** | Ingester | Continue, log warning | Alert ingestion shouldn't fail on cache issues |
| **Case already exists** | Ingester | Append to existing | Merge alerts into same investigation |
| **Alert already seen** | Ingester | Return cached ACK | Idempotency via Redis |
| **Graph projection fails** | Ingester | Return error with ACK | Allow retry, data already in DB |
| **RabbitMQ publish fails** | Ingester | Log warning, continue | Investigation can be triggered manually |
| **Case not found** | Worker | ACK & discard | Case may have been deleted |
| **Case not pending** | Worker | ACK & skip | Already being processed |
| **DB connection error** | Worker | NACK & requeue | Transient error, retry |
| **Token signing error** | Worker | ACK & log | State already updated, can't rollback |
| **Optimistic lock fail** | Worker | NACK & requeue | Race condition, retry |

---

**Last Updated**: 2026-11-22  
**Phase**: 2 - RabbitMQ + MCP Token Delegation  
**Status**: ✅ Complete

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>
