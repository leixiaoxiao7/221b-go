# .claude/context 文档更新日志

> 2026-11-22 更新为 v3.0 架构

## 📋 更新文件清单

### 已更新的文件

| 文件 | 状态 | 主要变更 |
|------|------|---------|
| `00-scope.md` | ✅ 已更新 | 新增v3.0架构文档引用，启用PostgreSQL/Kafka/RabbitMQ/Redis |
| `01-frozen.md` | ✅ 已更新 | 强调冻结契约，新增v3.0扩展模块说明 |
| `02-layers.md` | ✅ 已更新 | 强调Biz层Transport无关，新增v3.0入口层说明 |

### 新增的文件

| 文件 | 状态 | 内容 |
|------|------|------|
| `09-architecture-v3.md` | ✅ 新建 | v3.0架构概览，指向完整文档 |
| `10-kafka-rabbitmq.md` | ✅ 新建 | Kafka/RabbitMQ使用指南 |
| `11-mcp-gateway.md` | ✅ 新建 | MCP Agent网关设计 |

### 保留未修改的文件

| 文件 | 说明 |
|------|------|
| `03-tests.md` | 测试策略 (仍然适用) |
| `04-proto.md` | Proto定义 (仍然适用) |
| `05-repo-map.md` | 仓库地图 (需要时更新) |
| `06-milestones.md` | 里程碑 (需要时更新) |
| `07-pitfalls.md` | 常见陷阱 (仍然适用) |
| `08-interview.md` | 面试要点 (仍然适用) |

## 📊 主要变化对比

### v2.0 (旧版) → v3.0 (新版)

| 项目 | v2.0 | v3.0 |
|------|------|------|
| **数据库** | 内存存储 | ✅ PostgreSQL Business-DB |
| **Kafka** | ❌ 不使用 | ✅ RedPanda (告警数据流) |
| **RabbitMQ** | ❌ 不使用 | ✅ 异步任务队列 |
| **Redis** | ❌ 不使用 | ✅ 缓存/锁/去重 |
| **MCP网关** | 单一HTTP | ✅ 独立端口:8100 |
| **Agent-DB** | 无 | ✅ Python独占 (Go不连) |
| **依赖注入** | 建议wire | ✅ 手写newApp() |

### 核心设计原则对比

| 原则 | v2.0 | v3.0 |
|------|------|------|
| Biz层Transport无关 | ✅ 保持 | ✅ 保持 (更严格) |
| 冻结契约 | ✅ opus-5.5 | ✅ opus-5.5 (严格复用) |
| 分层规范 | ✅ CLAUDE.md | ✅ CLAUDE.md (保持) |
| 安全边界 | 基础 | ✅ 双Token体系 + RLS |
| 数据库隔离 | 无 | ✅ Business-DB vs Agent-DB |

## 🎯 新增核心概念

### 1. Token双体系

```
用户JWT (浏览器)
  ├─ 全部授权接口
  └─ 包含SubmitReview审批

MCP委托Token (Agent)
  ├─ 工具白名单 (5个)
  ├─ 绑定单个case_id
  └─ 禁止SubmitReview
```

### 2. 消息队列职责划分

```
Kafka = 数据流 (告警/交易)
RabbitMQ = 任务队列 (异步业务)
Redis = 缓存/锁/去重
```

### 3. 双数据库边界

```
Business-DB (5432) - Go独占
Agent-DB (5433) - Python独占，Go不连接
```

## 📖 如何使用更新后的文档

### 开发前必读

1. **00-scope.md** - 了解开发范围和阶段划分
2. **01-frozen.md** - 理解什么能改什么不能改
3. **02-layers.md** - 掌握分层规范
4. **09-architecture-v3.md** - 快速了解v3.0架构

### 实施时参考

5. **10-kafka-rabbitmq.md** - 实现Kafka/RabbitMQ模块时
6. **11-mcp-gateway.md** - 实现MCP网关时

### 完整文档

- **START_HERE.md** - 快速启动
- **MIGRATION_GUIDE.md** - 开发流程 (分阶段Prompt)
- **docs/KRATOS_ARCHITECTURE_DESIGN_V3.md** - 完整架构
- **docs/IMPLEMENTATION_GUIDE.md** - 代码模板

## ✅ 验证清单

开发前确认：

- [x] 已更新 `.claude/context/00-scope.md`
- [x] 已更新 `.claude/context/01-frozen.md`
- [x] 已更新 `.claude/context/02-layers.md`
- [x] 已创建 `.claude/context/09-architecture-v3.md`
- [x] 已创建 `.claude/context/10-kafka-rabbitmq.md`
- [x] 已创建 `.claude/context/11-mcp-gateway.md`
- [x] 根目录文档 (START_HERE.md, MIGRATION_GUIDE.md) 已就绪
- [x] docs/ 目录文档 (4个完整文档) 已就绪

## 🚀 下一步

1. 切换到 Sonnet-5.5 模型
2. 参考 MIGRATION_GUIDE.md 的 Prompt
3. 开始阶段0开发

---

**更新人**: Claude Sonnet 5.5  
**更新日期**: 2026-11-22  
**架构版本**: v3.0

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>
