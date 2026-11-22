# Kratos-Go 深度架构设计方案 v3.0
## 基于重构数据库、对接Kafka/RabbitMQ/MCP、支持多前端

> **版本**: v3.0  
> **日期**: 2026-11-22  
> **基础契约**: opus-5.5-complete.md (冻结，只扩展不修改)  
> **数据库**: Business-DB PostgreSQL (完整schema)  
> **中间件**: Kafka (告警摄入) + RabbitMQ (任务队列) + Redis (缓存/锁)

---

## 📋 目录

1. [前置约束与设计原则](#1-前置约束与设计原则)
2. [系统架构总览](#2-系统架构总览)
3. [完整目录树](#3-完整目录树)
4. [核心模块设计](#4-核心模块设计)
5. [数据流时序](#5-数据流时序)
6. [关键代码骨架](#6-关键代码骨架)
7. [配置与部署](#7-配置与部署)
8. [测试策略](#8-测试策略)
9. [实施路径](#9-实施路径)

---

## 1. 前置约束与设计原则

### 1.1 冻结契约（来自opus-5.5-complete.md）

**严格复用，不修改以下定义：**

1. ✅ **Proto消息定义** (`api/b221/v1/investigation.proto`)
   - 所有Request/Response message
   - ErrorReason枚举
   - Service接口签名

2. ✅ **领域模型** (`internal/biz/model/`)
   - Case、Alert、Order、Evidence、GraphNode、GraphEdge结构体
   - Repo接口定义

3. ✅ **错误定义** (`internal/biz/errs/`)
   - ErrCaseNotFound、ErrInvalidState等错误变量

**扩展原则**：
- 可以新增message、字段、方法
- 可以新增模块（kafka、rabbitmq、agentgate）
- 不修改已有冻结定义

### 1.2 Demo环境技术栈

| 组件 | 技术选型 | 端口 | 职责 |
|------|---------|------|------|
| **Business-DB** | PostgreSQL 14 | 5432 | Go独占读写，完整业务数据 |
| **Agent-DB** | PostgreSQL 14 | 5433 | ❌ Go不连接，Python Agent维护 |
| **Kafka** | RedPanda | 9092 | 告警数据流摄入 |
| **RabbitMQ** | RabbitMQ 3.13 | 5672 | 异步任务队列 |
| **Redis** | Redis 7 | 6379 | 缓存、分布式锁、去重 |
| **HTTP** | Kratos HTTP | 8000 | 前端接入 |
| **gRPC** | Kratos gRPC | 9000 | 内部RPC |
| **MCP Gateway** | 独立HTTP | 8100 | Agent专用门 |

### 1.3 核心设计原则

#### 原则1: Biz层Transport无关

```go
// ✅ 正确：biz层不import任何transport
package biz

type AdlerUsecase struct {
    repo CaseRepo
    tx   TxManager
}

// ❌ 错误：biz层不能import这些
// import "github.com/go-kratos/kratos/v3/transport/http"
// import "google.golang.org/grpc"
// import "github.com/twmb/franz-go/pkg/kgo"
```

**所有入口（HTTP/gRPC/MCP/Kafka）都只调用biz的usecase接口**

#### 原则2: 安全边界全在Go

```
┌─────────────────────────────────────────┐
│         Go Kratos - 安全边界核心          │
│  ┌─────────────────────────────────┐    │
│  │ 鉴权: JWT + MCP委托token         │    │
│  │ 授权: RLS租户隔离 + 角色权限      │    │
│  │ 审计: 全部operator_kind记录      │    │
│  └─────────────────────────────────┘    │
└─────────────────────────────────────────┘
              ▲
              │ MCP协议
              ▼
┌─────────────────────────────────────────┐
│      Python Agent (外部服务)             │
│  ❌ 不能直连Business-DB                  │
│  ✅ 全部操作通过MCP调用Go                │
└─────────────────────────────────────────┘
```

#### 原则3: 双数据库边界清晰

```
Business-DB (5432)               Agent-DB (5433)
┌──────────────────────┐        ┌──────────────────────┐
│ Go独占读写            │        │ Python Agent独占读写  │
│ ├─ cases             │        │ ├─ checkpoints       │
│ ├─ alerts            │        │ ├─ conversations     │
│ ├─ orders            │        │ ├─ task_records      │
│ ├─ evidences         │        │ ├─ investigation_*   │
│ ├─ graph_nodes       │        │ └─ entity_merge_*    │
│ ├─ graph_edges       │        │                      │
│ ├─ audit_events      │        │ Go完全不连接此DB      │
│ └─ 权限表            │        │                      │
└──────────────────────┘        └──────────────────────┘
```

#### 原则4: 消息队列职责分离

```
Kafka: 数据流 (告警/交易持续推送)
  - Topic: alerts.v1
  - Key: tenant_id:case_key
  - 高吞吐、有序、可回溯

         ↓ OpenOrAppend立案
         
RabbitMQ: 任务队列 (异步业务任务)
  - Queue: investigation.start
  - 削峰、解耦、重试
  - 不携带完整业务数据，只传case_id

         ↓ StartInvestigation
         
Agent调查 (MCP调用Go工具)
```

---

## 2. 系统架构总览

### 2.1 完整数据流拓扑

```
┌─────────────┐                    ┌────────────────────────┐
│ 银行系统     │                    │ Python AI-Agent服务     │
│ (模拟)      │                    │ (外部独立部署)           │
└──────┬──────┘                    └───────────┬────────────┘
       │ Alert JSON                             │
       ↓                                        │
┌─────────────────┐                            │
│ Kafka           │                            │
│ alerts.v1 topic │                            │
└────────┬────────┘                            │
         │                                     │
         │ 消费                                 │ MCP over HTTP
         ↓                                     │ (委托token)
┌────────────────────────────────────────────┐│
│        Go Kratos 221b-B221 主服务           ││
│                                             ││
│  ┌──────────────────────────────────────┐  ││
│  │ internal/server/                     │  ││
│  │ ├─ http (8000)      ◄────────────────┼──┼─── 浏览器前端
│  │ │   └─ SSE WatchCase                 │  ││    (分析师/客户)
│  │ ├─ grpc (9000)      ◄────────────────┼──┼─── 内部服务
│  │ ├─ agentgate (8100) ◄────────────────┼──┘
│  │ │   └─ MCP协议处理                    │  │
│  │ ├─ kafkaconsumer                     │  │
│  │ │   └─ Alert消费者                    │  │
│  │ └─ rabbitworker                      │  │
│  │     └─ 任务消费者                      │  │
│  └──────────────────────────────────────┘  │
│                    ↓                        │
│  ┌──────────────────────────────────────┐  │
│  │ internal/service/                    │  │
│  │   InvestigationService (薄编排层)     │  │
│  └──────────────────────────────────────┘  │
│                    ↓                        │
│  ┌──────────────────────────────────────┐  │
│  │ internal/biz/ (核心业务逻辑)          │  │
│  │ ├─ adler/      立案、状态机、审批     │  │
│  │ ├─ observation/ 证据图、资金追踪      │  │
│  │ ├─ radix/      外部情报搜索           │  │
│  │ ├─ copilot/    Agent协同、证据闸门    │  │
│  │ └─ authz/      权限校验               │  │
│  └──────────────────────────────────────┘  │
│                    ↓                        │
│  ┌──────────────────────────────────────┐  │
│  │ internal/data/ (存储与适配器)         │  │
│  │ ├─ repo/       PG Repository实现      │  │
│  │ ├─ kafka/      Producer               │  │
│  │ ├─ rabbitmq/   Producer/Consumer      │  │
│  │ ├─ redis/      Cache/Lock             │  │
│  │ └─ adapter/    外部适配器Mock          │  │
│  └──────────────────────────────────────┘  │
└─────────────────────┬──────────────────────┘
                      │
                      ↓
        ┌──────────────────────────┐
        │ Business-DB PostgreSQL   │
        │ (14张表，RLS租户隔离)     │
        └──────────────────────────┘
              ┌──────────────────┐
              │ Redis (缓存/锁)   │
              └──────────────────┘
        ┌──────────────────────────┐
        │ RabbitMQ (任务队列)       │
        └──────────────────────────┘
```

### 2.2 Token双体系

```
┌────────────────────────────────────────────────────┐
│ Token类型1: 普通用户JWT (浏览器前端)                │
│ ┌────────────────────────────────────────────────┐ │
│ │ Header: {"alg": "HS256", "typ": "JWT"}        │ │
│ │ Payload: {                                     │ │
│ │   "sub": "alice",                              │ │
│ │   "tenant": "bank-hk-01",                      │ │
│ │   "roles": ["analyst"],                        │ │
│ │   "exp": 1732262400                            │ │
│ │ }                                              │ │
│ └────────────────────────────────────────────────┘ │
│ 可以调用: 全部授权接口 (包括SubmitReview审批)       │
└────────────────────────────────────────────────────┘

┌────────────────────────────────────────────────────┐
│ Token类型2: MCP委托Token (Python Agent)            │
│ ┌────────────────────────────────────────────────┐ │
│ │ Payload: {                                     │ │
│ │   "sub": "alice",           # 原始操作人       │ │
│ │   "act": "agent-sim",       # 代理主体标识     │ │
│ │   "aud": "b221-agent",                         │ │
│ │   "tenant": "bank-hk-01",                      │ │
│ │   "case_id": "case-demo-002", # 绑定单案件    │ │
│ │   "exp": 1732256000         # 短有效期10分钟   │ │
│ │ }                                              │ │
│ └────────────────────────────────────────────────┘ │
│ 工具白名单:                                         │
│   ✅ get_case_brief, expand_neighborhood           │
│   ✅ trace_funds, radix_search, propose_finding    │
│   ❌ SubmitReview (禁止Agent审批)                  │
│                                                    │
│ 安全机制:                                          │
│   - case_id从token claim强制提取，不信任入参       │
│   - 跨案件访问被token绑定阻止                       │
│   - 所有调用写入audit_events, operator_kind=agent │
└────────────────────────────────────────────────────┘
```

---

## 3. 完整目录树

```
221b-go/
├── api/b221/v1/
│   └── investigation.proto          # 🔒 冻结契约，新增只扩展
│
├── cmd/
│   ├── b221/
│   │   ├── main.go                  # 主进程入口
│   │   ├── app.go                   # 手写依赖注入newApp()
│   │   └── flags.go                 # 配置开关: kafka/rabbit/mcp
│   ├── devtoken/
│   │   └── main.go                  # 签发开发JWT/MCP委托token
│   ├── alert-sim/
│   │   └── main.go                  # 模拟银行发送Alert到Kafka
│   └── agent-sim/
│       └── main.go                  # 模拟Agent MCP客户端
│
├── configs/
│   ├── config.yaml                  # 统一配置
│   └── config-dev.yaml              # 开发环境配置
│
├── deploy/
│   ├── docker-compose.yaml          # 全部中间件
│   └── db/
│       └── business-schema.sql      # Business-DB完整schema
│
├── internal/
│   ├── conf/
│   │   └── conf.proto               # 配置定义
│   │
│   ├── pkg/
│   │   ├── principal/               # 🆕 Principal上下文模型
│   │   │   └── principal.go         # sub/act/tenant/roles/case_id
│   │   ├── authn/                   # 🆕 认证
│   │   │   ├── jwt.go               # JWT解析器
│   │   │   ├── mcp_token.go         # MCP委托token解析器
│   │   │   ├── http_filter.go       # HTTP认证Filter
│   │   │   └── grpc_interceptor.go  # gRPC认证Interceptor
│   │   ├── authz/                   # 🆕 授权
│   │   │   ├── permission.go        # 权限校验逻辑
│   │   │   ├── role_tools.go        # 角色-工具映射
│   │   │   └── tenant_isolation.go  # 租户隔离检查
│   │   ├── clock/
│   │   │   └── clock.go             # 时钟抽象
│   │   ├── idgen/
│   │   │   └── idgen.go             # ID生成抽象
│   │   └── errdefs/
│   │       └── errors.go            # 业务错误定义
│   │
│   ├── server/
│   │   ├── http.go                  # HTTP服务器
│   │   ├── grpc.go                  # gRPC服务器
│   │   ├── agentgate/               # 🆕 MCP Agent网关
│   │   │   ├── server.go            # 独立listener:8100
│   │   │   ├── handler.go           # MCP协议处理
│   │   │   ├── tools.go             # MCP工具白名单映射
│   │   │   └── auth.go              # 委托token校验
│   │   ├── kafkaconsumer/           # 🆕 Kafka消费者
│   │   │   ├── consumer.go          # franz-go消费者
│   │   │   ├── alert_handler.go     # Alert处理逻辑
│   │   │   └── dlq.go               # DLQ处理
│   │   └── rabbitworker/            # 🆕 RabbitMQ Worker
│   │       ├── worker.go            # Worker主循环
│   │       └── investigation_task.go # 调查任务处理
│   │
│   ├── service/
│   │   └── investigation.go         # InvestigationService (薄编排)
│   │
│   ├── biz/
│   │   ├── model/                   # 🔒 领域模型 (冻结)
│   │   │   ├── case.go              # Case结构体
│   │   │   ├── alert.go             # Alert结构体
│   │   │   ├── order.go             # Order结构体
│   │   │   ├── evidence.go          # Evidence结构体
│   │   │   ├── graph.go             # GraphNode/GraphEdge
│   │   │   └── audit.go             # AuditEvent结构体
│   │   ├── errs/                    # 🔒 错误定义 (冻结)
│   │   │   └── errors.go            # ErrCaseNotFound等
│   │   ├── adler/                   # 立案、状态机、审批
│   │   │   ├── usecase.go           # AdlerUsecase
│   │   │   ├── open_or_append.go    # 立案/并案逻辑
│   │   │   ├── statemachine.go      # 案件状态机
│   │   │   ├── review.go            # SubmitReview四眼原则
│   │   │   ├── projector.go         # Alert→Graph投影
│   │   │   └── repo.go              # Repo接口定义
│   │   ├── observation/             # 证据图
│   │   │   ├── usecase.go           # ObservationUsecase
│   │   │   ├── get_graph.go         # GetGraph邻域查询
│   │   │   ├── trace_funds.go       # TraceFunds资金链
│   │   │   ├── limits.go            # 参数封顶
│   │   │   └── repo.go              # GraphRepo接口
│   │   ├── radix/                   # 外部情报
│   │   │   ├── usecase.go           # RadixUsecase
│   │   │   ├── search.go            # Search接口
│   │   │   └── adapter.go           # Adapter接口定义
│   │   ├── copilot/                 # Agent协同
│   │   │   ├── usecase.go           # CopilotUsecase
│   │   │   ├── start_investigation.go # 启动调查
│   │   │   ├── gate.go              # 证据闸门
│   │   │   └── mcp_delegate.go      # MCP委托token签发
│   │   ├── authz/                   # 权限业务逻辑
│   │   │   ├── usecase.go           # AuthzUsecase
│   │   │   └── check_permission.go  # 权限检查
│   │   └── txmanager/               # 事务抽象
│   │       └── tx.go                # TxManager接口
│   │
│   └── data/
│       ├── data.go                  # *Data共享客户端
│       ├── repo/                    # Repository实现
│       │   ├── case_repo.go         # CaseRepo→PG
│       │   ├── alert_repo.go        # AlertRepo→PG
│       │   ├── order_repo.go        # OrderRepo→PG
│       │   ├── evidence_repo.go     # EvidenceRepo→PG
│       │   ├── graph_repo.go        # GraphRepo→PG
│       │   ├── audit_repo.go        # AuditRepo→PG (只INSERT)
│       │   ├── user_repo.go         # UserRepo→PG
│       │   └── role_repo.go         # RoleRepo→PG
│       ├── kafka/                   # 🆕 Kafka
│       │   ├── producer.go          # Alert生产者
│       │   └── consumer_helper.go   # 消费辅助
│       ├── rabbitmq/                # 🆕 RabbitMQ
│       │   ├── producer.go          # 任务生产者
│       │   ├── consumer.go          # 消费者辅助
│       │   └── dlq.go               # 死信队列
│       ├── redis/                   # 🆕 Redis
│       │   ├── cache.go             # 缓存操作
│       │   ├── lock.go              # 分布式锁
│       │   └── idempotent.go        # alert_id去重
│       ├── adapter/                 # 外部适配器
│       │   ├── bankadapter_mock.go  # Mock银行适配器
│       │   └── radix_fixture.go     # Radix Fixture
│       └── postgres/                # PG辅助
│           ├── tx.go                # 事务实现
│           └── rls.go               # RLS上下文设置
│
├── testdata/
│   ├── scenario_mule.json           # 测试剧本
│   └── fixtures/                    # 测试Fixture
│
├── scripts/
│   ├── init-business-db.sh          # 初始化Business-DB
│   └── verify-db.sh                 # 验证数据库
│
├── Makefile                         # 构建脚本
├── go.mod
├── go.sum
├── buf.yaml                         # Buf配置
├── buf.gen.yaml                     # Proto生成配置
└── docker-compose.yaml              # → deploy/docker-compose.yaml
```

---

## 4. 核心模块设计

### 4.1 Kafka消费者模块

**文件**: `internal/server/kafkaconsumer/consumer.go`

```go
package kafkaconsumer

import (
    "context"
    "encoding/json"
    "github.com/twmb/franz-go/pkg/kgo"
    v1 "github.com/yourname/b221/api/b221/v1"
    "github.com/yourname/b221/internal/biz/adler"
    "github.com/yourname/b221/internal/data/redis"
)

type AlertConsumer struct {
    client    *kgo.Client
    adler     *adler.AdlerUsecase
    idempotent *redis.IdempotentChecker
    dlq       *DLQProducer
}

func (c *AlertConsumer) Start(ctx context.Context) error {
    for {
        fetches := c.client.PollFetches(ctx)
        if errs := fetches.Errors(); len(errs) > 0 {
            // 处理错误
            continue
        }
        
        fetches.EachPartition(func(p kgo.FetchTopicPartition) {
            for _, record := range p.Records {
                if err := c.handleAlert(ctx, record); err != nil {
                    // DLQ处理
                    c.dlq.Send(ctx, record, err)
                } else {
                    // 成功才commit
                    c.client.CommitRecords(ctx, record)
                }
            }
        })
    }
}

func (c *AlertConsumer) handleAlert(ctx context.Context, record *kgo.Record) error {
    // 1. 解析Alert
    var alert v1.Alert
    if err := json.Unmarshal(record.Value, &alert); err != nil {
        return err // 解析失败→DLQ
    }
    
    // 2. Redis幂等检查
    if c.idempotent.IsProcessed(ctx, alert.AlertId) {
        return nil // 跳过重复
    }
    
    // 3. 调用biz层OpenOrAppend
    _, err := c.adler.OpenOrAppend(ctx, &alert)
    if err != nil {
        // 业务错误重试or DLQ
        return err
    }
    
    // 4. 标记已处理
    c.idempotent.MarkProcessed(ctx, alert.AlertId)
    
    return nil
}
```

**关键点**：
1. ✅ 使用franz-go原生API
2. ✅ Redis做alert_id幂等
3. ✅ 解析失败直接DLQ，不重试
4. ✅ 业务成功才commit offset

### 4.2 RabbitMQ Worker模块

**文件**: `internal/server/rabbitworker/worker.go`

```go
package rabbitworker

import (
    "context"
    "encoding/json"
    amqp "github.com/rabbitmq/amqp091-go"
    "github.com/yourname/b221/internal/biz/copilot"
)

type InvestigationTask struct {
    CaseID    string `json:"case_id"`
    TenantID  string `json:"tenant_id"`
    TriggerAt string `json:"trigger_at"`
}

type InvestigationWorker struct {
    conn    *amqp.Connection
    channel *amqp.Channel
    copilot *copilot.CopilotUsecase
}

func (w *InvestigationWorker) Start(ctx context.Context) error {
    msgs, err := w.channel.Consume(
        "investigation.start", // queue
        "",                    // consumer
        false,                 // auto-ack (手动ack)
        false,                 // exclusive
        false,                 // no-local
        false,                 // no-wait
        nil,                   // args
    )
    if err != nil {
        return err
    }
    
    for msg := range msgs {
        if err := w.handleTask(ctx, msg); err != nil {
            // 重试逻辑
            retryCount := getRetryCount(msg.Headers)
            if retryCount < 3 {
                msg.Nack(false, true) // requeue
            } else {
                msg.Nack(false, false) // 进死信队列
            }
        } else {
            msg.Ack(false) // 成功
        }
    }
    return nil
}

func (w *InvestigationWorker) handleTask(ctx context.Context, msg amqp.Delivery) error {
    var task InvestigationTask
    if err := json.Unmarshal(msg.Body, &task); err != nil {
        return err
    }
    
    // 调用biz层StartInvestigation
    return w.copilot.StartInvestigation(ctx, task.CaseID)
}
```

**关键点**：
1. ✅ 手动ack，成功才确认
2. ✅ 失败重试最多3次
3. ✅ 重试耗尽进死信队列
4. ✅ Worker只调用biz层，不实现业务逻辑

### 4.3 MCP Agent网关

**文件**: `internal/server/agentgate/handler.go`

```go
package agentgate

import (
    "context"
    "net/http"
    mcp "github.com/modelcontextprotocol/go-sdk"
    "github.com/yourname/b221/internal/biz/copilot"
    "github.com/yourname/b221/internal/biz/observation"
    "github.com/yourname/b221/internal/pkg/authn"
    "github.com/yourname/b221/internal/pkg/principal"
)

type MCPGateway struct {
    server      *mcp.Server
    copilot     *copilot.CopilotUsecase
    observation *observation.ObservationUsecase
    tokenParser *authn.MCPTokenParser
}

// 工具白名单
var allowedTools = map[string]bool{
    "get_case_brief":       true,
    "expand_neighborhood":  true,
    "trace_funds":          true,
    "radix_search":         true,
    "propose_finding":      true,
    // ❌ SubmitReview不在白名单
}

func (g *MCPGateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    // 1. 解析MCP委托token
    token := r.Header.Get("Authorization")
    principal, err := g.tokenParser.ParseMCPToken(token)
    if err != nil {
        http.Error(w, "Invalid MCP token", http.StatusUnauthorized)
        return
    }
    
    // 2. 注入Principal到context
    ctx := principal.IntoContext(r.Context())
    
    // 3. MCP Server处理
    g.server.ServeHTTP(w, r.WithContext(ctx))
}

// MCP工具: get_case_brief
func (g *MCPGateway) handleGetCaseBrief(ctx context.Context, args map[string]interface{}) (interface{}, error) {
    // 🔥 case_id强制从token提取，不信任入参
    p := principal.FromContext(ctx)
    caseID := p.CaseID // 从委托token claim读取
    
    // 调用biz层
    caseObj, err := g.copilot.GetCaseBrief(ctx, caseID)
    if err != nil {
        return nil, err
    }
    
    // 写审计事件 operator_kind=agent
    // (在biz层内部完成)
    
    return caseObj, nil
}

// MCP工具: propose_finding (证据闸门)
func (g *MCPGateway) handleProposeFinding(ctx context.Context, args map[string]interface{}) (interface{}, error) {
    p := principal.FromContext(ctx)
    caseID := p.CaseID
    
    claim := args["claim"].(string)
    reasoning := args["reasoning"].(string)
    
    // 调用biz层证据闸门
    result, err := g.copilot.ProposeFinding(ctx, caseID, claim, reasoning)
    if err != nil {
        return nil, err
    }
    
    return result, nil
}
```

**安全机制**：
1. ✅ 只接受MCP委托token
2. ✅ 工具白名单强制校验
3. ✅ case_id从token强制提取，防止越权
4. ✅ 所有调用写audit_events (operator_kind=agent)

### 4.4 Biz层 - Adler (立案核心)

**文件**: `internal/biz/adler/open_or_append.go`

```go
package adler

import (
    "context"
    v1 "github.com/yourname/b221/api/b221/v1"
    "github.com/yourname/b221/internal/biz/model"
    "github.com/yourname/b221/internal/biz/txmanager"
)

type AdlerUsecase struct {
    caseRepo     model.CaseRepo
    alertRepo    model.AlertRepo
    orderRepo    model.OrderRepo
    graphRepo    model.GraphRepo
    auditRepo    model.AuditRepo
    txManager    txmanager.TxManager
    projector    *Projector
    rabbitProd   RabbitProducer // 🆕 RabbitMQ生产者
}

func (uc *AdlerUsecase) OpenOrAppend(ctx context.Context, alert *v1.Alert) (*model.Case, error) {
    var caseObj *model.Case
    
    // 🔥 全部操作在一个数据库事务内
    err := uc.txManager.InTx(ctx, func(txCtx context.Context) error {
        // 1. 写入alerts表
        if err := uc.alertRepo.Create(txCtx, alert); err != nil {
            return err
        }
        
        // 2. 立案或并案
        existing, err := uc.caseRepo.FindByCaseKey(txCtx, alert.TenantId, alert.CaseKey)
        if err == nil {
            // 并案: 更新existing
            caseObj = existing
        } else {
            // 立案: 创建新案件
            caseObj = &model.Case{
                CaseID:   uc.idgen.NewCaseID(),
                TenantID: alert.TenantId,
                State:    "pending",
                // ...
            }
            if err := uc.caseRepo.Create(txCtx, caseObj); err != nil {
                return err
            }
        }
        
        // 3. 解析Alert.txn → orders表
        for _, txn := range alert.Transactions {
            order := &model.Order{
                OrderID:    txn.TxnId,
                CaseID:     caseObj.CaseID,
                TenantID:   alert.TenantId,
                Amount:     txn.AmountMinor,
                Currency:   txn.Currency,
                DataSource: "alert_embedded",
                // ...
            }
            if err := uc.orderRepo.Upsert(txCtx, order); err != nil {
                return err
            }
        }
        
        // 4. Projector投影生成graph_nodes/graph_edges
        if err := uc.projector.ProjectAlert(txCtx, caseObj.CaseID, alert); err != nil {
            return err
        }
        
        // 5. 写入audit_events
        auditEvent := &model.AuditEvent{
            TenantID:     alert.TenantId,
            CaseID:       caseObj.CaseID,
            OperatorKind: "system", // Kafka消费是system
            Action:       "alert_ingested",
            TargetType:   "alert",
            TargetID:     alert.AlertId,
            Result:       "success",
        }
        if err := uc.auditRepo.Create(txCtx, auditEvent); err != nil {
            return err
        }
        
        return nil
    })
    
    if err != nil {
        return nil, err
    }
    
    // 🔥 事务成功后，投递RabbitMQ任务
    if caseObj.State == "pending" {
        task := &InvestigationTask{
            CaseID:   caseObj.CaseID,
            TenantID: caseObj.TenantID,
        }
        if err := uc.rabbitProd.PublishInvestigationStart(ctx, task); err != nil {
            // 记录错误，但不回滚已提交的DB事务
            log.Errorf("Failed to publish rabbit task: %v", err)
        }
    }
    
    return caseObj, nil
}
```

**关键设计**：
1. ✅ **业务变更 + audit_events 同一个数据库事务**
2. ✅ **事务成功后才投递RabbitMQ任务**
3. ✅ Projector投影Alert→Graph
4. ✅ orders表upsert (幂等)

### 4.5 Biz层 - Copilot (Agent协同)

**文件**: `internal/biz/copilot/start_investigation.go`

```go
package copilot

import (
    "context"
    "time"
    "github.com/yourname/b221/internal/biz/model"
    "github.com/yourname/b221/internal/pkg/authn"
)

type CopilotUsecase struct {
    caseRepo  model.CaseRepo
    tokenSigner *authn.MCPTokenSigner
    agentClient *AgentHTTPClient
}

func (uc *CopilotUsecase) StartInvestigation(ctx context.Context, caseID string) error {
    // 1. 校验案件状态
    caseObj, err := uc.caseRepo.GetByID(ctx, caseID)
    if err != nil {
        return err
    }
    
    if caseObj.State != "pending" {
        return errors.New("case not in pending state")
    }
    
    // 2. 更新状态为running
    caseObj.State = "running"
    if err := uc.caseRepo.Update(ctx, caseObj); err != nil {
        return err
    }
    
    // 3. 生成MCP委托token
    principal := &principal.Principal{
        Sub:      "system", // 或从context获取原始用户
        Act:      "agent-sim",
        Aud:      "b221-agent",
        TenantID: caseObj.TenantID,
        CaseID:   caseID,
    }
    
    delegateToken, err := uc.tokenSigner.SignMCPToken(principal, 10*time.Minute)
    if err != nil {
        return err
    }
    
    // 4. 回调Python Agent服务
    callbackReq := &AgentStartRequest{
        CaseID:        caseID,
        MCPGatewayURL: "http://localhost:8100/mcp",
        DelegateToken: delegateToken,
    }
    
    if err := uc.agentClient.StartInvestigation(ctx, callbackReq); err != nil {
        return err
    }
    
    return nil
}
```

**流程**：
1. 检查案件状态 (pending → running)
2. 生成MCP委托token (绑定case_id)
3. HTTP回调Python Agent服务
4. Python Agent收到后连接MCP网关

### 4.6 Data层 - Repository实现

**文件**: `internal/data/repo/case_repo.go`

```go
package repo

import (
    "context"
    "database/sql"
    "github.com/yourname/b221/internal/biz/model"
)

type caseRepo struct {
    data *Data
}

func NewCaseRepo(d *Data) model.CaseRepo {
    return &caseRepo{data: d}
}

func (r *caseRepo) Create(ctx context.Context, c *model.Case) error {
    query := `
        INSERT INTO cases (
            case_id, tenant_id, state, priority, 
            assigned_to, created_at, updated_at, version
        ) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
    `
    
    _, err := r.data.db.ExecContext(ctx, query,
        c.CaseID, c.TenantID, c.State, c.Priority,
        c.AssignedTo, c.CreatedAt, c.UpdatedAt, c.Version,
    )
    
    return err
}

func (r *caseRepo) GetByID(ctx context.Context, caseID string) (*model.Case, error) {
    // 🔥 RLS自动生效：WHERE tenant_id = current_setting('app.tenant_id')
    query := `
        SELECT case_id, tenant_id, state, priority, assigned_to,
               risk_suggestion, report_draft, created_at, updated_at, version
        FROM cases
        WHERE case_id = $1
    `
    
    var c model.Case
    err := r.data.db.QueryRowContext(ctx, query, caseID).Scan(
        &c.CaseID, &c.TenantID, &c.State, &c.Priority, &c.AssignedTo,
        &c.RiskSuggestion, &c.ReportDraft, &c.CreatedAt, &c.UpdatedAt, &c.Version,
    )
    
    if err == sql.ErrNoRows {
        return nil, model.ErrCaseNotFound
    }
    
    return &c, err
}

func (r *caseRepo) Update(ctx context.Context, c *model.Case) error {
    // 🔥 乐观锁: WHERE version = old_version
    query := `
        UPDATE cases
        SET state = $1, priority = $2, assigned_to = $3,
            risk_suggestion = $4, report_draft = $5,
            updated_at = $6, version = version + 1
        WHERE case_id = $7 AND version = $8
    `
    
    result, err := r.data.db.ExecContext(ctx, query,
        c.State, c.Priority, c.AssignedTo,
        c.RiskSuggestion, c.ReportDraft,
        time.Now(), c.CaseID, c.Version,
    )
    
    if err != nil {
        return err
    }
    
    rows, _ := result.RowsAffected()
    if rows == 0 {
        return model.ErrVersionConflict
    }
    
    c.Version++
    return nil
}
```

**Repository要点**：
1. ✅ 返回biz接口类型
2. ✅ RLS租户隔离自动生效
3. ✅ 乐观锁version字段
4. ✅ 错误映射为biz错误

---

## 5. 数据流时序

### 5.1 完整链路1: Kafka告警摄入

```
[银行系统 alert-sim]
        │
        ↓ Kafka Producer
  protojson Alert
        │
        ↓
┌───────────────────────────────────────────────┐
│ Kafka Topic: alerts.v1                        │
│ key: tenant_id:case_key                       │
│ value: Alert protojson                        │
└───────────────────────────────────────────────┘
        │
        ↓ franz-go Consumer
        
┌─────────────────────────────────────────────────────┐
│ internal/server/kafkaconsumer/alert_handler.go      │
│                                                      │
│ 1. 解析Alert protojson                               │
│ 2. Redis检查alert_id是否已处理 (幂等)                │
│ 3. 调用 biz.adler.OpenOrAppend(alert)                │
└─────────────────────────────────────────────────────┘
        │
        ↓
┌─────────────────────────────────────────────────────┐
│ internal/biz/adler/open_or_append.go                │
│                                                      │
│ 🔥 BEGIN PG Transaction                              │
│   ├─ INSERT alerts表                                 │
│   ├─ INSERT/UPDATE cases表 (立案/并案)               │
│   ├─ UPSERT orders表 (解析Alert.txn)                 │
│   ├─ Projector投影 → graph_nodes/graph_edges        │
│   └─ INSERT audit_events (operator_kind=system)     │
│ COMMIT                                               │
└─────────────────────────────────────────────────────┘
        │
        ↓ 事务成功后
        
┌─────────────────────────────────────────────────────┐
│ RabbitMQ Producer                                    │
│ 投递任务: investigation.start                         │
│ payload: {case_id, tenant_id}                        │
└─────────────────────────────────────────────────────┘
        │
        ↓
        
┌─────────────────────────────────────────────────────┐
│ Kafka Consumer Commit Offset                         │
│ (全部成功才commit)                                    │
└─────────────────────────────────────────────────────┘
```

**异常处理**：
- 解析失败 → DLQ (不重试)
- 业务参数非法 → DLQ (不重试)
- PG临时故障 → 重试3次 → DLQ

### 5.2 完整链路2: RabbitMQ启动AI调查

```
┌─────────────────────────────────────────────────────┐
│ RabbitMQ Queue: investigation.start                  │
│ payload: {case_id, tenant_id, trigger_at}            │
└─────────────────────────────────────────────────────┘
        │
        ↓ amqp091-go Consumer
        
┌─────────────────────────────────────────────────────┐
│ internal/server/rabbitworker/investigation_task.go  │
│                                                      │
│ 1. 解析task payload                                  │
│ 2. 调用 biz.copilot.StartInvestigation(case_id)     │
└─────────────────────────────────────────────────────┘
        │
        ↓
┌─────────────────────────────────────────────────────┐
│ internal/biz/copilot/start_investigation.go         │
│                                                      │
│ 1. 查询案件状态 (pending → running)                  │
│ 2. 生成MCP委托token                                  │
│    claim: {sub, act=agent-sim, case_id, exp=10m}    │
│ 3. HTTP回调Python Agent服务                          │
│    POST http://agent-service/start                   │
│    Body: {case_id, mcp_gateway_url, delegate_token} │
└─────────────────────────────────────────────────────┘
        │
        ↓ HTTP Request
        
┌─────────────────────────────────────────────────────┐
│ Python AI-Agent服务 (外部)                           │
│                                                      │
│ 1. 收到启动请求                                       │
│ 2. 初始化LangGraph session                           │
│ 3. 连接MCP网关 http://go-service:8100/mcp            │
│    Authorization: Bearer {delegate_token}            │
└─────────────────────────────────────────────────────┘
```

### 5.3 完整链路3: MCP Agent调用Go工具

```
┌─────────────────────────────────────────────────────┐
│ Python Agent (MCP Client)                            │
│                                                      │
│ 发起MCP调用:                                         │
│ POST http://go-service:8100/mcp                      │
│ Authorization: Bearer {mcp_delegate_token}           │
│ Body: {                                              │
│   "jsonrpc": "2.0",                                  │
│   "method": "tools/call",                            │
│   "params": {                                        │
│     "name": "get_case_brief",                        │
│     "arguments": {"case_id": "case-demo-002"}        │
│   }                                                  │
│ }                                                    │
└─────────────────────────────────────────────────────┘
        │
        ↓ HTTP Request
        
┌─────────────────────────────────────────────────────┐
│ internal/server/agentgate/handler.go                │
│                                                      │
│ 1. 解析MCP委托token → Principal                      │
│    提取: sub, act, tenant_id, case_id                │
│ 2. 工具白名单校验 (get_case_brief ✅)                │
│ 3. 🔥 case_id从token.claim强制提取                  │
│    (不信任MCP工具arguments传入的case_id)             │
│ 4. 注入Principal到context                            │
│ 5. 调用对应biz层方法                                 │
└─────────────────────────────────────────────────────┘
        │
        ↓
┌─────────────────────────────────────────────────────┐
│ internal/biz/copilot/get_case_brief.go              │
│                                                      │
│ 1. 从context读取Principal                            │
│ 2. 查询案件: caseRepo.GetByID(case_id)               │
│ 3. 写入audit_events:                                 │
│    operator_kind=agent, action=get_case_brief        │
│ 4. 返回案件摘要                                       │
└─────────────────────────────────────────────────────┘
        │
        ↓
┌─────────────────────────────────────────────────────┐
│ MCP Response                                         │
│ {                                                    │
│   "jsonrpc": "2.0",                                  │
│   "result": {                                        │
│     "content": [{                                    │
│       "type": "text",                                │
│       "text": "案件case-demo-002摘要..."             │
│     }]                                               │
│   }                                                  │
│ }                                                    │
└─────────────────────────────────────────────────────┘
        │
        ↓ 返回给Python Agent
        
Agent继续调用其他MCP工具...
```

**安全保障**：
1. ✅ case_id从token.claim强制读取
2. ✅ 跨案件访问被token绑定阻止
3. ✅ 工具白名单 (禁止SubmitReview)
4. ✅ 全部调用写audit_events

---

## 6. 关键代码骨架

### 6.1 主入口 cmd/b221/main.go

```go
package main

import (
    "context"
    "github.com/go-kratos/kratos/v3"
    "github.com/go-kratos/kratos/v3/transport/http"
    "github.com/go-kratos/kratos/v3/transport/grpc"
)

func main() {
    // 1. 加载配置
    cfg := loadConfig()
    
    // 2. 初始化依赖
    app := newApp(cfg)
    
    // 3. 启动服务
    if err := app.Run(); err != nil {
        panic(err)
    }
}

func newApp(cfg *conf.Bootstrap) *kratos.App {
    // 数据层
    data := newData(cfg)
    
    // Biz层
    adler := newAdlerUsecase(data)
    observation := newObservationUsecase(data)
    radix := newRadixUsecase(data)
    copilot := newCopilotUsecase(data, adler)
    authz := newAuthzUsecase(data)
    
    // Service层
    svc := newInvestigationService(adler, observation, radix, copilot, authz)
    
    // Server层
    httpServer := newHTTPServer(cfg, svc)
    grpcServer := newGRPCServer(cfg, svc)
    
    servers := []kratos.Server{httpServer, grpcServer}
    
    // 🆕 可选: Kafka消费者
    if cfg.Kafka.Enabled {
        kafkaConsumer := newKafkaConsumer(cfg, adler)
        go kafkaConsumer.Start(context.Background())
    }
    
    // 🆕 可选: RabbitMQ Worker
    if cfg.Rabbitmq.Enabled {
        rabbitWorker := newRabbitWorker(cfg, copilot)
        go rabbitWorker.Start(context.Background())
    }
    
    // 🆕 可选: MCP Agent网关
    if cfg.Agentgate.Enabled {
        agentGate := newAgentGateway(cfg, copilot, observation)
        go agentGate.Start(context.Background())
    }
    
    return kratos.New(
        kratos.Name("b221"),
        kratos.Server(servers...),
    )
}
```

### 6.2 HTTP Server with SSE

**文件**: `internal/server/http.go`

```go
package server

import (
    "context"
    "encoding/json"
    "net/http"
    "github.com/go-kratos/kratos/v3/transport/http"
    v1 "github.com/yourname/b221/api/b221/v1"
)

func NewHTTPServer(
    cfg *conf.Server,
    svc *service.InvestigationService,
    authnFilter *authn.HTTPFilter,
) *http.Server {
    
    srv := http.NewServer(
        http.Address(cfg.Http.Addr),
        http.Middleware(
            authnFilter.Filter(), // JWT认证
        ),
    )
    
    // 注册proto生成的路由
    v1.RegisterInvestigationServiceHTTPServer(srv, svc)
    
    // 🆕 手动注册SSE路由 (proto生成不支持时)
    srv.HandleFunc("/v1/cases/{case_id}/watch", func(w http.ResponseWriter, r *http.Request) {
        handleWatchCase(w, r, svc)
    })
    
    return srv
}

// SSE实现
func handleWatchCase(w http.ResponseWriter, r *http.Request, svc *service.InvestigationService) {
    caseID := r.PathValue("case_id")
    
    // 设置SSE headers
    w.Header().Set("Content-Type", "text/event-stream")
    w.Header().Set("Cache-Control", "no-cache")
    w.Header().Set("Connection", "keep-alive")
    
    flusher, ok := w.(http.Flusher)
    if !ok {
        http.Error(w, "Streaming not supported", http.StatusInternalServerError)
        return
    }
    
    // 创建事件流
    ctx := r.Context()
    stream, err := svc.WatchCase(ctx, &v1.WatchCaseRequest{CaseId: caseID})
    if err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }
    
    // 发送事件
    for {
        select {
        case <-ctx.Done():
            return
        case event := <-stream:
            data, _ := json.Marshal(event)
            fmt.Fprintf(w, "data: %s\n\n", data)
            flusher.Flush()
        }
    }
}
```

### 6.3 PostgreSQL事务管理

**文件**: `internal/data/postgres/tx.go`

```go
package postgres

import (
    "context"
    "database/sql"
    "github.com/yourname/b221/internal/biz/txmanager"
    "github.com/yourname/b221/internal/pkg/principal"
)

type pgTxManager struct {
    db *sql.DB
}

func NewTxManager(db *sql.DB) txmanager.TxManager {
    return &pgTxManager{db: db}
}

func (m *pgTxManager) InTx(ctx context.Context, fn func(context.Context) error) error {
    tx, err := m.db.BeginTx(ctx, nil)
    if err != nil {
        return err
    }
    
    // 🔥 设置RLS上下文参数
    p := principal.FromContext(ctx)
    if p != nil {
        _, err = tx.ExecContext(ctx, "SET LOCAL app.tenant_id = $1", p.TenantID)
        if err != nil {
            tx.Rollback()
            return err
        }
    }
    
    // 注入tx到context
    txCtx := contextWithTx(ctx, tx)
    
    // 执行业务逻辑
    if err := fn(txCtx); err != nil {
        tx.Rollback()
        return err
    }
    
    return tx.Commit()
}

// context key for tx
type txKey struct{}

func contextWithTx(ctx context.Context, tx *sql.Tx) context.Context {
    return context.WithValue(ctx, txKey{}, tx)
}

func TxFromContext(ctx context.Context) (*sql.Tx, bool) {
    tx, ok := ctx.Value(txKey{}).(*sql.Tx)
    return tx, ok
}
```

---

## 7. 配置与部署

### 7.1 configs/config.yaml

```yaml
server:
  http:
    addr: 0.0.0.0:8000
    timeout: 30s
  grpc:
    addr: 0.0.0.0:9000
    timeout: 30s

# 🆕 Agent MCP网关
agentgate:
  enabled: true
  addr: 0.0.0.0:8100
  timeout: 60s

# 🆕 Kafka配置
kafka:
  enabled: true
  brokers:
    - localhost:9092
  topics:
    alerts: alerts.v1
    dlq: alerts.dlq.v1
  consumer_group: b221-alert-consumer
  
# 🆕 RabbitMQ配置
rabbitmq:
  enabled: true
  url: amqp://guest:guest@localhost:5672/
  exchanges:
    investigation: investigation
  queues:
    investigation_start: investigation.start
    investigation_dlq: investigation.dlq
  worker_concurrency: 5

# PostgreSQL Business-DB
database:
  driver: postgres
  host: localhost
  port: 5432
  database: 221b_business
  username: b221
  password: dev-password-business
  max_open_conns: 50
  max_idle_conns: 10
  conn_max_lifetime: 1h
  
  # ❌ Agent-DB不配置，Go不连接
  # agent_db: 不配置

# Redis
redis:
  addr: localhost:6379
  db: 0  # Business数据缓存
  password: ""
  dial_timeout: 5s
  read_timeout: 3s
  write_timeout: 3s
  pool_size: 50

# JWT认证
auth:
  jwt_secret: "demo-secret-change-in-production"
  jwt_expiry: 24h
  mcp_token_expiry: 10m

# 外部适配器 (Demo用Mock)
adapters:
  bank:
    mode: mock  # mock | real
  radix:
    mode: fixture  # fixture | real
```

### 7.2 deploy/docker-compose.yaml

```yaml
version: '3.8'

services:
  # Business Database
  postgres-business:
    image: postgres:14-alpine
    container_name: 221b-business-postgres
    environment:
      POSTGRES_USER: b221
      POSTGRES_PASSWORD: dev-password-business
      POSTGRES_DB: 221b_business
    ports:
      - "5432:5432"
    volumes:
      - business_pg_data:/var/lib/postgresql/data
      - ./db/business-schema.sql:/docker-entrypoint-initdb.d/01-schema.sql
    healthcheck:
      test: ["CMD", "pg_isready", "-U", "b221"]
      interval: 10s
      timeout: 5s
      retries: 5

  # Kafka (RedPanda)
  redpanda:
    image: docker.redpanda.com/redpandadata/redpanda:v24.2.9
    container_name: 221b-redpanda
    command:
      - redpanda start
      - --smp 1
      - --memory 1G
      - --overprovisioned
      - --node-id 0
      - --kafka-addr PLAINTEXT://0.0.0.0:29092,OUTSIDE://0.0.0.0:9092
      - --advertise-kafka-addr PLAINTEXT://redpanda:29092,OUTSIDE://localhost:9092
    ports:
      - "9092:9092"
      - "9644:9644"  # Admin API
    healthcheck:
      test: ["CMD", "curl", "-f", "http://localhost:9644/v1/status/ready"]
      interval: 10s
      timeout: 5s
      retries: 5

  # RabbitMQ
  rabbitmq:
    image: rabbitmq:3.13-management-alpine
    container_name: 221b-rabbitmq
    ports:
      - "5672:5672"   # AMQP
      - "15672:15672" # Management UI
    environment:
      RABBITMQ_DEFAULT_USER: guest
      RABBITMQ_DEFAULT_PASS: guest
    healthcheck:
      test: ["CMD", "rabbitmq-diagnostics", "ping"]
      interval: 10s
      timeout: 5s
      retries: 5

  # Redis
  redis:
    image: redis:7-alpine
    container_name: 221b-redis
    command: redis-server --appendonly yes
    ports:
      - "6379:6379"
    volumes:
      - redis_data:/data
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 10s
      timeout: 3s
      retries: 3

volumes:
  business_pg_data:
  redis_data:

networks:
  default:
    driver: bridge
```

### 7.3 Makefile

```makefile
.PHONY: all api config build test demo clean

# 生成全部
all: api config build

# 生成proto
api:
	buf generate

# 生成config proto
config:
	cd internal/conf && buf generate

# 构建
build:
	go build -o bin/b221 ./cmd/b221
	go build -o bin/devtoken ./cmd/devtoken
	go build -o bin/alert-sim ./cmd/alert-sim
	go build -o bin/agent-sim ./cmd/agent-sim

# 测试
test:
	go test -v -race ./...

# 单元测试 (使用kfake,不需要docker)
test-unit:
	go test -v -race -short ./...

# 集成测试 (需要docker-compose up)
test-integration:
	go test -v -race -run Integration ./...

# 启动demo环境
demo:
	docker-compose -f deploy/docker-compose.yaml up -d
	@echo "Waiting for services to be ready..."
	sleep 10
	./scripts/init-business-db.sh
	./bin/b221 -conf configs/config.yaml

# 停止demo
demo-down:
	docker-compose -f deploy/docker-compose.yaml down -v

# 清理
clean:
	rm -rf bin/
	go clean -cache

# 格式化
fmt:
	go fmt ./...
	buf format -w

# Lint
lint:
	golangci-lint run

# 初始化Kafka topics
kafka-init:
	docker exec 221b-redpanda rpk topic create alerts.v1 --partitions 3
	docker exec 221b-redpanda rpk topic create alerts.dlq.v1 --partitions 1

# 初始化RabbitMQ交换机和队列
rabbit-init:
	# 通过Management API初始化
	curl -u guest:guest -X PUT http://localhost:15672/api/exchanges/%2F/investigation \
	  -H "Content-Type: application/json" \
	  -d '{"type":"direct","durable":true}'
	curl -u guest:guest -X PUT http://localhost:15672/api/queues/%2F/investigation.start \
	  -H "Content-Type: application/json" \
	  -d '{"durable":true}'
```

---

## 8. 测试策略

### 8.1 单元测试 (不启动Docker)

**Kafka使用kfake**：

```go
// internal/server/kafkaconsumer/consumer_test.go
package kafkaconsumer

import (
    "testing"
    "github.com/twmb/franz-go/pkg/kfake"
    "github.com/stretchr/testify/assert"
)

func TestAlertConsumer_HandleAlert(t *testing.T) {
    // 1. 启动fake Kafka
    cluster, err := kfake.NewCluster(kfake.NumBrokers(1))
    assert.NoError(t, err)
    defer cluster.Close()
    
    // 2. Mock biz层
    mockAdler := &mockAdlerUsecase{}
    
    // 3. 创建Consumer
    consumer := NewAlertConsumer(
        cluster.ListenAddrs()[0],
        mockAdler,
    )
    
    // 4. 发送测试Alert
    alert := &v1.Alert{
        AlertId: "al-test-001",
        TenantId: "bank-hk-01",
        // ...
    }
    
    err = consumer.handleAlert(context.Background(), alert)
    assert.NoError(t, err)
    
    // 5. 验证Mock调用
    assert.Equal(t, 1, mockAdler.callCount)
}
```

**RabbitMQ使用内存Mock**：

```go
// internal/server/rabbitworker/worker_test.go
package rabbitworker

import (
    "testing"
    "github.com/stretchr/testify/assert"
)

type mockRabbitConsumer struct {
    messages chan *InvestigationTask
}

func TestInvestigationWorker_HandleTask(t *testing.T) {
    // 1. Mock消息队列
    mockQueue := &mockRabbitConsumer{
        messages: make(chan *InvestigationTask, 10),
    }
    
    // 2. Mock biz层
    mockCopilot := &mockCopilotUsecase{}
    
    // 3. 创建Worker
    worker := NewInvestigationWorker(mockQueue, mockCopilot)
    
    // 4. 发送测试任务
    task := &InvestigationTask{
        CaseID:   "case-test-001",
        TenantID: "bank-hk-01",
    }
    mockQueue.messages <- task
    
    // 5. Worker处理
    err := worker.handleTask(context.Background(), task)
    assert.NoError(t, err)
    
    // 6. 验证Mock调用
    assert.True(t, mockCopilot.startInvestigationCalled)
}
```

### 8.2 集成测试 (需要Docker)

```go
// integration_test.go
// +build integration

package integration

import (
    "testing"
    "github.com/stretchr/testify/assert"
)

func TestFullAlertIngestionFlow(t *testing.T) {
    // 前置条件: docker-compose up
    
    // 1. 发送Alert到真实Kafka
    producer := newKafkaProducer("localhost:9092")
    alert := &v1.Alert{
        AlertId:  "al-int-001",
        TenantId: "bank-hk-01",
        // ...
    }
    err := producer.SendAlert(alert)
    assert.NoError(t, err)
    
    // 2. 等待消费完成
    time.Sleep(2 * time.Second)
    
    // 3. 查询PostgreSQL验证数据
    db := connectBusinessDB()
    var count int
    db.QueryRow("SELECT COUNT(*) FROM alerts WHERE alert_id = $1", "al-int-001").Scan(&count)
    assert.Equal(t, 1, count)
    
    // 4. 验证RabbitMQ任务已投递
    rabbitClient := connectRabbitMQ()
    taskExists := rabbitClient.CheckQueueHasMessage("investigation.start")
    assert.True(t, taskExists)
}
```

### 8.3 测试覆盖率目标

| 模块 | 单元测试覆盖率 | 集成测试 |
|------|--------------|---------|
| biz层 | ≥ 80% | ✅ |
| data/repo | ≥ 70% | ✅ |
| server/kafkaconsumer | ≥ 85% | ✅ |
| server/rabbitworker | ≥ 85% | ✅ |
| server/agentgate | ≥ 80% | ✅ |
| service层 | ≥ 75% | ✅ |

---

## 9. 实施路径

### 阶段0: 基础架构 (2天)

**目标**: 搭建Kratos骨架、PostgreSQL连接、基础认证

- [ ] 克隆kratos-layout模板
- [ ] 定义proto (复用opus-5.5契约)
- [ ] 实现PostgreSQL Repository
- [ ] 实现JWT认证Filter/Interceptor
- [ ] 实现Principal上下文
- [ ] 单元测试: repo、authn

### 阶段1: Kafka摄入层 (2天)

**目标**: Kafka消费Alert → OpenOrAppend立案

- [ ] 实现kafkaconsumer模块
- [ ] 实现biz.adler.OpenOrAppend
- [ ] 实现Projector (Alert→Graph投影)
- [ ] Redis幂等去重
- [ ] DLQ处理
- [ ] 单元测试: kfake模拟
- [ ] 集成测试: 真实Kafka

**验证**:
```bash
# 发送测试Alert
./bin/alert-sim --case-key mule-001

# 查询数据库
psql -U b221 -d 221b_business -c "SELECT * FROM cases;"
psql -U b221 -d 221b_business -c "SELECT * FROM graph_nodes;"
```

### 阶段2: RabbitMQ任务队列 (2天)

**目标**: 立案后异步启动调查任务

- [ ] 实现RabbitMQ Producer (data层)
- [ ] 实现rabbitworker模块
- [ ] OpenOrAppend成功后投递任务
- [ ] 实现biz.copilot.StartInvestigation
- [ ] MCP委托token签发
- [ ] 单元测试: Mock RabbitMQ
- [ ] 集成测试: 真实RabbitMQ

**验证**:
```bash
# 检查队列
curl -u guest:guest http://localhost:15672/api/queues/%2F/investigation.start

# 查看消息数量
```

### 阶段3: MCP Agent网关 (3天)

**目标**: Agent通过MCP调用Go工具

- [ ] 实现agentgate模块
- [ ] MCP协议处理 (go-sdk)
- [ ] MCP委托token解析
- [ ] 工具白名单映射
- [ ] 实现5个MCP工具:
  - get_case_brief
  - expand_neighborhood
  - trace_funds
  - radix_search
  - propose_finding (证据闸门)
- [ ] 安全: case_id强制从token提取
- [ ] audit_events写入 (operator_kind=agent)
- [ ] 单元测试: Mock MCP Client
- [ ] 集成测试: agent-sim剧本

**验证**:
```bash
# 启动MCP网关
./bin/b221 --enable-agentgate

# 运行Agent模拟器
./bin/agent-sim --case-id case-demo-002 --token {mcp_token}

# 查看审计日志
psql -U b221 -d 221b_business -c "SELECT * FROM audit_events WHERE operator_kind='agent';"
```

### 阶段4: 前端接口完善 (2天)

**目标**: HTTP/gRPC接口、SSE WatchCase

- [ ] 完善InvestigationService全部接口
- [ ] SSE WatchCase实现
- [ ] 权限裁剪 (外部客户vs分析师)
- [ ] 集成测试: curl调用

**验证**:
```bash
# 获取案件
curl -H "Authorization: Bearer {jwt}" http://localhost:8000/v1/cases/case-demo-002

# SSE订阅
curl -H "Authorization: Bearer {jwt}" -N http://localhost:8000/v1/cases/case-demo-002/watch
```

### 阶段5: 完整联调与优化 (2天)

**目标**: 端到端验证、性能优化

- [ ] 完整流程联调
- [ ] Redis缓存优化
- [ ] 数据库索引优化
- [ ] 并发测试
- [ ] 压力测试
- [ ] 文档完善

**验证场景**:
1. 银行发送Alert → Kafka → 立案 → RabbitMQ → Agent启动 → MCP调用 → 完成调查 → 前端查看
2. 多租户隔离验证
3. 权限校验验证
4. 审计日志完整性

---

## 10. 总结

### 10.1 关键设计亮点

1. ✅ **冻结契约复用**: 严格遵守opus-5.5-complete.md定义，零破坏性修改
2. ✅ **Biz层Transport无关**: 同一套业务逻辑服务HTTP/gRPC/MCP/Kafka
3. ✅ **安全边界清晰**: 全部鉴权授权审计在Go，Agent只能通过MCP访问
4. ✅ **消息队列职责分离**: Kafka数据流 vs RabbitMQ任务队列
5. ✅ **双数据库隔离**: Business-DB (Go独占) vs Agent-DB (Python独占)
6. ✅ **Token双体系**: 用户JWT vs MCP委托token (绑定case_id)
7. ✅ **测试友好**: kfake模拟Kafka，Mock RabbitMQ，无Docker单元测试
8. ✅ **多前端兼容**: 分析师白板 vs 银行客户界面，权限裁剪在Go层

### 10.2 与opus-5.5对比

| 项目 | opus-5.5-complete.md | 本方案v3.0 |
|------|---------------------|-----------|
| 数据库 | 内存存储 | ✅ PostgreSQL Business-DB |
| 告警摄入 | HTTP接口 | ✅ Kafka数据流 |
| 异步任务 | 无 | ✅ RabbitMQ任务队列 |
| Agent门 | HTTP MCP | ✅ 独立MCP网关:8100 |
| Token | 单一JWT | ✅ 双体系 (JWT + MCP委托) |
| 审计 | 基础审计 | ✅ operator_kind区分 (human/agent/system) |
| 测试 | 基础测试 | ✅ kfake + Mock + 集成测试 |

### 10.3 下一步扩展 (M6+)

| 扩展项 | 优先级 | 说明 |
|-------|--------|------|
| Outbox Pattern | P1 | 可靠消息投递 |
| Neo4j图库 | P2 | 替换PG graph表 |
| 实体归并RPC | P2 | Agent提交归并建议 |
| mTLS | P1 | MCP网关加密 |
| Python Agent真实对接 | P0 | 替换agent-sim |
| 前端白板 | P0 | React界面 |
| 银行Adapter真实对接 | P2 | 替换Mock |

---

**文档维护**: Claude Opus 5.5  
**版本**: v3.0  
**日期**: 2026-11-22  
**适用**: 221b-go 重构实施，基于refactored Business-DB

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
