# 冻结契约 (Frozen Contract) v3.0

> opus-5.5-complete.md 定义的不可修改接口

## 🔒 绝对不能修改的定义

### 1. Proto 消息定义

**文件**: `api/b221/v1/investigation.proto`

**冻结内容**:
- 所有 Request/Response message
- ErrorReason 枚举
- Service 接口签名

**允许**:
- ✅ 新增 message
- ✅ 新增字段 (不破坏向后兼容)
- ✅ 新增 service 方法

**禁止**:
- ❌ 修改已有 message 结构
- ❌ 删除字段
- ❌ 修改字段类型

### 2. Model 领域结构体

**目录**: `internal/biz/model/`

**冻结的结构体** (来自 opus-5.5-complete.md):
```go
// internal/biz/model/case.go
type Case struct {
    CaseID       string
    TenantID     string
    State        string
    Priority     int
    AssignedTo   string
    // ... 其他字段按 opus-5.5-complete.md
}

// internal/biz/model/alert.go
type Alert struct { ... }

// internal/biz/model/order.go
type Order struct { ... }

// internal/biz/model/evidence.go
type Evidence struct { ... }

// internal/biz/model/graph.go
type GraphNode struct { ... }
type GraphEdge struct { ... }
```

**允许**:
- ✅ 新增辅助方法
- ✅ 新增 model 文件 (新实体)

**禁止**:
- ❌ 修改已有字段名称
- ❌ 修改已有字段类型
- ❌ 删除字段

### 3. Repo 接口定义

**位置**: 各 biz 子模块的 `repo.go`

**冻结接口** (来自 opus-5.5-complete.md):
```go
// internal/biz/adler/repo.go
type CaseRepo interface {
    Create(ctx context.Context, c *model.Case) error
    GetByID(ctx context.Context, caseID string) (*model.Case, error)
    Update(ctx context.Context, c *model.Case) error
    FindByCaseKey(ctx context.Context, tenantID, caseKey string) (*model.Case, error)
}

type AlertRepo interface { ... }
type OrderRepo interface { ... }
// ... 其他 repo 接口
```

**允许**:
- ✅ 在 data 层实现这些接口
- ✅ 新增 repo 方法 (如果业务需要)

**禁止**:
- ❌ 修改已有方法签名
- ❌ 删除方法

### 4. ErrorReason 枚举

**文件**: `api/b221/v1/investigation.proto`

**冻结的错误码**:
```protobuf
enum ErrorReason {
  CASE_NOT_FOUND = 0;
  INVALID_STATE = 1;
  PERMISSION_DENIED = 2;
  // ... 其他错误码
}
```

**允许**:
- ✅ 新增错误码

**禁止**:
- ❌ 修改已有错误码的值
- ❌ 删除错误码

## ✅ v3.0 架构扩展 (不违反冻结契约)

### 新增模块 (允许)

这些是 v3.0 架构新增的，**不违反**冻结契约：

1. **Kafka 消费者**
   - `internal/server/kafkaconsumer/`
   - 调用冻结的 biz 层接口

2. **RabbitMQ 任务队列**
   - `internal/server/rabbitworker/`
   - `internal/data/rabbitmq/`

3. **MCP Agent 网关**
   - `internal/server/agentgate/`
   - 调用冻结的 biz 层接口

4. **Redis 缓存/锁**
   - `internal/data/redis/`

5. **PostgreSQL Repository 实现**
   - `internal/data/repo/`
   - 实现冻结的 repo 接口

### 新增辅助包 (允许)

- `internal/pkg/principal/` - 上下文模型
- `internal/pkg/authn/` - JWT/MCP 认证
- `internal/pkg/authz/` - 权限校验
- `internal/data/postgres/` - 事务管理

## 🚨 违反冻结契约的情况

### 如果你认为需要修改冻结契约

**必须立即停止**，并向用户说明：

1. **为什么需要修改？** (具体原因)
2. **影响范围？** (哪些文件会受影响)
3. **有没有不修改契约的替代方案？**

**示例场景**:

```
❌ 错误：直接修改
"我发现 Case 结构体缺少 xxx 字段，我已经添加了..."

✅ 正确：先停止并说明
"我发现需要在 Case 结构体添加 xxx 字段，但这违反了冻结契约。
原因：[说明为什么需要]
替代方案：[如果有，说明替代方案]
是否允许修改？"
```

## 📖 参考文档

- **冻结契约完整定义**: `opus-5.5-complete.md`
- **v3.0 架构扩展**: `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md §1.1`
- **实施指南**: `docs/IMPLEMENTATION_GUIDE.md`

---

**原则**: 扩展不修改，新增不破坏

**更新日期**: 2026-11-22  
**架构版本**: v3.0

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>
