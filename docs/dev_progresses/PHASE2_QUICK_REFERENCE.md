# Phase 2 Quick Reference

## 🎯 What Phase 2 Delivers

**RabbitMQ Task Queue + MCP Token Delegation**

```
Alert → Kafka/HTTP → [Phase 1: OpenOrAppend] 
                            ↓
                     [Create Case in DB]
                            ↓
                     [Publish to RabbitMQ] ← Phase 2
                            ↓
                     [Worker Consumes]
                            ↓
                     [Sign MCP Token] ← Phase 2
                            ↓
                     [Update: pending→running]
                            ↓
                     [TODO: Call Agent] → Phase 3
```

---

## 📦 Key Components

### 1. MCP Token Issuer
**File**: `internal/authn/delegation.go`

```go
// Create issuer
issuer := authn.NewDelegationTokenIssuer("your-secret")

// Issue token (10min expiry)
token, err := issuer.IssueMCPToken(
    tenantID,
    caseID,
    []string{"get_case_detail", "list_alerts", "query_graph"},
    10*time.Minute,
)

// Validate token
claims, err := issuer.ValidateMCPToken(token)
```

**Token Contents**:
- `tenant_id`: Tenant isolation
- `case_id`: Case binding
- `tool_whitelist`: Security constraints
- `token_type`: "mcp_delegation"
- 10-minute expiry (default)

---

### 2. RabbitMQ Publisher
**File**: `internal/server/rabbitmq/publisher.go`

```go
// Create publisher
publisher, err := rabbitmq.NewTaskPublisher(
    "amqp://guest:guest@localhost:5672/",
    "investigation.start",
)

// Publish task
task := &rabbitmq.TaskMessage{
    TaskType:  "investigation.start",
    TenantID:  "bank-hk-01",
    CaseID:    "case-123",
    MCPToken:  "eyJhbGc...",
    Payload:   map[string]interface{}{"alert_id": "alert-456"},
    CreatedAt: time.Now().Format(time.RFC3339),
}
err = publisher.PublishTask(ctx, task)
```

**Queue Configuration**:
- Name: `investigation.start`
- Durable: `true` (survives broker restart)
- Delivery Mode: `Persistent`
- Auto-delete: `false`

---

### 3. Worker Integration
**Files**: 
- `internal/biz/phase1/worker.go` (consumer)
- `internal/biz/phase1/publisher.go` (publisher interface)
- `internal/biz/phase1/ingester.go` (publishes on case creation)

**Worker Flow**:
```go
// 1. Consume message from queue
msg := <-msgs

// 2. Parse investigation message
var invMsg InvestigationMessage
json.Unmarshal(msg.Body, &invMsg)

// 3. Fetch case (with RLS tenant context)
case, err := caseRepo.GetByID(ctx, invMsg.CaseID)

// 4. Check state is "pending"
if case.State != "pending" {
    return // Skip
}

// 5. Update state to "running"
case.State = "running"
caseRepo.Update(ctx, case)

// 6. Sign MCP token
token, err := jwtParser.SignMCPToken(principal, 10*time.Minute)

// 7. TODO: Call Python agent with token
```

---

## 🚀 Usage Examples

### Enable RabbitMQ
```bash
# Set environment variable
export B221_RABBIT_ENABLED=1
export B221_RABBIT_URL="amqp://guest:guest@localhost:5672/"

# Start service
./bin/b221
```

### Send Test Alert
```bash
# Using alert-sim
./bin/alert-sim --case-key phase2-test --tenant bank-hk-01

# Using curl
curl -X POST http://localhost:8000/v1/alerts/ingest \
  -H "Content-Type: application/json" \
  -d '{
    "alert_id": "test-001",
    "tenant_id": "bank-hk-01",
    "case_key": "phase2-test",
    "source": "core",
    "subjects": [{"name": "John Doe"}],
    "transactions": []
  }'
```

### Verify Queue
```bash
# Check queue depth
docker exec rabbitmq rabbitmqctl list_queues name messages

# Via management UI
open http://localhost:15672  # guest/guest
```

### Check Case State
```bash
psql -h localhost -p 5432 -U b221 -d 221b_business -c \
  "SELECT case_id, case_key, state, created_at FROM cases ORDER BY created_at DESC LIMIT 5;"

# Expected output:
#  case_id  | case_key     | state   | created_at
# ----------+--------------+---------+----------------------------
#  case-xyz | phase2-test  | running | 2026-11-22 12:34:56.789
```

---

## 🧪 Testing

### Manual Test Flow
```bash
# 1. Start dependencies
cd deploy && ./start.sh

# 2. Build
go build -o bin/b221 ./cmd/b221

# 3. Run with RabbitMQ enabled
B221_RABBIT_ENABLED=1 ./bin/b221 &
PID=$!

# 4. Wait for startup
sleep 3

# 5. Send alert
./bin/alert-sim --case-key manual-test-001 --tenant bank-hk-01

# 6. Check logs
tail -f logs/b221.log | grep -E "(investigation|rabbitmq|mcp)"

# 7. Verify case state
psql -U b221 -d 221b_business -c \
  "SELECT state FROM cases WHERE case_key='manual-test-001';"
# Expected: running

# 8. Cleanup
kill $PID
```

### Automated DoD Script
```bash
./scripts/phase2-dod.sh
```

Expected output:
```
✅ Phase 2 DoD PASSED

Phase 2 completion summary:
  ✅ Task 2.1: RabbitMQ dependency installed
  ✅ Task 2.2: MCP Token issuer implemented
  ✅ Task 2.3: RabbitMQ Publisher implemented
  ✅ Task 2.4: OpenOrAppend integration (via phase1)
  ✅ Task 2.5: Integration in main.go complete
  ✅ Project compiles successfully
```

---

## 🔧 Configuration

### Environment Variables
```bash
# RabbitMQ
B221_RABBIT_ENABLED=1                              # Enable/disable
B221_RABBIT_URL="amqp://guest:guest@localhost:5672/"  # Connection string

# Database (from Phase 0)
DB_HOST=localhost
DB_PORT=5432
DB_USER=b221
DB_PASSWORD=dev-password-business
DB_NAME=221b_business

# JWT Secret (for MCP tokens)
B221_DEV_JWT_SECRET="your-secret-key-here"  # Production: use secure secret
```

### Config File: `configs/config.yaml`
```yaml
rabbitmq:
  url: amqp://guest:guest@localhost:5672/
  exchange: investigation
  queue: investigation.start

auth:
  dev_secret: "${B221_DEV_JWT_SECRET:dev-only-change-me}"
  delegation_ttl: 600s  # 10 minutes
```

---

## 🐛 Troubleshooting

### RabbitMQ Connection Failed
```bash
# Check RabbitMQ is running
docker ps | grep rabbitmq

# Check logs
docker logs rabbitmq

# Restart RabbitMQ
docker restart rabbitmq

# Test connection
telnet localhost 5672
```

### Worker Not Consuming Messages
```bash
# Check worker started
grep "worker started" logs/b221.log

# Check consumer count
docker exec rabbitmq rabbitmqctl list_consumers

# Check queue bindings
docker exec rabbitmq rabbitmqctl list_bindings
```

### MCP Token Invalid
```bash
# Check secret consistency
# Worker and issuer must use same secret
grep "B221_DEV_JWT_SECRET" cmd/b221/main.go

# Test token manually
go run cmd/devtoken/main.go --type mcp --tenant test --case-id test-001

# Decode token (don't use in production!)
echo "eyJhbGc..." | base64 -d | jq .
```

### Case Not Transitioning to Running
```bash
# Check case state before worker
psql -U b221 -d 221b_business -c \
  "SELECT case_id, state FROM cases WHERE case_key='test';"

# Check worker logs
grep "case not pending" logs/b221.log

# Check for optimistic lock failures
grep "version conflict" logs/b221.log
```

---

## 📊 Monitoring

### Key Metrics
```
# RabbitMQ
- Queue depth: investigation.start
- Publish rate: messages/sec
- Consume rate: messages/sec
- Consumer count: should be ≥1

# Application
- MCP tokens issued: count
- Token validation failures: count
- Case transitions (pending→running): count
- Worker processing latency: histogram
```

### Health Checks
```bash
# RabbitMQ health
curl http://localhost:15672/api/health/checks/alarms
# Expected: {"status":"ok"}

# Service health
curl http://localhost:8000/health
# Expected: 200 OK
```

---

## 🔐 Security Notes

### MCP Token Security
- ✅ Time-bound: 10-minute expiry
- ✅ Case-scoped: Can't access other cases
- ✅ Tenant-isolated: Embedded tenant_id
- ✅ Tool-restricted: Whitelist enforcement
- ⚠️  Secret management: Use env vars in production
- ⚠️  Token transmission: HTTPS only in production

### RabbitMQ Security
- ⚠️  Default credentials (guest/guest): Change in production
- ✅ Durable queues: Messages persist across restarts
- ⚠️  Network exposure: Use VPN/private network in production
- ✅ TLS: amqps:// protocol available

---

## 📚 Related Documentation

- **Phase 0**: `PHASE0_SUMMARY.md` (Database, Auth, Repos)
- **Phase 1**: `PHASE1_COMPLETION.md` (Kafka, OpenOrAppend, Graph)
- **Phase 2**: `PHASE2_COMPLETION.md` (This phase - RabbitMQ, MCP tokens)
- **Architecture**: `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md`
- **Database**: `DATABASE_README.md`
- **API Contract**: `opus-5.5-complete.md`

---

## 🎯 Phase 3 Preview

**Next**: MCP Agent Gateway

Components to implement:
1. **HTTP Server** (port 8100) - MCP protocol handler
2. **5 MCP Tools**:
   - `get_case_brief` - Case + alerts + orders
   - `expand_neighborhood` - Graph BFS
   - `trace_funds` - Transaction paths
   - `radix_search` - Name/entity search
   - `propose_finding` - Evidence with gating
3. **Agent Client** - Call Python agent with MCP token
4. **Evidence Gatekeeper** - Validate findings before persistence

**Prerequisites** (✅ = complete):
- ✅ MCP token issuer
- ✅ Case/alert/order repos
- ✅ Graph projection
- ⏳ MCP protocol server
- ⏳ Tool implementations
- ⏳ Evidence gatekeeper

---

**Last Updated**: 2026-11-22  
**Status**: Phase 2 Complete ✅  
**Next**: Phase 3 (MCP Gateway)

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>
