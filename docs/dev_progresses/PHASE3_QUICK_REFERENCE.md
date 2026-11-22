# Phase 3 Quick Reference

## ✅ Verification

```bash
./scripts/phase3-dod.sh
```

## 📁 Key Files

| File | Purpose |
|------|---------|
| `internal/server/rabbitmq/consumer.go` | RabbitMQ consumer framework |
| `internal/server/rabbitmq/publisher.go` | RabbitMQ publisher (Phase 2) |
| `internal/biz/copilot/agent_invoker.go` | Agent investigation delegator |
| `internal/biz/copilot/task_handler.go` | Investigation task handler |
| `internal/mcphandler/tools.go` | 5 MCP tools implementation |
| `internal/authn/delegation.go` | MCP token with tool whitelist |

## 🔧 Components

### 1. RabbitMQ Consumer (Task 3.1)
```go
// internal/server/rabbitmq/consumer.go

consumer, err := rabbitmq.NewTaskConsumer(
    "amqp://guest:guest@localhost:5672/",
    "investigation.tasks",
    taskHandler,
    logger,
)

go consumer.Start(context.Background())
```

### 2. MCP Tools (Task 3.2)
Five tools in `internal/mcphandler/tools.go`:
1. **GetCaseBrief** - Case summary
2. **ExpandNeighborhood** - Graph expansion
3. **TraceFunds** - Fund tracing
4. **RadixSearch** - External data search
5. **ProposeFinding** - Evidence-gated findings

### 3. Agent Invoker (Task 3.3)
```go
// internal/biz/copilot/agent_invoker.go

invoker := copilot.NewAgentInvoker(logger)
err := invoker.RunInvestigation(ctx, tenantID, caseID, mcpToken)
```

### 4. Task Handler (Task 3.4)
```go
// internal/biz/copilot/task_handler.go

handler := copilot.NewInvestigationTaskHandler(agentInvoker, logger)
err := handler.HandleTask(ctx, taskMessage)
```

## 🔑 MCP Token

```go
// Issue MCP delegation token with tool whitelist
token, err := delegationIssuer.IssueMCPToken(
    tenantID,
    caseID,
    []string{"get_case_detail", "list_alerts", "append_evidence"},
    10 * time.Minute,
)

// Validate token
claims, err := delegationIssuer.ValidateMCPToken(token)
```

## 🏗️ Architecture Flow

```
1. Alert arrives → Kafka
2. Ingester creates case → PostgreSQL
3. Publisher sends task → RabbitMQ (investigation.start)
4. Worker receives task
5. Issues MCP token with tool whitelist
6. Calls Agent Service (Python) with token
7. Agent uses MCP tools via token
8. Tools validate token + whitelist
9. Evidence written → PostgreSQL
```

## 📊 Current Status

| Phase | Status | Components |
|-------|--------|------------|
| Phase 0 | ✅ Complete | Principal, JWT, PostgreSQL, RLS |
| Phase 1 | ✅ Complete | Kafka consumer, Ingester, Graph projector |
| Phase 2 | ✅ Complete | RabbitMQ publisher, MCP token issuer |
| Phase 3 | ✅ Complete | Consumer, MCP tools, Agent invoker, Task handler |

## 🧪 Testing

```bash
# Build project
go build -o bin/b221 ./cmd/b221

# Run DoD verification
./scripts/phase3-dod.sh

# Check infrastructure
docker ps | grep -E "rabbitmq|postgres"
```

## 📝 Integration Example

```go
// Example: Wire Phase 3 components into main.go

// 1. Create agent invoker
agentInvoker := copilot.NewAgentInvoker(logger)

// 2. Create task handler
taskHandler := copilot.NewInvestigationTaskHandler(agentInvoker, logger)

// 3. Create consumer
consumer, err := rabbitmq.NewTaskConsumer(
    rabbitURL,
    "investigation.tasks",
    taskHandler,
    logger,
)

// 4. Start consumer
go func() {
    if err := consumer.Start(ctx); err != nil {
        logger.Error("consumer stopped", "error", err)
    }
}()
```

## 🔍 Debugging

```bash
# Check RabbitMQ queues
curl -u guest:guest http://localhost:15672/api/queues

# Check PostgreSQL cases
psql -U b221 -d 221b_business -c "SELECT * FROM cases LIMIT 5;"

# Check logs
tail -f logs/b221.log | grep -E "investigation|mcp|agent"
```

## 🎯 Key Differences from PHASE3_PROMPT.md

The prompt described a simplified reference implementation. The actual codebase has:

- **Existing**: `phase1.Worker` for RabbitMQ message handling
- **Existing**: Complex MCP tools with radix search, graph operations
- **Created**: Reusable consumer framework (`rabbitmq.TaskConsumer`)
- **Created**: Pluggable task handler interface
- **Created**: Agent invoker for delegation

Both approaches are valid and can coexist.

---

**Quick Start**: Run `./scripts/phase3-dod.sh` to verify Phase 3 completion.

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>
