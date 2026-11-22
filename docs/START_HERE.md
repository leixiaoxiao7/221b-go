# 🚀 221b-Go 开始这里
## 基于重构数据库的完整Kratos架构 - 快速启动指南

> **5分钟快速启动** | **完整文档**: [docs/INDEX.md](./docs/INDEX.md)

---

## 📦 交付内容

✅ **4份核心文档** (共约10万字)

1. **[KRATOS_ARCHITECTURE_DESIGN_V3.md](./docs/KRATOS_ARCHITECTURE_DESIGN_V3.md)** (约3.5万字)
   - 完整架构设计
   - 系统拓扑与数据流
   - 核心模块详细设计
   - 配置、部署、测试策略

2. **[IMPLEMENTATION_GUIDE.md](./docs/IMPLEMENTATION_GUIDE.md)** (约4万字)
   - 关键模块代码模板
   - 时序伪代码
   - 单元测试设计
   - Sonnet-5.5开发路径

3. **[QUICK_REFERENCE.md](./docs/QUICK_REFERENCE.md)** (约2万字)
   - 3分钟速查表
   - 常用命令
   - 故障排查
   - 配置开关

4. **[INDEX.md](./docs/INDEX.md)** (文档导航)
   - 文档索引
   - 阅读路径
   - 使用建议

---

## 🎯 核心设计亮点

### 1. 严格复用冻结契约 ✅

```
opus-5.5-complete.md (不修改)
  ├─ proto消息定义
  ├─ model领域结构体
  └─ repo接口定义

221b-go (只扩展)
  ├─ 新增kafka模块
  ├─ 新增rabbitmq模块
  ├─ 新增agentgate模块
  └─ 新增postgresql实现
```

### 2. Biz层Transport无关 ✅

```
internal/biz/  (核心业务逻辑)
  - 不import http/gRPC/kafka/mcp
  - 只声明repo接口
  - transport层调用biz的usecase

好处: 同一套业务逻辑服务HTTP、gRPC、MCP、Kafka
```

### 3. 安全边界全在Go ✅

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

### 4. 消息队列职责清晰 ✅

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

### 5. Token双体系安全 ✅

```
用户JWT (浏览器)
  - 全部授权接口
  - 包含SubmitReview审批

MCP委托Token (Agent)
  - 工具白名单 (5个工具)
  - 绑定单个case_id
  - 禁止SubmitReview
  - case_id从token强制提取 (防越权)
```

---

## 📊 技术栈一览

| 组件 | 技术 | 版本 | 端口 |
|------|------|------|------|
| 框架 | Kratos | v3 | - |
| HTTP | Kratos HTTP | - | 8000 |
| gRPC | Kratos gRPC | - | 9000 |
| **MCP网关** | **独立HTTP** | - | **8100** |
| Business-DB | PostgreSQL | 14 | 5432 |
| Agent-DB | PostgreSQL | 14 | 5433 (❌Go不连) |
| **Kafka** | **RedPanda** | v24.2.9 | **9092** |
| **RabbitMQ** | **RabbitMQ** | 3.13 | **5672** |
| **Redis** | **Redis** | 7 | **6379** |

---

## 🗂️ 目录结构

```
221b-go/
├── docs/                          # 📚 全部文档
│   ├── INDEX.md                   # 文档导航 (👈 从这里开始)
│   ├── KRATOS_ARCHITECTURE_DESIGN_V3.md  # 完整架构
│   ├── IMPLEMENTATION_GUIDE.md    # 实施指南
│   └── QUICK_REFERENCE.md         # 速查表
├── api/b221/v1/
│   └── investigation.proto        # 🔒 冻结契约
├── cmd/
│   ├── b221/                      # 主服务
│   ├── devtoken/                  # JWT签发工具
│   ├── alert-sim/                 # 模拟银行告警
│   └── agent-sim/                 # 模拟Agent
├── internal/
│   ├── pkg/
│   │   ├── principal/             # 🆕 上下文模型
│   │   ├── authn/                 # 🆕 JWT/MCP认证
│   │   └── authz/                 # 🆕 权限校验
│   ├── server/
│   │   ├── agentgate/             # 🆕 MCP网关 :8100
│   │   ├── kafkaconsumer/         # 🆕 Kafka消费者
│   │   └── rabbitworker/          # 🆕 RabbitMQ Worker
│   ├── biz/                       # 🔒 业务逻辑 (冻结接口)
│   │   ├── adler/                 # 立案、状态机
│   │   ├── observation/           # 证据图
│   │   ├── radix/                 # 外部情报
│   │   └── copilot/               # Agent协同
│   └── data/                      # 🆕 存储层
│       ├── repo/                  # PostgreSQL Repository
│       ├── kafka/                 # Kafka Producer
│       ├── rabbitmq/              # RabbitMQ Producer/Consumer
│       └── redis/                 # Cache/Lock/Idempotent
├── configs/
│   └── config.yaml                # 统一配置
├── deploy/
│   ├── docker-compose.yaml        # 全部中间件
│   └── db/
│       └── business-schema.sql    # Business-DB Schema
└── opus-5.5-complete.md           # 🔒 冻结契约参考
```

---

## 🚀 快速启动

### 步骤1: 阅读文档 (30分钟)

```bash
# 推荐阅读顺序
1. START_HERE.md            (本文档, 5分钟)
2. docs/QUICK_REFERENCE.md  (速查表, 5分钟)
3. docs/INDEX.md            (文档导航, 5分钟)
4. docs/KRATOS_ARCHITECTURE_DESIGN_V3.md §1-2  (架构总览, 15分钟)
```

### 步骤2: 环境准备

```bash
# 前置要求
- Go 1.26+
- Docker & Docker Compose
- PostgreSQL客户端 (psql)

# 检查
go version
docker --version
docker-compose --version
psql --version
```

### 步骤3: 启动Demo环境 (5分钟)

```bash
cd 221b-explore

# 启动全部中间件
cd deploy
docker-compose up -d

# 等待启动完成
sleep 30

# 检查容器状态
docker-compose ps

# 预期全部healthy:
# ✓ 221b-business-postgres (5432)
# ✓ 221b-redpanda (9092)
# ✓ 221b-rabbitmq (5672)
# ✓ 221b-redis (6379)
```

### 步骤4: 验证数据库 (2分钟)

```bash
cd ..
./scripts/verify-business-db.sh

# 预期输出:
# ✅ 连接成功
# ✅ 表数量: 14
# ✅ 案件数: 3
# ✅ 图节点数: 4
```

---

## 🎯 开发路径

### 给架构师

**阅读清单** (1.5小时):
1. docs/INDEX.md (了解文档结构)
2. docs/KRATOS_ARCHITECTURE_DESIGN_V3.md (完整架构)
3. opus-5.5-complete.md (冻结契约)
4. 数据库实施指南_v2.md (数据模型)

**关注重点**:
- 冻结契约如何复用 (§1.1)
- 安全边界设计 (§2.2)
- 消息队列职责 (§1.3原则4)
- Token双体系 (§2.2)

### 给开发者

**实施路径** (2周):

```
阶段0: 基础架构 (2天)
  - 搭建Kratos骨架
  - PostgreSQL Repository
  - JWT认证Filter

阶段1: Kafka摄入 (2天)
  - kafka消费者
  - OpenOrAppend立案
  - Redis幂等去重

阶段2: RabbitMQ任务 (2天)
  - RabbitMQ Producer/Consumer
  - StartInvestigation
  - MCP委托token签发

阶段3: MCP网关 (3天)
  - agentgate模块
  - 5个MCP工具
  - 证据闸门

阶段4: 前端接口 (2天)
  - HTTP/gRPC完善
  - SSE WatchCase
  - 权限裁剪

阶段5: 联调优化 (2天)
  - 端到端验证
  - Redis缓存
  - 性能优化
```

**参考文档**:
- 代码模板: docs/IMPLEMENTATION_GUIDE.md §2
- 测试设计: docs/IMPLEMENTATION_GUIDE.md §5
- 命令速查: docs/QUICK_REFERENCE.md

### 给Sonnet-5.5 (AI开发助手)

**输入模板**:

```
你是221b-go项目的开发者。

前置文档:
- docs/KRATOS_ARCHITECTURE_DESIGN_V3.md
- docs/IMPLEMENTATION_GUIDE.md
- opus-5.5-complete.md (🔒冻结契约，不可修改)

当前阶段: 阶段1 - Kafka摄入层

要求:
1. 严格复用opus-5.5的proto/model/repo接口
2. 参考IMPLEMENTATION_GUIDE.md §2.3的代码模板
3. 使用kfake做Kafka单元测试 (不启动docker)
4. 单元测试覆盖率≥70%

任务: 实现Kafka消费者 + OpenOrAppend立案逻辑

输出:
1. internal/server/kafkaconsumer/完整实现
2. internal/biz/adler/open_or_append.go
3. 单元测试代码
4. 测试通过截图
```

**详细提示词**: docs/IMPLEMENTATION_GUIDE.md §6.1

---

## 🔍 关键文件速查

### 架构文档

- **完整架构**: [docs/KRATOS_ARCHITECTURE_DESIGN_V3.md](./docs/KRATOS_ARCHITECTURE_DESIGN_V3.md)
- **实施指南**: [docs/IMPLEMENTATION_GUIDE.md](./docs/IMPLEMENTATION_GUIDE.md)
- **速查表**: [docs/QUICK_REFERENCE.md](./docs/QUICK_REFERENCE.md)

### 参考文档

- **冻结契约**: [opus-5.5-complete.md](./opus-5.5-complete.md)
- **分层规范**: [CLAUDE.md](./CLAUDE.md)
- **数据库设计**: [../数据库实施指南_v2.md](../数据库实施指南_v2.md)
- **中间件方案**: [../中间件架构方案.md](../中间件架构方案.md)

### 配置文件

- **主配置**: configs/config.yaml (待创建)
- **Docker**: deploy/docker-compose.yaml (待创建)
- **DB Schema**: deploy/db/business-schema.sql (待创建)

---

## ✅ 检查清单

### 文档完整性

- [x] 架构设计文档 (35,000字)
- [x] 实施指南文档 (40,000字)
- [x] 快速参考文档 (20,000字)
- [x] 文档导航索引
- [x] 本快速启动指南

### 设计完整性

- [x] 系统架构拓扑图
- [x] 数据流时序图 (3条链路)
- [x] 完整目录树
- [x] 核心模块代码骨架
- [x] 配置文件模板
- [x] Docker Compose配置
- [x] 单元测试策略
- [x] 实施路径规划

### 关键设计点

- [x] 冻结契约复用策略
- [x] Biz层Transport解耦
- [x] 安全边界设计
- [x] Token双体系
- [x] 消息队列职责划分
- [x] 双数据库边界
- [x] MCP工具白名单
- [x] 证据闸门设计
- [x] 审计日志策略
- [x] 测试策略 (kfake/Mock)

---

## 📞 后续支持

### 问题排查

遇到问题时查阅:
1. docs/QUICK_REFERENCE.md §故障排查速查
2. docs/IMPLEMENTATION_GUIDE.md §7故障排查指南
3. docs/KRATOS_ARCHITECTURE_DESIGN_V3.md §对应模块设计

### 文档更新

**维护规则**:
- 架构变更 → 更新 KRATOS_ARCHITECTURE_DESIGN_V3.md
- 实现调整 → 更新 IMPLEMENTATION_GUIDE.md
- 命令变化 → 更新 QUICK_REFERENCE.md
- 文档新增 → 更新 INDEX.md

---

## 🎓 设计原则重申

### 5条铁律

1. **Biz层Transport无关**: biz不能import http/gRPC/kafka/mcp
2. **安全边界在Go**: Agent不能直连PG，全部通过MCP
3. **双数据库隔离**: Business-DB(Go独占) vs Agent-DB(Python独占)
4. **消息队列分工**: Kafka=数据流，RabbitMQ=任务队列
5. **冻结契约不修改**: opus-5.5的proto/model/repo接口只扩展

### 关键决策

- ✅ 目录名: `221b-go`, module名: `b221` (proto不能数字开头)
- ✅ 存储: PostgreSQL (不用内存)
- ✅ Kafka测试: kfake (不用docker)
- ✅ Agent门: 独立listener :8100 (认证链隔离)
- ✅ Token: 双体系 (JWT + MCP委托)
- ✅ 依赖注入: 手写newApp (不用wire)

---

## 🚀 立即开始

```bash
# 1. 阅读文档
cat docs/INDEX.md

# 2. 理解架构
less docs/KRATOS_ARCHITECTURE_DESIGN_V3.md

# 3. 查看实施指南
less docs/IMPLEMENTATION_GUIDE.md

# 4. 准备开发环境
# (按IMPLEMENTATION_GUIDE.md §1执行)

# 5. 开始阶段0实施
# (按IMPLEMENTATION_GUIDE.md §6开发)
```

---

**项目**: 221b AML调查系统 Go后端  
**架构师**: Claude Opus 5.5  
**日期**: 2026-11-22  
**版本**: v3.0  

**文档清单**:
- [x] START_HERE.md (本文档)
- [x] docs/INDEX.md (文档导航)
- [x] docs/KRATOS_ARCHITECTURE_DESIGN_V3.md (完整架构)
- [x] docs/IMPLEMENTATION_GUIDE.md (实施指南)
- [x] docs/QUICK_REFERENCE.md (速查表)

**下一步**: 阅读 [docs/INDEX.md](./docs/INDEX.md) 了解完整文档结构

---

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
