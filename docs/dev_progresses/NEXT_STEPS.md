# 221b-Go 下一步执行指南
## Phase 0 完成 → Phase 1 开始

> **当前状态**: Phase 0 已完成 ✅  
> **下一步**: Phase 1 - Kafka摄入层 + OpenOrAppend核心逻辑  
> **预计时间**: 40-60分钟  
> **执行者**: Sonnet-5.5

---

## 📋 准备工作（5分钟）

### 1. 验证Phase 0完成情况

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore/221b-go

# 检查关键文件是否存在
ls -la internal/pkg/principal/principal.go
ls -la internal/pkg/authn/jwt.go
ls -la internal/data/postgres/tx.go
ls -la internal/data/repo/case_repo.go

# 检查数据库
./scripts/verify-db.sh

# 检查基础设施
docker ps | grep -E "postgres|redis|redpanda|rabbitmq"

# 预期: 4个容器都是healthy状态
```

**如果验证失败**:
```bash
# 重启基础设施
cd deploy
./start.sh

# 等待30秒
sleep 30

# 再次验证
cd ..
./scripts/verify-db.sh
```

### 2. 检查go.mod

```bash
# 查看当前依赖
cat go.mod | grep -E "kratos|franz-go|redis|rabbitmq|jwt"

# 预期看到:
# github.com/go-kratos/kratos/v3
# github.com/lib/pq
# github.com/golang-jwt/jwt/v5
# github.com/google/uuid
```

---

## 🚀 Phase 1: Kafka摄入层（给Sonnet-5.5）

### Step 1: 准备Prompt文件

创建文件 `phase1-prompt.txt`:

```markdown
你是221b-go项目的Kratos Go开发者，当前执行Phase 1开发。

## 📚 必读文档（按顺序）
1. `opus-5.5-complete.md` - 🔒冻结契约（proto/model/repo接口不可修改）
2. `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md` - 完整架构设计
3. `FAST_TRACK_DEVELOPMENT.md` - Phase 1详细任务（Task 1.1-1.6）
4. `DATABASE_README.md` - 数据库连接信息

## 🎯 当前任务: Phase 1 - Kafka摄入层

### 前置条件验证
✅ Phase 0已完成
✅ PostgreSQL运行中 (localhost:5432)
✅ Redis运行中 (localhost:6379)
✅ RedPanda/Kafka运行中 (localhost:9092)
✅ RabbitMQ运行中 (localhost:5672)

### 🔒 铁律（违反则立即停止）
1. **严格复用冻结契约**: `opus-5.5-complete.md` 的 proto/model/repo 接口不可修改
2. **Biz层Transport无关**: `internal/biz/` 禁止 import kratos transport、franz-go、amqp
3. **分层严格**: Server → Service → Biz ← Data（依赖不可反向）
4. **依赖版本**: 严格按 `opus-5.5-complete.md §10` 的版本

### 📋 任务清单（7个子任务，按顺序执行）

#### Task 1.1: 安装Kafka依赖（2分钟）
```bash
go get github.com/twmb/franz-go@v1.22.3
go get github.com/twmb/franz-go/pkg/kfake@v1.22.3
go get github.com/redis/go-redis/v9@latest
go mod tidy
```

#### Task 1.2: 实现Redis幂等检查器（5分钟）
**文件**: `internal/data/redis/idempotent.go`

**要求**:
```go
package redis

type IdempotentChecker struct {
    client *redis.Client
}

func NewIdempotentChecker(addr string) *IdempotentChecker
func (c *IdempotentChecker) IsProcessed(ctx context.Context, alertID string) bool
func (c *IdempotentChecker) MarkProcessed(ctx context.Context, alertID string, ttl time.Duration) error
func (c *IdempotentChecker) Close() error
```

**Key格式**: `alert:processed:{alert_id}`  
**TTL**: 7天

参考: `FAST_TRACK_DEVELOPMENT.md §Task 1.2` 的完整代码

#### Task 1.3: 实现Kafka DLQ Producer（5分钟）
**文件**: `internal/server/kafkaconsumer/dlq.go`

**结构**:
```go
type DLQRecord struct {
    OriginalTopic     string
    OriginalPartition int32
    OriginalOffset    int64
    OriginalKey       []byte
    OriginalValue     []byte
    ErrorMessage      string
    FailedAt          time.Time
}

type DLQProducer struct {
    client   *kgo.Client
    dlqTopic string
}
```

参考: `FAST_TRACK_DEVELOPMENT.md §Task 1.3`

#### Task 1.4: 实现OpenOrAppend核心逻辑（15分钟）🔥

**文件**: `internal/biz/adler/open_or_append.go`

**核心时序**（必须严格遵守）:
```go
func (uc *AdlerUsecase) OpenOrAppend(ctx context.Context, alert *pb.Alert) (*model.Case, error) {
    var caseObj *model.Case
    
    // 🔥 全部在一个PG事务内
    err := uc.txManager.InTx(ctx, func(txCtx context.Context) error {
        // 1. 查找是否已有相同case_key的案件
        existing, err := uc.caseRepo.FindByCaseKey(txCtx, alert.TenantId, alert.CaseKey)
        
        if existing != nil {
            caseObj = existing  // 并案
        } else {
            caseObj = &model.Case{
                CaseID:   uuid.New().String(),
                TenantID: alert.TenantId,
                CaseKey:  alert.CaseKey,
                State:    "pending",
                Priority: "medium",
                Version:  1,
            }
            uc.caseRepo.Create(txCtx, caseObj)  // 立案
        }
        
        // 2. 写入alert记录
        alertModel := &model.Alert{...}
        uc.alertRepo.Create(txCtx, alertModel)
        
        // 3. 解析交易记录 → orders表 (如果有Transactions字段)
        for _, txn := range alert.Transactions {
            order := &model.Order{...}
            uc.orderRepo.Upsert(txCtx, order)
        }
        
        // 4. 图投影（简化版: 只创建账户节点）
        if alert.AccountNo != "" {
            node := &model.GraphNode{
                NodeID:   uuid.New().String(),
                TenantID: alert.TenantId,
                CaseID:   caseObj.CaseID,
                Kind:     "account",
                Label:    alert.AccountNo,
                NodeKey:  "acct:" + alert.AccountNo,
            }
            uc.graphRepo.UpsertNode(txCtx, node)
        }
        
        // 5. 写入审计事件
        auditEvent := &model.AuditEvent{
            EventID:      uuid.New().String(),
            TenantID:     alert.TenantId,
            CaseID:       caseObj.CaseID,
            OperatorKind: "system",
            ActionType:   "alert_ingested",
            Payload:      map[string]interface{}{"alert_id": alert.AlertId},
            Timestamp:    time.Now(),
        }
        uc.auditRepo.Append(txCtx, auditEvent)
        
        return nil
    })
    
    if err != nil {
        return nil, err
    }
    
    // 🔥 事务成功后才投递RabbitMQ (Phase 2实现，现在先TODO)
    // TODO: Phase 2
    
    return caseObj, nil
}
```

**关键点**:
- Alert结构参考 `opus-5.5-complete.md §1.3 Alert Message`
- 检查Alert是否有Transactions字段，没有就跳过Task 3
- 所有repo方法使用txCtx（事务上下文）
- 错误直接返回，事务会自动回滚

#### Task 1.5: 实现Kafka消费者（10分钟）

**文件**: `internal/server/kafkaconsumer/consumer.go`

**结构**:
```go
type Config struct {
    Brokers       []string
    Topic         string
    ConsumerGroup string
    DLQTopic      string
}

type AlertConsumer struct {
    client     *kgo.Client
    adler      *adler.AdlerUsecase
    idempotent *redis.IdempotentChecker
    dlq        *DLQProducer
    log        *log.Helper
}

func NewAlertConsumer(cfg *Config, adler *adler.AdlerUsecase, ...) (*AlertConsumer, error)
func (c *AlertConsumer) Start(ctx context.Context) error
func (c *AlertConsumer) handleRecord(ctx context.Context, record *kgo.Record) error
func (c *AlertConsumer) Close()
```

**核心逻辑**:
```go
func (c *AlertConsumer) handleRecord(ctx context.Context, record *kgo.Record) error {
    // 1. 解析Alert
    var alert pb.Alert
    if err := json.Unmarshal(record.Value, &alert); err != nil {
        return fmt.Errorf("parse_error: %w", err)  // →DLQ
    }
    
    // 2. Redis幂等检查
    if c.idempotent.IsProcessed(ctx, alert.AlertId) {
        return nil  // 跳过重复
    }
    
    // 3. 调用biz层
    _, err := c.adler.OpenOrAppend(ctx, &alert)
    if err != nil {
        return err
    }
    
    // 4. 标记已处理
    c.idempotent.MarkProcessed(ctx, alert.AlertId, 7*24*time.Hour)
    
    return nil
}
```

参考: `FAST_TRACK_DEVELOPMENT.md §Task 1.5`

#### Task 1.6: 集成到Server（3分钟）

**修改文件**: `cmd/b221/main.go`

在 `main()` 函数中添加:
```go
// 初始化Redis
idempotent := redis.NewIdempotentChecker("localhost:6379")

// 初始化Kafka消费者（如果Kafka enabled）
if config.Kafka.Enabled {
    kafkaConsumer, err := kafkaconsumer.NewAlertConsumer(
        &kafkaconsumer.Config{
            Brokers:       []string{"localhost:9092"},
            Topic:         "alerts.v1",
            ConsumerGroup: "b221-consumer",
            DLQTopic:      "alerts.dlq",
        },
        adlerUsecase,  // 从依赖注入获取
        idempotent,
        logger,
    )
    if err != nil {
        panic(err)
    }
    
    // 启动消费者
    go kafkaConsumer.Start(context.Background())
}
```

#### Task 1.7: 补充缺失的Repo方法（如果需要）

检查以下文件，确保有 `ListByCaseID` 方法:
- `internal/data/repo/alert_repo.go`
- `internal/data/repo/order_repo.go`

如果没有，添加:
```go
func (r *alertRepo) ListByCaseID(ctx context.Context, caseID string) ([]*model.Alert, error) {
    db := r.data.DB(ctx)
    
    rows, err := db.QueryContext(ctx, `
        SELECT alert_id, tenant_id, case_id, alert_type, severity,
               account_no, subject_name, counterparty, 
               amount_minor, currency, alert_time, created_at
        FROM alerts
        WHERE case_id = $1
        ORDER BY created_at DESC
    `, caseID)
    
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    
    var alerts []*model.Alert
    for rows.Next() {
        a := &model.Alert{}
        err := rows.Scan(&a.AlertID, &a.TenantID, &a.CaseID, 
                         &a.AlertType, &a.Severity, &a.AccountNo, 
                         &a.SubjectName, &a.Counterparty,
                         &a.AmountMinor, &a.Currency, &a.AlertTime, 
                         &a.CreatedAt)
        if err != nil {
            return nil, err
        }
        alerts = append(alerts, a)
    }
    
    return alerts, nil
}
```

### ✅ Phase 1 完成标准（DoD）

执行以下命令验证:

```bash
# 1. 编译通过
go build -o bin/b221 ./cmd/b221

# 2. 启动服务（后台）
./bin/b221 &
PID=$!
sleep 5

# 3. 检查服务启动
ps aux | grep b221 | grep -v grep

# 4. 发送测试Alert
./bin/alert-sim --case-key test-phase1-001 --tenant bank-hk-01

# 等待3秒
sleep 3

# 5. 验证数据库
psql -U b221 -d 221b_business -c "SELECT case_id, case_key, state FROM cases WHERE case_key='test-phase1-001';"
# 预期: 出现一条记录，state='pending'

psql -U b221 -d 221b_business -c "SELECT alert_id FROM alerts WHERE case_id IN (SELECT case_id FROM cases WHERE case_key='test-phase1-001');"
# 预期: 出现对应的alert记录

# 6. 检查Redis
redis-cli KEYS "alert:processed:*"
# 预期: 出现至少一个key

# 7. 停止服务
kill $PID

# 8. 运行单元测试（如果有）
go test -v ./internal/server/kafkaconsumer/...
go test -v ./internal/biz/adler/...
```

### 📤 输出要求

完成后，请提供:

1. **执行摘要**:
   ```
   ✅ Task 1.1: 依赖安装完成
   ✅ Task 1.2: Redis幂等检查器实现
   ✅ Task 1.3: DLQ Producer实现
   ✅ Task 1.4: OpenOrAppend实现
   ✅ Task 1.5: Kafka消费者实现
   ✅ Task 1.6: 集成到Server
   ✅ Task 1.7: Repo方法补充
   ⚠️  遇到的问题: [如果有]
   ```

2. **创建的文件清单**:
   ```
   internal/data/redis/idempotent.go
   internal/server/kafkaconsumer/dlq.go
   internal/server/kafkaconsumer/consumer.go
   internal/biz/adler/open_or_append.go
   ```

3. **DoD验证结果**:
   ```
   ✅ 编译通过
   ✅ 服务启动
   ✅ Alert成功入库
   ✅ Redis幂等key存在
   ✅ 数据库RLS生效（只能看到自己租户的数据）
   ```

4. **关键代码片段**（只输出核心逻辑，不要完整文件）:
   - OpenOrAppend的事务时序
   - handleRecord的幂等逻辑

---

## 🛠️ 故障排查

### 问题1: franz-go导入失败
```bash
# 检查Go版本
go version
# 需要 >= 1.26

# 重新安装
go clean -modcache
go get github.com/twmb/franz-go@v1.22.3
```

### 问题2: Redis连接失败
```bash
# 检查Redis是否运行
docker ps | grep redis

# 测试连接
redis-cli -h localhost -p 6379 ping
# 预期: PONG
```

### 问题3: 数据库连接失败
```bash
# 检查PostgreSQL
docker ps | grep postgres

# 测试连接
psql -h localhost -p 5432 -U b221 -d 221b_business -c "SELECT 1;"
```

### 问题4: OpenOrAppend中某个repo方法不存在
```bash
# 检查已有的repo方法
grep -r "func.*Repo.*Create\|Update\|Get\|List" internal/data/repo/

# 如果缺少方法，参考已有的repo实现补充
```

---

## 📝 注意事项

1. **不要修改冻结契约**: 如果发现proto/model/repo接口不合理，先停下来说明原因
2. **保持Biz层纯净**: adler包不能import kafka、redis等基础设施
3. **事务正确性**: 所有数据库写操作必须在InTx内
4. **幂等性**: Alert重复投递不应创建重复案件
5. **租户隔离**: 所有查询自动带RLS过滤

---

## 🎯 完成后下一步

Phase 1完成后，立即进入Phase 2:
- RabbitMQ Worker实现
- MCP Token签发
- Agent回调接口

参考: `FAST_TRACK_DEVELOPMENT.md §Phase 2`
```

---

## 💡 执行步骤

### Step 2: 启动Claude Sonnet-5.5

1. **切换模型**:
   ```
   /model claude-sonnet-5-5
   ```

2. **发送Prompt**:
   直接复制 `phase1-prompt.txt` 的全部内容，粘贴给Sonnet-5.5

3. **附加文件**（让Sonnet-5.5自己读取）:
   ```
   请先阅读以下文档:
   1. @opus-5.5-complete.md
   2. @FAST_TRACK_DEVELOPMENT.md (重点看Phase 1部分)
   3. @docs/KRATOS_ARCHITECTURE_DESIGN_V3.md (需要时参考)
   
   然后开始执行Phase 1的7个任务。
   ```

4. **等待实现**（预计30-40分钟）

5. **验证**:
   ```bash
   # 运行DoD命令
   cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore/221b-go
   
   # 编译
   go build -o bin/b221 ./cmd/b221
   
   # 启动并测试
   ./bin/b221 &
   sleep 5
   ./bin/alert-sim --case-key test-001
   
   # 查询数据库
   psql -U b221 -d 221b_business -c "SELECT * FROM cases WHERE case_key='test-001';"
   ```

---

## 📊 预期时间线

| 时间 | 任务 | 状态 |
|------|------|------|
| 0:00-0:05 | 准备Prompt + 验证环境 | 人工 |
| 0:05-0:35 | Sonnet-5.5实现Phase 1 | AI |
| 0:35-0:45 | DoD验证 | 人工 |
| 0:45-1:15 | Phase 2实现 | AI |
| 1:15-1:50 | Phase 3实现 | AI |
| 1:50-2:00 | Phase 4实现 | AI |
| 2:00-2:05 | E2E验证 | 人工 |

**总计**: 约2小时

---

## ✅ 成功标志

Phase 1成功的标志:
- ✅ Kafka能消费Alert消息
- ✅ Alert自动创建或关联到案件
- ✅ 案件数据正确写入PostgreSQL
- ✅ Redis幂等检查生效（重复Alert不重复处理）
- ✅ RLS租户隔离生效
- ✅ 事务回滚正常工作

---

## 🚨 如果遇到问题

1. **Sonnet-5.5想修改冻结契约**:
   ```
   ❌ 停止！opus-5.5-complete.md是冻结契约，不能修改。
   请说明为什么需要修改，我会评估是否真的需要调整。
   ```

2. **编译错误**:
   ```
   检查:
   1. go.mod中的依赖版本是否正确
   2. import路径是否正确（github.com/yourorg/b221 替换为实际的module名）
   3. 是否有循环依赖
   ```

3. **数据库连接失败**:
   ```bash
   cd deploy
   docker-compose restart postgres
   sleep 10
   ../scripts/verify-db.sh
   ```

4. **Kafka消费不到消息**:
   ```bash
   # 检查topic是否存在
   docker exec 221b-redpanda rpk topic list
   
   # 创建topic
   docker exec 221b-redpanda rpk topic create alerts.v1
   
   # 测试生产消息
   echo '{"alert_id":"test-1","tenant_id":"bank-hk-01"}' | \
     docker exec -i 221b-redpanda rpk topic produce alerts.v1
   ```

---

**准备好了吗？开始执行！** 🚀

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
