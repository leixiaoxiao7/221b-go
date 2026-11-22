# .claude 开发上下文

> v3.0 架构 - 基于重构数据库的 Kratos 设计

## 📚 文档组织

### context/ - 核心开发规范

| 文件 | 用途 | 状态 |
|------|------|------|
| `00-scope.md` | 开发范围与阶段 | ✅ v3.0 |
| `01-frozen.md` | 冻结契约 | ✅ v3.0 |
| `02-layers.md` | 分层规范 | ✅ v3.0 |
| `03-tests.md` | 测试策略 | ✅ 保留 |
| `04-proto.md` | Proto定义 | ✅ 保留 |
| `05-repo-map.md` | 仓库地图 | ✅ 保留 |
| `06-milestones.md` | 里程碑 | ✅ 保留 |
| `07-pitfalls.md` | 常见陷阱 | ✅ 保留 |
| `08-interview.md` | 面试要点 | ✅ 保留 |
| `09-architecture-v3.md` | v3.0架构概览 | 🆕 新增 |
| `10-kafka-rabbitmq.md` | Kafka/RabbitMQ指南 | 🆕 新增 |
| `11-mcp-gateway.md` | MCP网关设计 | 🆕 新增 |

### 根目录 - 完整文档

| 文件 | 用途 |
|------|------|
| `START_HERE.md` | 快速启动指南 |
| `MIGRATION_GUIDE.md` | 开发流程 (分阶段Prompt) |
| `DELIVERABLES.md` | 交付物清单 |
| `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md` | 完整架构设计 |
| `docs/IMPLEMENTATION_GUIDE.md` | 实施指南与代码模板 |
| `docs/QUICK_REFERENCE.md` | 3分钟速查表 |
| `docs/INDEX.md` | 文档导航 |

## 🎯 快速导航

### 开始开发前

1. 阅读 `../START_HERE.md` (5分钟)
2. 阅读 `context/00-scope.md` (了解范围)
3. 阅读 `context/01-frozen.md` (冻结契约)
4. 阅读 `context/02-layers.md` (分层规范)

### 实施时参考

- 架构概览: `context/09-architecture-v3.md`
- Kafka/RabbitMQ: `context/10-kafka-rabbitmq.md`
- MCP网关: `context/11-mcp-gateway.md`

### 完整文档

- 开发流程: `../MIGRATION_GUIDE.md`
- 完整架构: `../docs/KRATOS_ARCHITECTURE_DESIGN_V3.md`
- 代码模板: `../docs/IMPLEMENTATION_GUIDE.md`

## 🔄 v3.0 核心变化

### 启用的技术

✅ PostgreSQL (Business-DB)  
✅ Kafka (RedPanda)  
✅ RabbitMQ  
✅ Redis

### 核心原则

1. Biz层Transport无关
2. 严格复用冻结契约
3. 安全边界全在Go
4. 双数据库隔离
5. 消息队列职责清晰

---

**更新日期**: 2026-11-22  
**架构版本**: v3.0
