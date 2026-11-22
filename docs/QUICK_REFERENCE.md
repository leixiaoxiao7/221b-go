# 221b-Go 架构快速参考
## 3分钟速查表

> **完整文档**: KRATOS_ARCHITECTURE_DESIGN_V3.md + IMPLEMENTATION_GUIDE.md

---

## 🎯 核心设计原则 (5条铁律)

1. **Biz层Transport无关**: biz不能import http/gRPC/kafka/mcp
2. **安全边界在Go**: Agent不能直连PG，全部通过MCP
3. **双数据库隔离**: Business-DB(Go) vs Agent-DB(Python)
4. **消息队列分工**: Kafka=数据流，RabbitMQ=任务队列
5. **冻结契约不修改**: opus-5.5的proto/model/repo接口只扩展

---

## 📊 技术栈速查

| 组件 | 技术 | 版本 | 端口 |
|------|------|------|------|
| Go | Go | 1.26+ | - |
| 框架 | Kratos | v3 | - |
| HTTP | Kratos HTTP | - | 8000 |
| gRPC | Kratos gRPC | - | 9000 |
| MCP网关 | 独立HTTP | - | 8100 |
| Business-DB | PostgreSQL | 14 | 5432 |
| Agent-DB | PostgreSQL | 14 | 5433 ❌Go不连 |
| Kafka | RedPanda | v24.2.9 | 9092 |
| RabbitMQ | RabbitMQ | 3.13 | 5672 |
| Redis | Redis | 7 | 6379 |

---

## 📁 目录结构速查

```
221b-go/
├── api/b221/v1/investigation.proto  # 🔒冻结契约
├── cmd/
│   ├── b221/                        # 主服务
│   ├── devtoken/                    # JWT签发
│   ├── alert-sim/                   # 模拟银行
│   └── agent-sim/                   # 模拟Agent
├── internal/
│   ├── pkg/
│   │   ├── principal/               # 🆕 上下文模型
│   │   ├── authn/                   # 🆕 JWT/MCP认证
│   │   └── authz/                   # 🆕 权限校验
│   ├── server/
│   │   ├── http.go
│   │   ├── grpc.go
│   │   ├── agentgate/               # 🆕 MCP网关:8100
│   │   ├── kafkaconsumer/           # 🆕 Kafka消费者
│   │   └── rabbitworker/            # 🆕 RabbitMQ Worker
│   ├── biz/                         # 🔒 冻结model/repo接口
│   │   ├── adler/                   # 立案、状态机
│   │   ├── observation/             # 证据图
│   │   ├── radix/                   # 外部情报
│   │   ├── copilot/                 # Agent协同
│   │   └── authz/                   # 权限业务
│   └── data/
│       ├── repo/                    # PG Repository
│       ├── kafka/                   # 🆕 Producer
│       ├── rabbitmq/                # 🆕 Producer/Consumer
│       ├── redis/                   # 🆕 Cache/Lock
│       └── postgres/                # 🆕 Tx/RLS
```

---

## 🔄 数据流速查

### 链路1: Kafka告警摄入

```
银行 → Kafka alerts.v1 
     → Go Consumer 
     → Redis去重 
     → PG事务(alerts+cases+orders+graph+audit) 
     → RabbitMQ投递任务 
     → Commit offset
```

### 链路2: RabbitMQ启动调查

```
RabbitMQ investigation.start 
→ Go Worker 
→ 查案件(pending→running) 
→ 生成MCP委托token 
→ HTTP回调Python Agent
```

### 链路3: Agent调用MCP工具

```
Python Agent 
→ MCP Gateway:8100 (解析委托token) 
→ 工具白名单校验 
→ case_id从token强制提取 
→ Biz层执行 
→ 写audit_events(operator_kind=agent)
```

---

## 🔐 Token双体系速查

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

---

## 🛠️ 常用命令速查

### 开发启动

```bash
# 启动全部中间件
make demo

# 只启动HTTP/gRPC (不启动消息队列)
./bin/b221 --enable-kafka=false --enable-rabbitmq=false

# Debug模式
./bin/b221 --debug
```

### 测试

```bash
# 单元测试 (不需要docker, 使用kfake)
go test -v -race -short ./...

# 集成测试 (需要docker-compose up)
go test -v -race -run Integration ./...

# 覆盖率
go test -v -race -coverprofile=coverage.out ./...
go tool cover -html=coverage.out
```

### 模拟数据

```bash
# 签发JWT
./bin/devtoken --user alice --role analyst

# 发送模拟告警
./bin/alert-sim --case-key mule-001

# 运行Agent模拟器
./bin/agent-sim --case-id case-demo-002 --token {mcp_token}
```

### 验证

```bash
# 查询案件
psql -U b221 -d 221b_business -c "SELECT * FROM cases;"

# 查询图节点
psql -U b221 -d 221b_business -c "SELECT * FROM graph_nodes;"

# 查询审计日志
psql -U b221 -d 221b_business -c "SELECT * FROM audit_events WHERE operator_kind='agent';"

# 查看RabbitMQ队列
curl -u guest:guest http://localhost:15672/api/queues/%2F/investigation.start

# 查看Kafka topics
docker exec 221b-redpanda rpk topic list
```

---

## 🧪 测试策略速查

### 单元测试 (不启动Docker)

| 模块 | Mock方式 | 关键工具 |
|------|---------|---------|
| Kafka消费者 | kfake | franz-go/pkg/kfake |
| RabbitMQ Worker | 内存Mock | testify/mock |
| Biz层 | Mock Repo | testify/mock |
| MCP网关 | Mock MCP Client | go-sdk |

### 集成测试 (需要Docker)

```bash
# 1. 启动全部中间件
docker-compose -f deploy/docker-compose.yaml up -d

# 2. 运行集成测试
go test -v -race -run Integration ./...

# 3. 验证端到端流程
# Alert → Kafka → 立案 → RabbitMQ → Agent → MCP → 完成
```

---

## 🔧 配置开关速查

### 命令行参数

```bash
--conf              # 配置文件路径 (default: configs/config.yaml)
--enable-kafka      # 启用Kafka消费者 (default: true)
--enable-rabbitmq   # 启用RabbitMQ Worker (default: true)
--enable-agentgate  # 启用MCP网关 (default: true)
--debug             # Debug模式 (default: false)
```

### 配置文件

```yaml
server:
  http: {addr: "0.0.0.0:8000"}
  grpc: {addr: "0.0.0.0:9000"}

agentgate:
  enabled: true
  addr: "0.0.0.0:8100"

kafka:
  enabled: true
  brokers: ["localhost:9092"]
  topics: {alerts: "alerts.v1", dlq: "alerts.dlq.v1"}

rabbitmq:
  enabled: true
  url: "amqp://guest:guest@localhost:5672/"

database:
  host: localhost
  port: 5432
  database: 221b_business
  username: b221
  password: dev-password-business

redis:
  addr: localhost:6379
  db: 0
```

---

## 🚨 故障排查速查

### Kafka连接失败

```bash
docker ps | grep redpanda
lsof -i :9092
docker exec 221b-redpanda rpk cluster info
```

### RabbitMQ消息未消费

```bash
curl -u guest:guest http://localhost:15672/api/queues/%2F/investigation.start
docker logs 221b-rabbitmq
```

### PostgreSQL RLS不生效

```sql
-- 检查RLS是否启用
SELECT schemaname, tablename, rowsecurity FROM pg_tables WHERE schemaname = 'public';

-- 测试租户隔离
SET app.tenant_id = 'bank-hk-01';
SELECT * FROM cases;
```

### MCP网关认证失败

```bash
# 检查token是否包含act=agent-sim
# 检查token是否过期
# 检查case_id是否在token claim里
```

---

## 📦 依赖版本速查

```go
go 1.26

require (
    github.com/go-kratos/kratos/v3 v3.0.x
    github.com/twmb/franz-go v1.22.3
    github.com/rabbitmq/amqp091-go latest
    github.com/modelcontextprotocol/go-sdk v1.7.0+
    github.com/golang-jwt/jwt/v5 v5.3.x
    github.com/google/uuid latest
    github.com/lib/pq latest
    github.com/redis/go-redis/v9 latest
    github.com/stretchr/testify latest
)
```

---

## 🎯 实施阶段速查

| 阶段 | 任务 | 时间 | 验证命令 |
|------|------|------|---------|
| 0 | 基础架构 | 2天 | `go test ./internal/pkg/...` |
| 1 | Kafka摄入 | 2天 | `./bin/alert-sim` |
| 2 | RabbitMQ任务 | 2天 | `curl RabbitMQ API` |
| 3 | MCP网关 | 3天 | `./bin/agent-sim` |
| 4 | 前端接口 | 2天 | `curl HTTP API` |
| 5 | 联调优化 | 2天 | 端到端验证 |

**总计**: 约13天 (2周)

---

## 📞 关键决策速查

| 决策 | 选择 | 理由 |
|------|------|------|
| 目录名 | `221b-go`, module `b221` | proto package不能以数字开头 |
| 存储 | PostgreSQL (不用内存) | Demo直接对接真实DB |
| Kafka测试 | kfake (不用docker) | 单元测试快速稳定 |
| Agent门 | 独立listener :8100 | 认证链隔离 |
| Token | 双体系 (JWT + MCP委托) | 安全边界清晰 |
| 依赖注入 | 手写newApp (不用wire) | 减少生成步骤 |
| Agent-DB | Go不连接 | 数据库边界清晰 |

---

## ✅ 交付检查清单

### 代码

- [ ] 全部模块实现完成
- [ ] 单元测试覆盖率≥70%
- [ ] 集成测试通过
- [ ] `make fmt` 通过
- [ ] `make lint` 通过

### 配置

- [ ] configs/config.yaml完整
- [ ] deploy/docker-compose.yaml可用
- [ ] Makefile全部命令测试通过

### 部署

- [ ] `make demo`一键启动成功
- [ ] 全部容器健康
- [ ] 数据库初始化成功
- [ ] HTTP/gRPC/MCP全部可访问

---

**快速开始**:

```bash
# 1. 初始化项目
./scripts/init-project.sh

# 2. 启动中间件
make demo

# 3. 发送测试告警
./bin/alert-sim --case-key mule-001

# 4. 查看结果
psql -U b221 -d 221b_business -c "SELECT * FROM cases;"

# 5. 运行Agent
./bin/agent-sim --case-id case-001
```

---

**文档**: KRATOS_ARCHITECTURE_DESIGN_V3.md (完整) | IMPLEMENTATION_GUIDE.md (实施)  
**维护**: Claude Opus 5.5  
**日期**: 2026-11-22

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
