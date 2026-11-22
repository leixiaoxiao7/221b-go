# Phase 3 Index

## 📖 Documentation

Start here to understand Phase 3:

1. **[PHASE3_EXECUTIVE_SUMMARY.md](PHASE3_EXECUTIVE_SUMMARY.md)** ⭐  
   High-level overview, metrics, and results

2. **[PHASE3_COMPLETION.md](PHASE3_COMPLETION.md)**  
   Detailed completion report with all tasks

3. **[PHASE3_QUICK_REFERENCE.md](PHASE3_QUICK_REFERENCE.md)**  
   Quick reference for developers

4. **[PHASE3_PROMPT.md](PHASE3_PROMPT.md)**  
   Original requirements (reference only)

## 🔧 Implementation Files

### Core Components (New in Phase 3)

```
internal/server/rabbitmq/
├── consumer.go      ← RabbitMQ consumer framework (NEW)
└── publisher.go     ← RabbitMQ publisher (Phase 2)

internal/biz/copilot/
├── agent_invoker.go  ← Agent delegation (NEW)
├── task_handler.go   ← Task processing (NEW)
├── gate.go           ← Evidence gate (existing)
└── run.go            ← Agent run tracking (existing)

internal/mcphandler/
└── tools.go          ← 5 MCP tools (existing, verified)

internal/authn/
└── delegation.go     ← MCP token with whitelist (Phase 2)
```

## 🧪 Verification

Run the DoD verification:

```bash
./scripts/phase3-dod.sh
```

Expected output: `✅ Phase 3 DoD PASSED`

## 📊 Phase Overview

| Phase | Focus | Status |
|-------|-------|--------|
| Phase 0 | Foundation (Auth, DB, RLS) | ✅ Complete |
| Phase 1 | Kafka Ingestion | ✅ Complete |
| Phase 2 | RabbitMQ + MCP Tokens | ✅ Complete |
| **Phase 3** | **MCP Agent Gateway** | **✅ Complete** |

## 🎯 What Phase 3 Delivers

### 1. RabbitMQ Consumer Framework
- Reusable consumer pattern
- Pluggable task handlers
- Auto-ack/nack logic
- Graceful shutdown

### 2. MCP Tools Gateway (5 Tools)
- get_case_brief
- expand_neighborhood
- trace_funds
- radix_search
- propose_finding

### 3. Agent Orchestration
- Agent invoker for delegation
- Task handler for processing
- MCP token issuance
- Tool whitelist enforcement

## 🔍 Quick Navigation

### Want to understand the architecture?
→ Read [PHASE3_EXECUTIVE_SUMMARY.md](PHASE3_EXECUTIVE_SUMMARY.md) - Architecture section

### Want to see what was implemented?
→ Read [PHASE3_COMPLETION.md](PHASE3_COMPLETION.md) - Completed Tasks section

### Want code examples?
→ Read [PHASE3_QUICK_REFERENCE.md](PHASE3_QUICK_REFERENCE.md) - Components section

### Want to verify it works?
→ Run `./scripts/phase3-dod.sh`

### Want to see the code?
→ Check files in Implementation Files section above

## 🚦 System Status

After Phase 3 completion:

```
✅ Database (PostgreSQL with RLS)
✅ Authentication (JWT with delegation)
✅ Kafka ingestion pipeline
✅ RabbitMQ messaging
✅ MCP token system with whitelist
✅ 5 MCP tools for agents
✅ RabbitMQ consumer framework
✅ Agent orchestration components
```

## 📚 Reference Documents

### Internal (Created by Opus 5.5)
- [opus-5.5-complete.md](opus-5.5-complete.md) - Frozen contract
- [FAST_TRACK_DEVELOPMENT.md](FAST_TRACK_DEVELOPMENT.md) - All phases
- [DATABASE_README.md](DATABASE_README.md) - Database info
- [docs/KRATOS_ARCHITECTURE_DESIGN_V3.md](docs/KRATOS_ARCHITECTURE_DESIGN_V3.md) - Architecture

### Phase Completion Reports
- [PHASE0_SUMMARY.md](PHASE0_SUMMARY.md) - Phase 0
- [PHASE1_COMPLETION.md](PHASE1_COMPLETION.md) - Phase 1
- [PHASE2_COMPLETION.md](PHASE2_COMPLETION.md) - Phase 2
- **PHASE3_COMPLETION.md** - Phase 3 (this phase) ⭐

## 🔄 Data Flow

```
Alert → Kafka → Ingester → PostgreSQL
                    ↓
              RabbitMQ Publisher (Phase 2)
                    ↓
            investigation.start task
                    ↓
            RabbitMQ Consumer (Phase 3) ← NEW
                    ↓
              Task Handler (Phase 3) ← NEW
                    ↓
             Agent Invoker (Phase 3) ← NEW
                    ↓
           [Python Agent Service]
                    ↓
         MCP Tools (token validation)
                    ↓
              Evidence → PostgreSQL
```

## 🎓 Key Concepts

### MCP Token
- Time-limited delegation token
- Includes tool whitelist
- Validated on every tool call
- Issued when investigation starts

### Tool Whitelist
- List of allowed tools in token
- Enforced by MCP handler
- Prevents unauthorized tool access
- Part of token claims

### RLS (Row Level Security)
- Tenant isolation in PostgreSQL
- Set via `app.tenant_id` context
- Automatic filtering on all queries
- Prevents cross-tenant data access

## 💻 Development Commands

```bash
# Build
go build -o bin/b221 ./cmd/b221

# Verify Phase 3
./scripts/phase3-dod.sh

# Check infrastructure
docker ps | grep -E "rabbitmq|postgres"

# View logs
tail -f logs/b221.log

# Run tests
go test ./internal/biz/copilot/...
```

## ❓ FAQ

**Q: Does Phase 3 replace phase1.Worker?**  
A: No, phase1.Worker is a complete implementation. Phase 3 components provide building blocks and can coexist.

**Q: Are the MCP tools new?**  
A: No, they already existed in `internal/mcphandler/tools.go`. Phase 3 verified them.

**Q: What's actually new in Phase 3?**  
A: RabbitMQ consumer framework, agent invoker, and task handler.

**Q: Can I use the consumer without the task handler?**  
A: Yes! `TaskConsumer` accepts any `TaskHandler` implementation.

## 📞 Support

For issues or questions:
1. Check the [PHASE3_QUICK_REFERENCE.md](PHASE3_QUICK_REFERENCE.md) debugging section
2. Review [PHASE3_COMPLETION.md](PHASE3_COMPLETION.md) architecture notes
3. Run `./scripts/phase3-dod.sh` to verify setup

---

**Status**: ✅ Phase 3 Complete  
**Last Updated**: 2026-11-22  
**Documentation**: Complete  
**Verification**: Passing  

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>
