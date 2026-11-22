# 📦 文档迁移与Sonnet-5.5开发指南
## 从221b-explore到221b-go项目的完整迁移流程

> **目标**: 将架构文档迁移到221b-go项目，并启动Sonnet-5.5系统化开发  
> **时间**: 文档迁移5分钟 + 开发2周

---

## 🎯 Part 1: 文档迁移 (5分钟)

### 当前路径说明

```
当前位置: /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore/221b-go
目标位置: 同一个目录 (文档已在此目录下)
```

**重要**: 文档已经在 `221b-go` 目录下生成，**不需要复制**！

### 验证文档是否已存在

```bash
# 在 221b-go 目录下执行
pwd
# 应该输出: /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore/221b-go

# 检查文档是否存在
ls -la | grep -E "START_HERE|DELIVERABLES"
ls -la docs/ | grep -E "KRATOS|IMPLEMENTATION|QUICK|INDEX"
```

**预期输出**:
```
✅ START_HERE.md
✅ DELIVERABLES.md
✅ DELIVERY_SUMMARY.md
✅ docs/KRATOS_ARCHITECTURE_DESIGN_V3.md
✅ docs/IMPLEMENTATION_GUIDE.md
✅ docs/QUICK_REFERENCE.md
✅ docs/INDEX.md
```

### 如果文档不存在，则执行复制

**情况1: 如果文档已经在 `221b-go/` 下**
```bash
# 不需要任何操作，文档已经就绪
echo "文档已在当前目录，无需复制"
```

**情况2: 如果文档在其他位置 (不太可能)**
```bash
# 假设你在其他目录，需要找到文档位置
find /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore -name "START_HERE.md" -type f

# 如果发现文档在别处，复制到221b-go
# (根据find结果调整路径)
```

### 创建数据库文档软链接

```bash
# 在 221b-go 目录下执行
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore/221b-go

# 创建到上级目录数据库文档的软链接
ln -sf ../../数据库实施指南_v2.md ./docs/database-guide.md
ln -sf ../../中间件架构方案.md ./docs/middleware-architecture.md
ln -sf ../../数据库重构优化总结_v2.1.md ./docs/database-optimization.md

# 验证软链接
ls -la docs/*.md
```

### 最终文档结构验证

```bash
# 执行验证脚本
cat > verify-docs.sh << 'EOF'
#!/bin/bash
echo "=== 验证 221b-go 文档结构 ==="
echo ""

docs=(
    "START_HERE.md"
    "DELIVERABLES.md"
    "DELIVERY_SUMMARY.md"
    "opus-5.5-complete.md"
    "CLAUDE.md"
    "docs/INDEX.md"
    "docs/KRATOS_ARCHITECTURE_DESIGN_V3.md"
    "docs/IMPLEMENTATION_GUIDE.md"
    "docs/QUICK_REFERENCE.md"
    "docs/database-guide.md"
    "docs/middleware-architecture.md"
)

missing=0
for doc in "${docs[@]}"; do
    if [ -f "$doc" ] || [ -L "$doc" ]; then
        echo "✅ $doc"
    else
        echo "❌ $doc (缺失)"
        missing=$((missing + 1))
    fi
done

echo ""
if [ $missing -eq 0 ]; then
    echo "🎉 全部文档就绪！可以开始开发。"
    exit 0
else
    echo "⚠️  缺失 $missing 个文档，请检查。"
    exit 1
fi
EOF

chmod +x verify-docs.sh
./verify-docs.sh
```

**预期输出**:
```
=== 验证 221b-go 文档结构 ===

✅ START_HERE.md
✅ DELIVERABLES.md
✅ DELIVERY_SUMMARY.md
✅ opus-5.5-complete.md
✅ CLAUDE.md
✅ docs/INDEX.md
✅ docs/KRATOS_ARCHITECTURE_DESIGN_V3.md
✅ docs/IMPLEMENTATION_GUIDE.md
✅ docs/QUICK_REFERENCE.md
✅ docs/database-guide.md
✅ docs/middleware-architecture.md

🎉 全部文档就绪！可以开始开发。
```

---

## 🚀 Part 2: Sonnet-5.5开发策略

### Effort档位策略

| 阶段 | Effort | 理由 | 预估Token |
|------|--------|------|----------|
| 阶段0 (基础架构) | **medium** | 理解冻结契约、搭建骨架 | ~50K |
| 阶段1 (Kafka摄入) | **high** | Kafka复杂度高，事务链路长 | ~80K |
| 阶段2 (RabbitMQ) | **high** | RabbitMQ + MCP token签发 | ~70K |
| 阶段3 (MCP网关) | **high** | MCP协议、工具白名单、证据闸门 | ~100K |
| 阶段4 (前端接口) | **medium** | HTTP/gRPC完善、SSE | ~60K |
| 阶段5 (联调优化) | **medium** | 端到端验证、Redis缓存 | ~50K |

**总计**: 约410K tokens，分6次对话完成

### 开发节奏建议

```
第1天 (8小时):
  上午: 阶段0 - 基础架构 (4小时)
  下午: 验证 + 阶段1开始 (4小时)

第2天 (8小时):
  全天: 阶段1 - Kafka摄入层完成 + 验证

第3天 (8小时):
  全天: 阶段2 - RabbitMQ任务队列

第4-6天 (24小时):
  阶段3 - MCP网关 (复杂度最高)

第7-8天 (16小时):
  阶段4 - 前端接口完善

第9-10天 (16小时):
  阶段5 - 联调优化 + 全量测试
```

---

## 📝 Part 3: Sonnet-5.5 Prompt模板

### 🎯 阶段0: 基础架构 (Effort: medium)

```markdown
你是221b-go项目的Kratos Go开发者。这是一个基于重构数据库设计的AML调查系统Go后端。

## 📚 前置文档 (已在项目目录下)

**必读文档**:
1. `START_HERE.md` - 快速启动指南 (5分钟)
2. `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md` - 完整架构设计
3. `docs/IMPLEMENTATION_GUIDE.md` - 实施指南 (包含代码模板)
4. `opus-5.5-complete.md` - 🔒冻结契约 (proto/model/repo接口)
5. `CLAUDE.md` - Kratos分层规范

**快速参考**:
- `docs/QUICK_REFERENCE.md` - 命令、配置、依赖版本速查
- `docs/INDEX.md` - 文档导航

## 🎯 当前阶段: 阶段0 - 基础架构 (预计4-6小时)

### 🔒 铁律 (绝对不能违反)

1. **严格复用冻结契约**: `opus-5.5-complete.md` 的 proto/model/repo 接口**不可修改**
   - 如果你认为需要修改，**立即停止**并说明原因
   
2. **Biz层Transport无关**: `internal/biz/` **不能** import:
   - ❌ `github.com/go-kratos/kratos/v3/transport/http`
   - ❌ `google.golang.org/grpc`
   - ❌ `github.com/twmb/franz-go`
   - ❌ 任何MCP相关包
   
3. **分层规范**: 严格遵守 `CLAUDE.md` 的分层契约
   - Server → Service → Biz ← Data
   - 依赖方向不能反向

4. **依赖版本锁定**: 严格按 `docs/QUICK_REFERENCE.md §依赖版本速查`
   ```
   Go 1.26+
   Kratos v3
   franz-go v1.22.3
   jwt/v5 v5.3.x
   uuid latest
   lib/pq latest
   ```

### 📋 任务清单 (7个子任务)

#### Task 1: 初始化项目依赖

```bash
# 在 221b-go 目录下执行
go mod tidy
go get github.com/go-kratos/kratos/v3@latest
go get github.com/lib/pq@latest
go get github.com/golang-jwt/jwt/v5@latest
go get github.com/google/uuid@latest
go get github.com/stretchr/testify@latest
```

#### Task 2: 创建目录结构

参考: `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md §3 完整目录树`

```bash
mkdir -p internal/pkg/{principal,authn,authz,clock,idgen,errdefs}
mkdir -p internal/server
mkdir -p internal/service
mkdir -p internal/biz/{model,errs,adler,observation,radix,copilot,authz,txmanager}
mkdir -p internal/data/{repo,postgres}
mkdir -p cmd/b221
mkdir -p configs
```

#### Task 3: 实现 Principal 上下文模型

**文件**: `internal/pkg/principal/principal.go`

**完整代码参考**: `docs/IMPLEMENTATION_GUIDE.md §2.1`

**必须包含**:
```go
type Principal struct {
    Sub      string   // 用户名
    Act      string   // "agent-sim" for MCP delegation
    Aud      string   // "b221-agent"
    TenantID string   // 租户ID
    Roles    []string // 角色列表
    CaseID   string   // MCP委托token专用
}

func (p *Principal) IsAgent() bool
func (p *Principal) HasRole(role string) bool
func (p *Principal) IntoContext(ctx context.Context) context.Context
func FromContext(ctx context.Context) (*Principal, error)
func MustFromContext(ctx context.Context) *Principal
```

#### Task 4: 实现 JWT 认证

**文件**: 
- `internal/pkg/authn/jwt.go`
- `internal/pkg/authn/http_filter.go`

**完整代码参考**: `docs/IMPLEMENTATION_GUIDE.md §2.2`

**JWT解析器必须支持**:
- 普通用户JWT (sub, tenant, roles)
- MCP委托token (sub, act=agent-sim, aud, tenant, case_id)

**HTTP Filter必须**:
- 返回 `middleware.Middleware` 类型
- 从 `Authorization: Bearer <token>` 提取token
- 解析后将 Principal 注入 context

#### Task 5: 实现 PostgreSQL 连接与事务管理

**文件**:
- `internal/data/data.go`
- `internal/data/postgres/tx.go`
- `internal/data/postgres/rls.go`

**完整代码参考**: `docs/IMPLEMENTATION_GUIDE.md §2.6` 和 `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md §4.6`

**必须包含**:
- 数据库连接池配置
- TxManager接口实现
- RLS上下文设置 (`SET LOCAL app.tenant_id = ?`)

**数据库连接信息** (从 `configs/config.yaml` 读取):
```yaml
database:
  host: localhost
  port: 5432
  database: 221b_business
  username: b221
  password: dev-password-business
  max_open_conns: 50
```

#### Task 6: 实现基础 Repository

**文件**: `internal/data/repo/case_repo.go`

**参考**: `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md §4.6`

**必须实现 (来自冻结契约)**:
```go
type CaseRepo interface {
    Create(ctx context.Context, c *model.Case) error
    GetByID(ctx context.Context, caseID string) (*model.Case, error)
    Update(ctx context.Context, c *model.Case) error
    FindByCaseKey(ctx context.Context, tenantID, caseKey string) (*model.Case, error)
}
```

**关键点**:
- 使用 `*sql.DB` 或 `*sql.Tx` (从context获取)
- RLS自动生效 (不需要手动WHERE tenant_id)
- 乐观锁version字段
- 错误映射为 `model.ErrCaseNotFound` 等

#### Task 7: 编写单元测试

**要求**:
- 测试覆盖率 ≥ 70%
- Principal: 测试 IntoContext/FromContext
- JWT: 测试解析用户JWT和MCP token
- Repository: 使用真实PostgreSQL (需要docker-compose up)

**测试参考**: `docs/IMPLEMENTATION_GUIDE.md §5`

---

### ✅ 完成标准 (Definition of Done)

**所有以下命令必须通过**:

```bash
# 1. 编译通过
go build ./cmd/b221

# 2. 单元测试通过
go test -v -race ./internal/pkg/...
go test -v -race ./internal/data/...

# 3. 测试覆盖率 ≥70%
go test -cover ./internal/pkg/... | grep coverage
go test -cover ./internal/data/... | grep coverage

# 4. 代码格式检查
go fmt ./...
```

---

### 📤 输出要求

请按以下格式输出:

#### 1. 执行摘要
```
✅ 完成的任务: [列出7个任务的完成情况]
⚠️  遇到的问题: [如果有]
📝 偏离说明: [如果偏离了文档，说明原因]
```

#### 2. 创建的文件清单
```
internal/pkg/principal/principal.go
internal/pkg/authn/jwt.go
internal/pkg/authn/http_filter.go
internal/data/data.go
internal/data/postgres/tx.go
internal/data/postgres/rls.go
internal/data/repo/case_repo.go
internal/pkg/principal/principal_test.go
internal/pkg/authn/jwt_test.go
internal/data/repo/case_repo_test.go
configs/config.yaml
```

#### 3. 关键代码片段
只输出**核心逻辑代码**，不要输出整个文件。例如:
- Principal.IntoContext 实现
- JWT解析器核心逻辑
- TxManager.InTx 实现
- CaseRepo.GetByID RLS实现

#### 4. 测试运行结果
```bash
$ go test -v -race ./internal/pkg/...
# 粘贴完整输出

$ go test -cover ./internal/pkg/...
# 粘贴覆盖率结果
```

#### 5. DoD验证结果
```
✅ go build ./cmd/b221 - 通过
✅ go test -v -race ./internal/pkg/... - 通过
✅ go test -v -race ./internal/data/... - 通过
✅ 测试覆盖率 73% - 通过 (≥70%)
```

---

### 🔍 快速定位参考

| 需要查询 | 文档位置 |
|---------|---------|
| 完整目录树 | `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md §3` |
| Principal代码模板 | `docs/IMPLEMENTATION_GUIDE.md §2.1` |
| JWT认证代码模板 | `docs/IMPLEMENTATION_GUIDE.md §2.2` |
| PostgreSQL代码模板 | `docs/IMPLEMENTATION_GUIDE.md §2.6` |
| Repository设计 | `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md §4.6` |
| 测试策略 | `docs/IMPLEMENTATION_GUIDE.md §5.1` |
| 依赖版本 | `docs/QUICK_REFERENCE.md §依赖版本速查` |

---

**🚀 开始实施阶段0！专注7个子任务，完成后我会验证DoD标准。**
```

---

### 🎯 阶段1: Kafka摄入层 (Effort: high)

```markdown
你是221b-go项目的Kratos Go开发者。

## 📚 前置文档
- `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md`
- `docs/IMPLEMENTATION_GUIDE.md`
- `opus-5.5-complete.md` (🔒冻结契约)

## 🎯 当前阶段: 阶段1 - Kafka摄入层 (预计6-8小时)

**前置条件**: ✅ 阶段0已完成 (基础架构已就绪)

### 🔒 核心约束

1. **使用franz-go v1.22.3** (不要用confluent-kafka-go或sarama)
2. **单元测试使用kfake** (不启动docker)
3. **业务变更 + audit_events 同一个PG事务**
4. **事务成功后才投递RabbitMQ任务**
5. **Kafka commit在全部成功之后**

### 📋 任务清单

#### Task 1: 安装依赖

```bash
go get github.com/twmb/franz-go@v1.22.3
go get github.com/twmb/franz-go/pkg/kfake@v1.22.3
go get github.com/redis/go-redis/v9@latest
```

#### Task 2: 实现 Kafka 消费者模块

**文件**:
- `internal/server/kafkaconsumer/consumer.go`
- `internal/server/kafkaconsumer/dlq.go`
- `internal/server/kafkaconsumer/alert_handler.go`

**完整代码参考**: `docs/IMPLEMENTATION_GUIDE.md §2.3`

**必须包含**:
```go
type AlertConsumer struct {
    client     *kgo.Client
    adler      *adler.AdlerUsecase
    idempotent *redis.IdempotentChecker
    dlq        *DLQProducer
}

func (c *AlertConsumer) Start(ctx context.Context) error
func (c *AlertConsumer) handleRecord(ctx context.Context, record *kgo.Record) error
```

**关键点**:
- 使用 `kgo.DisableAutoCommit()` 手动commit
- 解析失败 → DLQ (不重试)
- 业务失败 → 重试3次 → DLQ

#### Task 3: 实现 Redis 幂等检查

**文件**: `internal/data/redis/idempotent.go`

```go
type IdempotentChecker struct {
    client *redis.Client
}

func (c *IdempotentChecker) IsProcessed(ctx context.Context, alertID string) bool
func (c *IdempotentChecker) MarkProcessed(ctx context.Context, alertID string, ttl time.Duration) error
```

**Key模式**: `alert:processed:{alert_id}`  
**TTL**: 7天

#### Task 4: 实现 OpenOrAppend 立案逻辑

**文件**: `internal/biz/adler/open_or_append.go`

**完整代码参考**: `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md §4.4`

**核心时序** (必须严格遵守):
```go
func (uc *AdlerUsecase) OpenOrAppend(ctx context.Context, alert *v1.Alert) (*model.Case, error) {
    var caseObj *model.Case
    
    // 🔥 全部在一个PG事务内
    err := uc.txManager.InTx(ctx, func(txCtx context.Context) error {
        // 1. 写入alerts表
        // 2. 立案或并案 (FindByCaseKey)
        // 3. 解析Alert.txn → orders表 (UPSERT)
        // 4. Projector投影 → graph_nodes/graph_edges
        // 5. 写入audit_events (operator_kind='system')
        return nil
    })
    
    if err != nil {
        return nil, err
    }
    
    // 🔥 事务成功后才投递RabbitMQ
    if caseObj.State == "pending" {
        uc.rabbitProd.PublishInvestigationStart(ctx, ...)
    }
    
    return caseObj, nil
}
```

#### Task 5: 实现 Projector 图投影

**文件**: `internal/biz/adler/projector.go`

**功能**: Alert → graph_nodes/graph_edges

**规则**:
- Alert.account_no → node (kind='account')
- Alert.counterparty → node (kind='account')
- Alert.subject_name → node (kind='subject')
- account → counterparty → edge (kind='transacted', props含amount/currency)

#### Task 6: 实现 Repository (Alert/Order/Graph)

**文件**:
- `internal/data/repo/alert_repo.go`
- `internal/data/repo/order_repo.go`
- `internal/data/repo/graph_repo.go`

**参考schema**: `docs/database-guide.md` (软链接到数据库实施指南)

#### Task 7: 单元测试 (使用kfake)

**文件**: `internal/server/kafkaconsumer/consumer_test.go`

**参考**: `docs/IMPLEMENTATION_GUIDE.md §5.1`

**必须测试**:
- ✅ 正常消费Alert → 立案成功
- ✅ 重复Alert → Redis去重
- ✅ 解析失败 → DLQ
- ✅ 覆盖率 ≥85%

---

### ✅ 完成标准 (DoD)

```bash
# 1. 单元测试通过 (kfake)
go test -v -race ./internal/server/kafkaconsumer/...
go test -v -race ./internal/biz/adler/...

# 2. 覆盖率 ≥85%
go test -cover ./internal/server/kafkaconsumer/...

# 3. 集成测试 (需要docker-compose up)
docker-compose -f deploy/docker-compose.yaml up -d
sleep 10
./bin/alert-sim --case-key mule-001
psql -U b221 -d 221b_business -c "SELECT * FROM cases;"
psql -U b221 -d 221b_business -c "SELECT * FROM graph_nodes;"
```

---

### 📤 输出要求

1. 执行摘要 (任务完成情况)
2. 创建的文件清单
3. 关键代码片段 (OpenOrAppend时序、Projector逻辑)
4. 单元测试代码 (kfake模拟)
5. 测试运行结果
6. DoD验证结果

---

**🚀 开始实施阶段1！重点关注时序正确性：PG事务 → RabbitMQ → Kafka commit**
```

---

### 后续阶段 (阶段2-5)

**阶段2-5的Prompt模板**已在 `docs/IMPLEMENTATION_GUIDE.md §6.1` 中提供。

你可以直接参考那里的模板，格式与上面的阶段0/1一致。

---

## 🛠️ Part 4: 实战建议

### 对话策略

#### 1. 开场白模板

```
你是221b-go项目的Kratos Go开发者。
当前工作目录: /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore/221b-go

请先确认:
1. 你能看到START_HERE.md文件吗？
2. 你能看到docs/目录下的文档吗？
3. 你能看到opus-5.5-complete.md吗？

确认后，我会给你阶段X的开发任务。
```

#### 2. 上下文刷新策略

如果Sonnet-5.5遗忘了上下文:

```
回顾上下文:
- 项目: 221b-go AML调查系统Go后端
- 架构: Kratos v3 + PostgreSQL + Kafka + RabbitMQ
- 冻结契约: opus-5.5-complete.md (不可修改)
- 当前阶段: 阶段X
- 上一阶段完成: [简述]

继续阶段X的开发...
```

#### 3. 问题处理策略

**如果Sonnet-5.5想修改冻结契约**:
```
❌ 停止！opus-5.5-complete.md是冻结契约，不能修改。
如果你认为需要修改，请说明:
1. 为什么需要修改？
2. 有没有不修改契约的替代方案？

我会评估后决定是否真的需要修改。
```

**如果依赖版本不对**:
```
请检查 docs/QUICK_REFERENCE.md §依赖版本速查
确保使用正确的版本:
- franz-go v1.22.3 (不是最新版)
- jwt/v5 v5.3.x
- Go 1.26+
```

**如果测试覆盖率不够**:
```
当前覆盖率 XX% < 70%，不达标。
请补充测试用例，重点覆盖:
1. 正常流程
2. 错误处理
3. 边界条件
```

### 验证循环

```
Sonnet-5.5实现
    ↓
你运行DoD命令验证
    ↓
    ├─ ✅ 通过 → 记录进度 → 下一阶段
    │
    └─ ❌ 失败 → 指出具体问题 → Sonnet-5.5修复
                     ↑                  ↓
                     └──────────────────┘
                          重复直到通过
```

### 进度跟踪

创建进度跟踪文件:

```bash
cat > DEVELOPMENT_PROGRESS.md << 'EOF'
# 221b-Go 开发进度

## 阶段0: 基础架构
- [ ] Task 1: 初始化依赖
- [ ] Task 2: 创建目录
- [ ] Task 3: Principal模型
- [ ] Task 4: JWT认证
- [ ] Task 5: PostgreSQL连接
- [ ] Task 6: 基础Repository
- [ ] Task 7: 单元测试
- [ ] DoD验证

开始时间:
完成时间:
验证结果:

## 阶段1: Kafka摄入层
- [ ] Task 1: 安装依赖
- [ ] Task 2: Kafka消费者
- [ ] Task 3: Redis幂等
- [ ] Task 4: OpenOrAppend
- [ ] Task 5: Projector
- [ ] Task 6: Repository
- [ ] Task 7: 单元测试
- [ ] DoD验证

开始时间:
完成时间:
验证结果:

## ... (后续阶段)
EOF
```

每完成一个阶段就更新这个文件。

---

## 📊 预期时间线

| 阶段 | 任务 | Effort | 预计时间 | 验证时间 | 总计 |
|------|------|--------|---------|---------|------|
| 0 | 基础架构 | medium | 4-6h | 1h | **5-7h** |
| 1 | Kafka摄入 | high | 6-8h | 2h | **8-10h** |
| 2 | RabbitMQ | high | 5-7h | 2h | **7-9h** |
| 3 | MCP网关 | high | 8-12h | 3h | **11-15h** |
| 4 | 前端接口 | medium | 4-6h | 2h | **6-8h** |
| 5 | 联调优化 | medium | 6-8h | 4h | **10-12h** |
| **总计** | | | **33-47h** | **14h** | **47-61h** (约6-8个工作日) |

---

## ✅ 最终检查清单

### 文档迁移验证

```bash
# 执行验证脚本
./verify-docs.sh

# 预期输出: 🎉 全部文档就绪！
```

### Prompt准备验证

- [x] 阶段0 Prompt已准备
- [x] 阶段1 Prompt已准备
- [x] 理解Effort档位策略
- [x] 理解验证循环流程
- [x] 进度跟踪文件已创建

### 环境准备验证

```bash
# Go版本
go version | grep "go1.26"

# Docker
docker --version

# PostgreSQL客户端
psql --version

# 启动中间件
cd deploy
docker-compose up -d
docker-compose ps | grep healthy
```

---

## 🚀 立即开始

### Step 1: 验证文档 (1分钟)

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore/221b-go
./verify-docs.sh
```

### Step 2: 启动Sonnet-5.5 (30秒)

切换到 claude-sonnet-5-5 模型

### Step 3: 粘贴阶段0 Prompt (30秒)

复制上面的 "阶段0: 基础架构" Prompt，粘贴给Sonnet-5.5

### Step 4: 等待实现 (2-4小时)

Sonnet-5.5实现阶段0的7个任务

### Step 5: 验证DoD (30分钟)

```bash
go test -v -race ./internal/pkg/...
go test -v -race ./internal/data/...
go test -cover ./internal/pkg/...
go build ./cmd/b221
```

### Step 6: 记录进度 (5分钟)

更新 `DEVELOPMENT_PROGRESS.md`

### Step 7: 进入阶段1 (重复Step 3-6)

---

**一切就绪！开始开发吧！** 🎉

---

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
