# v3.0 架构概览

> 指向完整架构文档的快速索引

## 📚 完整架构文档位置

**主文档**: `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md`

**关键章节**:
- §1: 前置约束与设计原则
- §2: 系统架构总览 (数据流拓扑)
- §3: 完整目录树
- §4: 核心模块设计 (Kafka/RabbitMQ/MCP/Biz/Data)
- §5: 数据流时序 (3条完整链路)
- §6: 关键代码骨架
- §7: 配置与部署
- §8: 测试策略
- §9: 实施路径 (5阶段)

## 🎯 5条核心设计原则

### 1. Biz层Transport无关
```
internal/biz/ 不能 import:
❌ http/gRPC
❌ kafka
❌ rabbitmq
❌ mcp

✅ 只能依赖: model, repo接口, pkg工具包
```

### 2. 严格复用冻结契约
```
opus-5.5-complete.md (不修改)
  ├─ proto消息定义
  ├─ model领域结构体
  └─ repo接口定义

221b-go v3.0 (只扩展)
  ├─ 新增kafka模块
  ├─ 新增rabbitmq模块
  ├─ 新增agentgate模块
  └─ 新增postgresql实现
```

### 3. 安全边界全在Go
```
┌──────────────────────────────────┐
│         Go - 安全边界核心         │
│  ✓ JWT + MCP委托token认证         │
│  ✓ RLS租户隔离                    │
│  ✓ 角色-工具权限矩阵               │
│  ✓ audit_events全量记录           │
└──────────────────────────────────┘
              ▲
              │ MCP协议
              ▼
┌──────────────────────────────────┐
│      Python Agent (外部)          │
│  ❌ 不能直连Business-DB            │
│  ✅ 全部操作通过MCP调用Go          │
└──────────────────────────────────┘
```

### 4. 双数据库隔离
```
Business-DB (5432)               Agent-DB (5433)
┌──────────────────────┐        ┌──────────────────────┐
│ Go独占读写            │        │ Python Agent独占读写  │
│ ├─ cases             │        │ ├─ checkpoints       │
│ ├─ alerts            │        │ ├─ conversations     │
│ ├─ orders            │        │ ├─ task_records      │
│ ├─ evidences         │        │ └─ entity_merge_*    │
│ ├─ graph_nodes/edges │        │                      │
│ └─ audit_events      │        │ Go完全不连接此DB      │
└──────────────────────┘        └──────────────────────┘
```

### 5. 消息队列职责清晰
```
Kafka (数据流)
  - 银行持续推送告警
  - 高吞吐、有序、可回溯
  
         ↓ OpenOrAppend立案
         
RabbitMQ (任务队列)
  - 异步启动调查任务
  - 削峰、解耦、重试
  
         ↓ StartInvestigation
         
Agent调查 (MCP工具调用)
```

## 🏗️ 完整目录结构

参考: `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md §3`

```
221b-go/
├── internal/
│   ├── pkg/
│   │   ├── principal/             # 🆕 上下文模型
│   │   ├── authn/                 # 🆕 JWT/MCP认证
│   │   └── authz/                 # 🆕 权限校验
│   ├── server/
│   │   ├── http.go
│   │   ├── grpc.go
│   │   ├── agentgate/             # 🆕 MCP网关 :8100
│   │   ├── kafkaconsumer/         # 🆕 Kafka消费者
│   │   └── rabbitworker/          # 🆕 RabbitMQ Worker
│   ├── biz/                       # 🔒 冻结model/repo接口
│   │   ├── adler/                 # 立案、状态机
│   │   ├── observation/           # 证据图
│   │   ├── radix/                 # 外部情报
│   │   └── copilot/               # Agent协同
│   └── data/
│       ├── repo/                  # PostgreSQL Repository
│       ├── kafka/                 # 🆕 Producer
│       ├── rabbitmq/              # 🆕 Producer/Consumer
│       ├── redis/                 # 🆕 Cache/Lock/Idempotent
│       └── postgres/              # 🆕 Tx/RLS
```

## 🔄 3条数据流链路

### 链路1: Kafka告警摄入 → 立案
```
Kafka alerts.v1 → Go Consumer → Redis去重 
→ PG事务(alerts+cases+orders+graph+audit) 
→ RabbitMQ投递任务 → Commit offset
```

### 链路2: RabbitMQ任务 → 启动调查
```
RabbitMQ investigation.start → Go Worker 
→ 案件状态更新 → 生成MCP委托token 
→ HTTP回调Python Agent
```

### 链路3: Agent MCP调用 → 工具执行
```
Python Agent → MCP Gateway :8100 
→ 委托token校验 → 工具白名单 
→ case_id强制提取 → Biz层执行 
→ audit_events记录
```

## 🔐 Token双体系

### 普通用户JWT (浏览器)
```json
{
  "sub": "alice",
  "tenant": "bank-hk-01",
  "roles": ["analyst"]
}
```
✅ 可调用: 全部授权接口 (含SubmitReview审批)

### MCP委托Token (Agent)
```json
{
  "sub": "alice",
  "act": "agent-sim",
  "aud": "b221-agent",
  "tenant": "bank-hk-01",
  "case_id": "case-demo-002",  // 🔒绑定单案件
  "exp": 1732256000            // 短有效期10分钟
}
```
✅ 工具白名单: get_case_brief, expand_neighborhood, trace_funds, radix_search, propose_finding  
❌ 禁止: SubmitReview (不给Agent审批权)

## 📊 技术栈

| 组件 | 技术 | 版本 | 端口 |
|------|------|------|------|
| 框架 | Kratos | v3 | - |
| HTTP | Kratos HTTP | - | 8000 |
| gRPC | Kratos gRPC | - | 9000 |
| MCP网关 | 独立HTTP | - | 8100 |
| Business-DB | PostgreSQL | 14 | 5432 |
| Agent-DB | PostgreSQL | 14 | 5433 (❌Go不连) |
| Kafka | RedPanda | v24.2.9 | 9092 |
| RabbitMQ | RabbitMQ | 3.13 | 5672 |
| Redis | Redis | 7 | 6379 |

## 📖 相关文档

- **快速启动**: `START_HERE.md`
- **开发流程**: `MIGRATION_GUIDE.md`
- **实施指南**: `docs/IMPLEMENTATION_GUIDE.md`
- **速查表**: `docs/QUICK_REFERENCE.md`
- **冻结契约**: `opus-5.5-complete.md`
- **分层规范**: `CLAUDE.md`

---

**更新日期**: 2026-11-22  
**架构版本**: v3.0

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>
