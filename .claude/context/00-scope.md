# 开发范围 (Scope) v3.0

> 221b-go 项目基于重构数据库的 Kratos 架构 - 开发范围和约束

## 📚 规范来源 (优先级顺序)

### 主要规范文档

1. **START_HERE.md** - 快速启动指南
2. **MIGRATION_GUIDE.md** - 开发流程与分阶段 Prompt
3. **docs/KRATOS_ARCHITECTURE_DESIGN_V3.md** - 完整架构设计
4. **docs/IMPLEMENTATION_GUIDE.md** - 实施指南与代码模板
5. **opus-5.5-complete.md** - 🔒 冻结契约 (proto/model/repo 接口)
6. **CLAUDE.md** - Kratos 分层规范

### 快速参考

- **docs/QUICK_REFERENCE.md** - 3分钟速查表
- **docs/INDEX.md** - 文档导航

## 🔒 冻结契约 (绝对不能违反)

### 来自 opus-5.5-complete.md

**严格复用，不可修改**：
1. ✅ Proto 消息定义 (`api/b221/v1/investigation.proto`)
2. ✅ Model 领域结构体 (`internal/biz/model/`)
3. ✅ Repo 接口定义 (`internal/biz/*/repo.go`)
4. ✅ ErrorReason 枚举

**扩展原则**：
- ✅ 可以新增 message、字段、方法
- ✅ 可以新增模块 (kafka、rabbitmq、agentgate)
- ❌ 不能修改已有冻结定义

## 🎯 开发阶段 (按 MIGRATION_GUIDE.md)

### 阶段划分

| 阶段 | 任务 | Effort | 预计时间 | 参考文档 |
|------|------|--------|---------|---------|
| **阶段0** | 基础架构 | medium | 4-6h | MIGRATION_GUIDE.md §阶段0 |
| **阶段1** | Kafka摄入层 | high | 6-8h | MIGRATION_GUIDE.md §阶段1 |
| **阶段2** | RabbitMQ任务队列 | high | 5-7h | IMPLEMENTATION_GUIDE.md §6.1 |
| **阶段3** | MCP Agent网关 | high | 8-12h | IMPLEMENTATION_GUIDE.md §6.1 |
| **阶段4** | 前端接口完善 | medium | 4-6h | IMPLEMENTATION_GUIDE.md §6.1 |
| **阶段5** | 联调优化 | medium | 6-8h | IMPLEMENTATION_GUIDE.md §6.1 |

### 开发原则

**一次只做一个阶段**：
- 未指定阶段时必须停下问用户
- 不自行开启下一阶段
- 每个阶段完成后验证 DoD

## ✅ 本次架构启用的技术 (v3.0)

### Demo 环境使用

| 技术 | 版本 | 端口 | 用途 |
|------|------|------|------|
| **PostgreSQL** | 14 | 5432 | Business-DB (Go 独占读写) |
| **Kafka (RedPanda)** | v24.2.9 | 9092 | 告警数据流 |
| **RabbitMQ** | 3.13 | 5672 | 异步任务队列 |
| **Redis** | 7 | 6379 | 缓存/锁/去重 |

### 仍然不使用

- ❌ Neo4j (使用 PG graph_nodes/graph_edges 替代)
- ❌ Keycloak (使用自实现 JWT)
- ❌ mTLS (Demo 环境暂不需要)
- ❌ Python Agent (使用 agent-sim 模拟)
- ❌ 前端白板 (后期)
- ❌ wire (手写依赖注入)

## 📦 依赖管理规则

### 版本锁定 (严格按 docs/QUICK_REFERENCE.md)

```
Go 1.26+
github.com/go-kratos/kratos/v3 v3.0.x
github.com/twmb/franz-go v1.22.3
github.com/rabbitmq/amqp091-go latest
github.com/modelcontextprotocol/go-sdk v1.7.0+
github.com/golang-jwt/jwt/v5 v5.3.x
github.com/google/uuid latest
github.com/lib/pq latest
github.com/redis/go-redis/v9 latest
github.com/stretchr/testify latest
```

### 安装流程

1. 先 `go get 模块@版本`
2. 用 `go doc` 核对 API
3. 不确定的 API 写最小实现标记 `// VERIFY:`

## 🔧 代码生成规则

### Protobuf

- 生成的 `*.pb.go` 不手改
- 改 proto 后运行 `make api`

### 依赖注入

- ❌ 不使用 wire
- ✅ 在 `cmd/b221/main.go` 手写 `newApp()` 依赖注入

## ✅ 完成标准 (DoD)

### 阶段0 DoD

```bash
go build ./cmd/b221
go test -v -race ./internal/pkg/...
go test -v -race ./internal/data/...
go test -cover ./internal/pkg/... | grep coverage  # ≥70%
go test -cover ./internal/data/... | grep coverage  # ≥70%
```

### 阶段1 DoD

```bash
go test -v -race ./internal/server/kafkaconsumer/...
go test -v -race ./internal/biz/adler/...
go test -cover ./internal/server/kafkaconsumer/...  # ≥85%
./bin/alert-sim --case-key mule-001  # 集成测试
psql -U b221 -d 221b_business -c "SELECT * FROM cases;"
```

### 通用要求

1. DoD 命令全绿
2. 贴出 `go test -race` 完整输出
3. 所有测试通过
4. 测试覆盖率达标

## 📋 完成后输出格式

每个阶段完成后必须输出：

1. **执行摘要** - 任务完成情况、问题、偏离说明
2. **文件清单** - 创建的所有文件完整路径
3. **关键代码** - 核心逻辑代码片段 (不是整个文件)
4. **测试结果** - `go test -v -race` 完整输出
5. **DoD验证** - 每个 DoD 命令的执行结果

---

**参考**: MIGRATION_GUIDE.md (完整开发流程)  
**更新日期**: 2026-11-22  
**架构版本**: v3.0

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>
