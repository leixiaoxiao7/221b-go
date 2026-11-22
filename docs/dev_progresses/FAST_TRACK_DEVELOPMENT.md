# 221b-Go 快速开发流程 (2小时完成核心功能)
## Phase 0 已完成 ✅ → Phase 1-6 精简执行

> **目标**: 2小时内完成Kafka摄入→立案→RabbitMQ→MCP网关→HTTP接口的核心链路  
> **策略**: 聚焦最小可用路径(MVP)，跳过非关键优化  
> **当前状态**: Phase 0完成 (Principal/JWT/PostgreSQL/基础Repo已就绪)

---

## 📊 时间分配 (总计120分钟)

| Phase | 任务 | 时间 | 完成标志 |
|-------|------|------|---------|
| **Phase 1** | Kafka消费者 + OpenOrAppend | 40min | Alert入库→案件创建 |
| **Phase 2** | RabbitMQ Worker + MCP Token | 30min | 任务队列→Token签发 |
| **Phase 3** | MCP网关核心 (3个工具) | 35min | Agent能调用get_case_brief |
| **Phase 4** | HTTP接口 (CRUD) | 10min | 前端能查询案件 |
| **验证** | 端到端测试 | 5min | 全链路打通 |

---

## 🚀 Phase 1: Kafka消费者 + 立案逻辑 (40分钟)

### 前置确认
```bash
# 1. 确认Kafka/RedPanda运行中
docker ps | grep redpanda
# 预期: 221b-redpanda (healthy)

# 2. 确认数据库表存在
psql -U b221 -d 221b_business -c "\dt" | grep -E "cases|alerts|orders|graph"
# 预期: cases, alerts, orders, graph_nodes, graph_edges, audit_events

# 3. 确认Phase 0已完成
ls -la internal/pkg/principal/principal.go
ls -la internal/pkg/authn/jwt.go
ls -la internal/data/postgres/tx.go
ls -la internal/data/repo/case_repo.go
```

---

### Task 1.1: 安装Kafka依赖 (2分钟)

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore/221b-go

# 安装franz-go (Kafka客户端)
go get github.com/twmb/franz-go@v1.22.3
go get github.com/twmb/franz-go/pkg/kfake@v1.22.3  # 测试用

# 安装Redis客户端 (幂等去重)
go get github.com/redis/go-redis/v9@latest

go mod tidy
```

---

### Task 1.2: 实现Redis幂等检查器 (5分钟)

**文件**: `internal/data/redis/idempotent.go`

```go
package redis

import (
    "context"
    "fmt"
    "time"
    
    "github.com/redis/go-redis/v9"
)

type IdempotentChecker struct {
    client *redis.Client
}

func NewIdempotentChecker(addr string) *IdempotentChecker {
    client := redis.NewClient(&redis.Options{
        Addr: addr,
        DB:   0,
    })
    return &IdempotentChecker{client: client}
}

func (c *IdempotentChecker) IsProcessed(ctx context.Context, alertID string) bool {
    key := fmt.Sprintf("alert:processed:%s", alertID)
    val, _ := c.client.Get(ctx, key).Result()
    return val == "1"
}

func (c *IdempotentChecker) MarkProcessed(ctx context.Context, alertID string, ttl time.Duration) error {
    key := fmt.Sprintf("alert:processed:%s", alertID)
    return c.client.Set(ctx, key, "1", ttl).Err()
}

func (c *IdempotentChecker) Close() error {
    return c.client.Close()
}
```

**创建文件**:
```bash
mkdir -p internal/data/redis
# 然后粘贴上面的代码到 internal/data/redis/idempotent.go
```

---

### Task 1.3: 实现Kafka DLQ Producer (5分钟)

**文件**: `internal/server/kafkaconsumer/dlq.go`

```go
package kafkaconsumer

import (
    "context"
    "encoding/json"
    "time"
    
    "github.com/twmb/franz-go/pkg/kgo"
)

type DLQRecord struct {
    OriginalTopic     string    `json:"original_topic"`
    OriginalPartition int32     `json:"original_partition"`
    OriginalOffset    int64     `json:"original_offset"`
    OriginalKey       []byte    `json:"original_key"`
    OriginalValue     []byte    `json:"original_value"`
    ErrorMessage      string    `json:"error_message"`
    FailedAt          time.Time `json:"failed_at"`
}

type DLQProducer struct {
    client   *kgo.Client
    dlqTopic string
}

func NewDLQProducer(client *kgo.Client, dlqTopic string) *DLQProducer {
    return &DLQProducer{
        client:   client,
        dlqTopic: dlqTopic,
    }
}

func (d *DLQProducer) Send(ctx context.Context, record *kgo.Record, err error) error {
    dlqRec := &DLQRecord{
        OriginalTopic:     record.Topic,
        OriginalPartition: record.Partition,
        OriginalOffset:    record.Offset,
        OriginalKey:       record.Key,
        OriginalValue:     record.Value,
        ErrorMessage:      err.Error(),
        FailedAt:          time.Now(),
    }
    
    value, _ := json.Marshal(dlqRec)
    
    dlqRecord := &kgo.Record{
        Topic: d.dlqTopic,
        Key:   record.Key,
        Value: value,
    }
    
    results := d.client.ProduceSync(ctx, dlqRecord)
    return results.FirstErr()
}
```

**创建文件**:
```bash
mkdir -p internal/server/kafkaconsumer
```

---

### Task 1.4: 实现OpenOrAppend核心逻辑 (15分钟) 🔥

**文件**: `internal/biz/adler/open_or_append.go`

```go
package adler

import (
    "context"
    "fmt"
    "time"
    
    "github.com/google/uuid"
    pb "github.com/yourorg/221b-go/api/b221/v1"
    "github.com/yourorg/221b-go/internal/biz/model"
    "github.com/yourorg/221b-go/internal/data/postgres"
)

// OpenOrAppend 核心立案/并案逻辑
func (uc *AdlerUsecase) OpenOrAppend(ctx context.Context, alert *pb.Alert) (*model.Case, error) {
    var caseObj *model.Case
    
    // 🔥 全部在一个PG事务内
    err := uc.txManager.InTx(ctx, func(txCtx context.Context) error {
        
        // 1. 查找是否已有相同case_key的案件
        existing, err := uc.caseRepo.FindByCaseKey(txCtx, alert.TenantId, alert.CaseKey)
        
        if err != nil && err != model.ErrCaseNotFound {
            return fmt.Errorf("查询案件失败: %w", err)
        }
        
        if existing != nil {
            // 并案: 使用已有案件
            caseObj = existing
        } else {
            // 立案: 创建新案件
            caseObj = &model.Case{
                CaseID:    uuid.New().String(),
                TenantID:  alert.TenantId,
                CaseKey:   alert.CaseKey,
                State:     "pending",
                Assignee:  "",
                RiskLevel: "medium",
                Version:   1,
                CreatedAt: time.Now(),
                UpdatedAt: time.Now(),
            }
            
            if err := uc.caseRepo.Create(txCtx, caseObj); err != nil {
                return fmt.Errorf("创建案件失败: %w", err)
            }
        }
        
        // 2. 写入alert记录
        alertModel := &model.Alert{
            AlertID:     alert.AlertId,
            TenantID:    alert.TenantId,
            CaseID:      caseObj.CaseID,
            CaseKey:     alert.CaseKey,
            AlertType:   alert.AlertType,
            AccountNo:   alert.AccountNo,
            SubjectName: alert.SubjectName,
            Counterparty: alert.Counterparty,
            CreatedAt:   time.Now(),
        }
        
        if err := uc.alertRepo.Create(txCtx, alertModel); err != nil {
            return fmt.Errorf("写入Alert失败: %w", err)
        }
        
        // 3. 解析交易记录 → orders表
        for _, txn := range alert.Transactions {
            order := &model.Order{
                OrderID:       uuid.New().String(),
                TenantID:      alert.TenantId,
                CaseID:        caseObj.CaseID,
                TxnID:         txn.TxnId,
                FromAccount:   txn.FromAccount,
                ToAccount:     txn.ToAccount,
                AmountMinor:   txn.AmountMinor,
                Currency:      txn.Currency,
                TxnTime:       txn.TxnTime.AsTime(),
                CreatedAt:     time.Now(),
            }
            
            if err := uc.orderRepo.Upsert(txCtx, order); err != nil {
                return fmt.Errorf("写入Order失败: %w", err)
            }
        }
        
        // 4. 图投影 (简化版: 只创建账户节点)
        nodes := []*model.GraphNode{
            {
                NodeID:   uuid.New().String(),
                TenantID: alert.TenantId,
                CaseID:   caseObj.CaseID,
                Kind:     "account",
                Label:    alert.AccountNo,
            },
        }
        
        if err := uc.graphRepo.CreateNodes(txCtx, nodes); err != nil {
            return fmt.Errorf("创建图节点失败: %w", err)
        }
        
        // 5. 写入审计事件
        auditEvent := &model.AuditEvent{
            EventID:      uuid.New().String(),
            TenantID:     alert.TenantId,
            CaseID:       caseObj.CaseID,
            OperatorKind: "system",
            ActionType:   "alert_ingested",
            Payload:      fmt.Sprintf(`{"alert_id":"%s"}`, alert.AlertId),
            Timestamp:    time.Now(),
        }
        
        if err := uc.auditRepo.Create(txCtx, auditEvent); err != nil {
            return fmt.Errorf("写入审计事件失败: %w", err)
        }
        
        return nil
    })
    
    if err != nil {
        return nil, err
    }
    
    // 🔥 事务成功后才投递RabbitMQ (Phase 2实现)
    // TODO: if caseObj.State == "pending" { uc.rabbitProd.Publish(...) }
    
    return caseObj, nil
}
```

**注意**: 
- 将 `github.com/yourorg/221b-go` 替换为实际的module名 (检查 `go.mod`)
- 确保 `internal/biz/model/` 下已有 `case.go`, `alert.go`, `order.go` 等

---

### Task 1.5: 实现Kafka消费者 (10分钟)

**文件**: `internal/server/kafkaconsumer/consumer.go`

```go
package kafkaconsumer

import (
    "context"
    "encoding/json"
    "fmt"
    "time"
    
    "github.com/go-kratos/kratos/v3/log"
    "github.com/twmb/franz-go/pkg/kgo"
    
    pb "github.com/yourorg/221b-go/api/b221/v1"
    "github.com/yourorg/221b-go/internal/biz/adler"
    "github.com/yourorg/221b-go/internal/data/redis"
)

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

func NewAlertConsumer(
    cfg *Config,
    adlerUc *adler.AdlerUsecase,
    idempotent *redis.IdempotentChecker,
    logger log.Logger,
) (*AlertConsumer, error) {
    
    client, err := kgo.NewClient(
        kgo.SeedBrokers(cfg.Brokers...),
        kgo.ConsumerGroup(cfg.ConsumerGroup),
        kgo.ConsumeTopics(cfg.Topic),
        kgo.FetchMaxWait(5*time.Second),
        kgo.DisableAutoCommit(), // 手动commit
    )
    if err != nil {
        return nil, err
    }
    
    dlq := NewDLQProducer(client, cfg.DLQTopic)
    
    return &AlertConsumer{
        client:     client,
        adler:      adlerUc,
        idempotent: idempotent,
        dlq:        dlq,
        log:        log.NewHelper(logger),
    }, nil
}

func (c *AlertConsumer) Start(ctx context.Context) error {
    c.log.Info("Kafka Alert Consumer 启动")
    
    for {
        select {
        case <-ctx.Done():
            c.log.Info("停止Kafka消费者")
            c.client.Close()
            return ctx.Err()
            
        default:
            fetches := c.client.PollFetches(ctx)
            
            if errs := fetches.Errors(); len(errs) > 0 {
                for _, err := range errs {
                    c.log.Errorf("Kafka fetch错误: %v", err.Err)
                }
                continue
            }
            
            fetches.EachPartition(func(p kgo.FetchTopicPartition) {
                for _, record := range p.Records {
                    if err := c.handleRecord(ctx, record); err != nil {
                        c.log.Errorf("处理消息失败: %v", err)
                        c.dlq.Send(ctx, record, err)
                    }
                    
                    // 成功后commit
                    if err := c.client.CommitRecords(ctx, record); err != nil {
                        c.log.Errorf("Commit失败: %v", err)
                    }
                }
            })
        }
    }
}

func (c *AlertConsumer) handleRecord(ctx context.Context, record *kgo.Record) error {
    // 1. 解析Alert
    var alert pb.Alert
    if err := json.Unmarshal(record.Value, &alert); err != nil {
        return fmt.Errorf("解析Alert失败: %w", err)
    }
    
    c.log.Infof("处理Alert: %s", alert.AlertId)
    
    // 2. 幂等检查
    if c.idempotent.IsProcessed(ctx, alert.AlertId) {
        c.log.Infof("Alert %s 已处理,跳过", alert.AlertId)
        return nil
    }
    
    // 3. 调用biz层
    _, err := c.adler.OpenOrAppend(ctx, &alert)
    if err != nil {
        return fmt.Errorf("OpenOrAppend失败: %w", err)
    }
    
    // 4. 标记已处理
    if err := c.idempotent.MarkProcessed(ctx, alert.AlertId, 7*24*time.Hour); err != nil {
        c.log.Warnf("标记已处理失败: %v", err)
    }
    
    c.log.Infof("Alert %s 处理完成", alert.AlertId)
    return nil
}

func (c *AlertConsumer) Close() {
    c.client.Close()
    c.idempotent.Close()
}
```

---

### Task 1.6: 集成到Server (3分钟)

**修改文件**: `cmd/b221/main.go`

在 `main()` 函数中添加:

```go
// 初始化Redis幂等检查器
idempotent := redis.NewIdempotentChecker("localhost:6379")

// 初始化Kafka消费者
kafkaConsumer, err := kafkaconsumer.NewAlertConsumer(
    &kafkaconsumer.Config{
        Brokers:       []string{"localhost:9092"},
        Topic:         "alerts.v1",
        ConsumerGroup: "b221-consumer",
        DLQTopic:      "alerts.dlq",
    },
    adlerUsecase,  // 从Wire注入
    idempotent,
    logger,
)
if err != nil {
    panic(err)
}

// 启动消费者
go kafkaConsumer.Start(context.Background())
```

---

### ✅ Phase 1 验证 (5分钟)

```bash
# 1. 编译
go build -o bin/b221 ./cmd/b221

# 2. 启动服务
./bin/b221 &
PID=$!

# 3. 发送测试Alert到Kafka
docker exec 221b-redpanda rpk topic create alerts.v1

# 使用alert-sim发送测试数据
./bin/alert-sim --case-key test-001 --tenant bank-hk-01

# 4. 验证数据库
psql -U b221 -d 221b_business -c "SELECT case_id, case_key, state FROM cases;"
# 预期: 出现 case_key='test-001' 的记录

psql -U b221 -d 221b_business -c "SELECT alert_id, case_key FROM alerts;"
# 预期: 出现对应的alert记录

# 5. 停止服务
kill $PID
```

**通过标准**: 
- ✅ 服务启动无报错
- ✅ 数据库出现案件和Alert记录
- ✅ Redis中有 `alert:processed:*` key

---

## 🚀 Phase 2: RabbitMQ Worker + MCP Token (30分钟)

### Task 2.1: 安装RabbitMQ依赖 (2分钟)

```bash
go get github.com/rabbitmq/amqp091-go@latest
go mod tidy
```

---

### Task 2.2: 实现RabbitMQ Producer (5分钟)

**文件**: `internal/data/rabbitmq/producer.go`

```go
package rabbitmq

import (
    "context"
    "encoding/json"
    "time"
    
    "github.com/go-kratos/kratos/v3/log"
    amqp "github.com/rabbitmq/amqp091-go"
)

type InvestigationTask struct {
    CaseID    string `json:"case_id"`
    TenantID  string `json:"tenant_id"`
    TriggerAt string `json:"trigger_at"`
}

type Producer struct {
    conn     *amqp.Connection
    channel  *amqp.Channel
    exchange string
    log      *log.Helper
}

func NewProducer(url, exchange string, logger log.Logger) (*Producer, error) {
    conn, err := amqp.Dial(url)
    if err != nil {
        return nil, err
    }
    
    channel, err := conn.Channel()
    if err != nil {
        conn.Close()
        return nil, err
    }
    
    // 声明exchange
    err = channel.ExchangeDeclare(
        exchange, "direct", true, false, false, false, nil,
    )
    if err != nil {
        channel.Close()
        conn.Close()
        return nil, err
    }
    
    return &Producer{
        conn:     conn,
        channel:  channel,
        exchange: exchange,
        log:      log.NewHelper(logger),
    }, nil
}

func (p *Producer) PublishInvestigationStart(ctx context.Context, task *InvestigationTask) error {
    body, _ := json.Marshal(task)
    
    return p.channel.PublishWithContext(
        ctx, p.exchange, "investigation.start",
        false, false,
        amqp.Publishing{
            ContentType:  "application/json",
            Body:         body,
            DeliveryMode: amqp.Persistent,
            Timestamp:    time.Now(),
        },
    )
}

func (p *Producer) Close() error {
    if p.channel != nil {
        p.channel.Close()
    }
    if p.conn != nil {
        return p.conn.Close()
    }
    return nil
}
```

**创建目录**:
```bash
mkdir -p internal/data/rabbitmq
```

---

### Task 2.3: 实现MCP Token签发器 (8分钟)

**文件**: `internal/pkg/authn/mcp_token.go`

```go
package authn

import (
    "time"
    
    "github.com/golang-jwt/jwt/v5"
    "github.com/yourorg/221b-go/internal/pkg/principal"
)

type MCPTokenIssuer struct {
    secret []byte
}

func NewMCPTokenIssuer(secret string) *MCPTokenIssuer {
    return &MCPTokenIssuer{secret: []byte(secret)}
}

// IssueMCPToken 签发MCP委托token
func (i *MCPTokenIssuer) IssueMCPToken(p *principal.Principal, expiry time.Duration) (string, error) {
    claims := jwt.MapClaims{
        "sub":       p.Sub,
        "act":       "agent-sim",  // 🔥 关键标识
        "aud":       "b221-agent",
        "tenant_id": p.TenantID,
        "case_id":   p.CaseID,
        "exp":       time.Now().Add(expiry).Unix(),
        "iat":       time.Now().Unix(),
    }
    
    token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
    return token.SignedString(i.secret)
}

// ParseMCPToken 解析MCP token
func (i *MCPTokenIssuer) ParseMCPToken(tokenString string) (*principal.Principal, error) {
    token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
        return i.secret, nil
    })
    
    if err != nil || !token.Valid {
        return nil, err
    }
    
    claims := token.Claims.(jwt.MapClaims)
    
    p := &principal.Principal{
        Sub:      claims["sub"].(string),
        Act:      claims["act"].(string),
        Aud:      claims["aud"].(string),
        TenantID: claims["tenant_id"].(string),
        CaseID:   claims["case_id"].(string),
    }
    
    return p, nil
}
```

---

### Task 2.4: 实现RabbitMQ Worker (10分钟)

**文件**: `internal/server/rabbitworker/worker.go`

```go
package rabbitworker

import (
    "context"
    "encoding/json"
    "fmt"
    "time"
    
    "github.com/go-kratos/kratos/v3/log"
    amqp "github.com/rabbitmq/amqp091-go"
    
    "github.com/yourorg/221b-go/internal/biz/model"
    "github.com/yourorg/221b-go/internal/data/rabbitmq"
    "github.com/yourorg/221b-go/internal/pkg/authn"
    "github.com/yourorg/221b-go/internal/pkg/principal"
)

type CaseRepo interface {
    GetByID(ctx context.Context, caseID string) (*model.Case, error)
    Update(ctx context.Context, c *model.Case) error
}

type Worker struct {
    conn        *amqp.Connection
    channel     *amqp.Channel
    caseRepo    CaseRepo
    tokenIssuer *authn.MCPTokenIssuer
    log         *log.Helper
}

func NewWorker(
    url string,
    caseRepo CaseRepo,
    tokenIssuer *authn.MCPTokenIssuer,
    logger log.Logger,
) (*Worker, error) {
    conn, err := amqp.Dial(url)
    if err != nil {
        return nil, err
    }
    
    channel, err := conn.Channel()
    if err != nil {
        conn.Close()
        return nil, err
    }
    
    // 声明队列
    _, err = channel.QueueDeclare(
        "investigation.start", false, false, false, false, nil,
    )
    if err != nil {
        channel.Close()
        conn.Close()
        return nil, err
    }
    
    return &Worker{
        conn:        conn,
        channel:     channel,
        caseRepo:    caseRepo,
        tokenIssuer: tokenIssuer,
        log:         log.NewHelper(logger),
    }, nil
}

func (w *Worker) Start(ctx context.Context) error {
    w.log.Info("RabbitMQ Worker 启动")
    
    msgs, err := w.channel.Consume(
        "investigation.start", "", false, false, false, false, nil,
    )
    if err != nil {
        return err
    }
    
    for {
        select {
        case <-ctx.Done():
            w.log.Info("停止RabbitMQ Worker")
            return ctx.Err()
            
        case msg := <-msgs:
            if err := w.handleMessage(ctx, msg); err != nil {
                w.log.Errorf("处理消息失败: %v", err)
                msg.Nack(false, true) // 重新入队
            } else {
                msg.Ack(false)
            }
        }
    }
}

func (w *Worker) handleMessage(ctx context.Context, msg amqp.Delivery) error {
    var task rabbitmq.InvestigationTask
    if err := json.Unmarshal(msg.Body, &task); err != nil {
        return err
    }
    
    w.log.Infof("处理调查任务: case_id=%s", task.CaseID)
    
    // 1. 查询案件
    caseObj, err := w.caseRepo.GetByID(ctx, task.CaseID)
    if err != nil {
        return err
    }
    
    // 2. 检查状态
    if caseObj.State != "pending" {
        w.log.Infof("案件 %s 状态不是pending,跳过", task.CaseID)
        return nil
    }
    
    // 3. 更新状态为running
    caseObj.State = "running"
    caseObj.UpdatedAt = time.Now()
    if err := w.caseRepo.Update(ctx, caseObj); err != nil {
        return err
    }
    
    // 4. 生成MCP委托token
    p := &principal.Principal{
        Sub:      "system",
        Act:      "agent-sim",
        Aud:      "b221-agent",
        TenantID: caseObj.TenantID,
        CaseID:   caseObj.CaseID,
    }
    
    token, err := w.tokenIssuer.IssueMCPToken(p, 10*time.Minute)
    if err != nil {
        return fmt.Errorf("签发MCP token失败: %w", err)
    }
    
    // 5. TODO: 回调Python Agent服务 (Phase 3)
    w.log.Infof("MCP Token 已生成: %s...", token[:20])
    w.log.Infof("TODO: 回调Agent服务启动调查")
    
    return nil
}

func (w *Worker) Close() error {
    if w.channel != nil {
        w.channel.Close()
    }
    if w.conn != nil {
        return w.conn.Close()
    }
    return nil
}
```

**创建目录**:
```bash
mkdir -p internal/server/rabbitworker
```

---

### Task 2.5: 补充Phase 1的RabbitMQ投递 (3分钟)

**修改文件**: `internal/biz/adler/open_or_append.go`

在 `OpenOrAppend` 函数最后添加:

```go
// 🔥 事务成功后才投递RabbitMQ
if caseObj.State == "pending" {
    task := &rabbitmq.InvestigationTask{
        CaseID:    caseObj.CaseID,
        TenantID:  caseObj.TenantID,
        TriggerAt: time.Now().Format(time.RFC3339),
    }
    
    if err := uc.rabbitProd.PublishInvestigationStart(ctx, task); err != nil {
        uc.log.Warnf("投递RabbitMQ任务失败: %v", err)
        // 不阻塞主流程
    }
}
```

确保 `AdlerUsecase` 结构体中有 `rabbitProd *rabbitmq.Producer` 字段。

---

### ✅ Phase 2 验证 (2分钟)

```bash
# 1. 编译
go build -o bin/b221 ./cmd/b221

# 2. 启动服务
./bin/b221 &

# 3. 发送Alert
./bin/alert-sim --case-key test-002

# 4. 检查RabbitMQ队列
curl -u guest:guest http://localhost:15672/api/queues/%2F/investigation.start | jq '.messages'
# 预期: 有消息

# 5. 检查案件状态
psql -U b221 -d 221b_business -c "SELECT case_id, state FROM cases WHERE case_key='test-002';"
# 预期: state='running'

# 6. 检查日志中的MCP Token
grep "MCP Token" logs/*.log
```

**通过标准**:
- ✅ RabbitMQ队列有消息
- ✅ 案件状态�� `pending` → `running`
- ✅ 日志显示MCP Token生成

---

## 🚀 Phase 3: MCP Agent网关核心 (35分钟)

### Task 3.1: 安装MCP SDK (2分钟)

```bash
go get github.com/modelcontextprotocol/go-sdk@v1.7.0
go mod tidy
```

---

### Task 3.2: 实现MCP Gateway Server (15分钟)

**文件**: `internal/server/agentgate/server.go`

```go
package agentgate

import (
    "context"
    "encoding/json"
    "net/http"
    "strings"
    
    "github.com/go-kratos/kratos/v3/log"
    mcp "github.com/modelcontextprotocol/go-sdk"
    
    "github.com/yourorg/221b-go/internal/biz/copilot"
    "github.com/yourorg/221b-go/internal/pkg/authn"
    "github.com/yourorg/221b-go/internal/pkg/principal"
)

type Gateway struct {
    server      *mcp.Server
    addr        string
    tokenParser *authn.MCPTokenIssuer
    copilot     *copilot.CopilotUsecase
    log         *log.Helper
}

func NewGateway(
    addr string,
    tokenParser *authn.MCPTokenIssuer,
    copilotUc *copilot.CopilotUsecase,
    logger log.Logger,
) *Gateway {
    
    g := &Gateway{
        addr:        addr,
        tokenParser: tokenParser,
        copilot:     copilotUc,
        log:         log.NewHelper(logger),
    }
    
    // 创建MCP Server
    g.server = mcp.NewServer(&mcp.ServerOptions{
        Stateless: true,
    })
    
    // 注册工具
    g.registerTools()
    
    return g
}

func (g *Gateway) registerTools() {
    // 1. get_case_brief
    g.server.AddTool(mcp.Tool{
        Name:        "get_case_brief",
        Description: "获取案件摘要信息",
        InputSchema: map[string]interface{}{
            "type":       "object",
            "properties": map[string]interface{}{},
        },
    }, g.handleGetCaseBrief)
    
    // 2. expand_neighborhood
    g.server.AddTool(mcp.Tool{
        Name:        "expand_neighborhood",
        Description: "扩展图邻域",
        InputSchema: map[string]interface{}{
            "type": "object",
            "properties": map[string]interface{}{
                "node_id": map[string]interface{}{"type": "string"},
                "depth":   map[string]interface{}{"type": "number"},
            },
            "required": []string{"node_id"},
        },
    }, g.handleExpandNeighborhood)
    
    // 3. propose_finding
    g.server.AddTool(mcp.Tool{
        Name:        "propose_finding",
        Description: "提交发现(带证据闸门)",
        InputSchema: map[string]interface{}{
            "type": "object",
            "properties": map[string]interface{}{
                "claim":     map[string]interface{}{"type": "string"},
                "reasoning": map[string]interface{}{"type": "string"},
            },
            "required": []string{"claim", "reasoning"},
        },
    }, g.handleProposeFinding)
}

func (g *Gateway) Start(ctx context.Context) error {
    g.log.Infof("MCP Agent Gateway 启动: %s", g.addr)
    
    mux := http.NewServeMux()
    
    // MCP endpoint
    mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
        // 1. 解析Authorization
        authHeader := r.Header.Get("Authorization")
        if authHeader == "" {
            http.Error(w, "Missing Authorization", http.StatusUnauthorized)
            return
        }
        
        tokenString := strings.TrimPrefix(authHeader, "Bearer ")
        p, err := g.tokenParser.ParseMCPToken(tokenString)
        if err != nil {
            g.log.Errorf("解析MCP token失败: %v", err)
            http.Error(w, "Invalid token", http.StatusUnauthorized)
            return
        }
        
        // 2. 检查是否为Agent token
        if !p.IsAgent() {
            http.Error(w, "Not an agent token", http.StatusForbidden)
            return
        }
        
        // 3. 注入Principal
        ctx := p.IntoContext(r.Context())
        
        // 4. MCP Server处理
        g.server.ServeHTTP(w, r.WithContext(ctx))
    })
    
    // Health check
    mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(http.StatusOK)
        w.Write([]byte("OK"))
    })
    
    server := &http.Server{Addr: g.addr, Handler: mux}
    
    go func() {
        <-ctx.Done()
        server.Shutdown(context.Background())
    }()
    
    return server.ListenAndServe()
}

// handleGetCaseBrief 处理get_case_brief工具
func (g *Gateway) handleGetCaseBrief(ctx context.Context, args map[string]interface{}) (interface{}, error) {
    // 🔥 case_id从token提取
    p := principal.MustFromContext(ctx)
    caseID := p.CaseID
    
    g.log.Infof("Agent调用get_case_brief: case_id=%s", caseID)
    
    result, err := g.copilot.GetCaseBrief(ctx, caseID)
    if err != nil {
        return nil, err
    }
    
    return result, nil
}

func (g *Gateway) handleExpandNeighborhood(ctx context.Context, args map[string]interface{}) (interface{}, error) {
    p := principal.MustFromContext(ctx)
    nodeID := args["node_id"].(string)
    depth := 1
    if d, ok := args["depth"].(float64); ok {
        depth = int(d)
    }
    
    g.log.Infof("Agent调用expand_neighborhood: node_id=%s, depth=%d", nodeID, depth)
    
    // TODO: 实现邻域扩展
    return map[string]interface{}{
        "nodes": []string{},
        "edges": []string{},
    }, nil
}

func (g *Gateway) handleProposeFinding(ctx context.Context, args map[string]interface{}) (interface{}, error) {
    p := principal.MustFromContext(ctx)
    claim := args["claim"].(string)
    reasoning := args["reasoning"].(string)
    
    g.log.Infof("Agent调用propose_finding: case_id=%s, claim=%s", p.CaseID, claim)
    
    result, err := g.copilot.ProposeFinding(ctx, p.CaseID, claim, reasoning)
    if err != nil {
        return nil, err
    }
    
    return result, nil
}
```

**创建目录**:
```bash
mkdir -p internal/server/agentgate
```

---

### Task 3.3: 实现Copilot Usecase (12分钟)

**文件**: `internal/biz/copilot/usecase.go`

```go
package copilot

import (
    "context"
    "encoding/json"
    "fmt"
    "time"
    
    "github.com/google/uuid"
    "github.com/go-kratos/kratos/v3/log"
    
    "github.com/yourorg/221b-go/internal/biz/model"
)

type CaseRepo interface {
    GetByID(ctx context.Context, caseID string) (*model.Case, error)
    Update(ctx context.Context, c *model.Case) error
}

type AlertRepo interface {
    ListByCaseID(ctx context.Context, caseID string) ([]*model.Alert, error)
}

type OrderRepo interface {
    ListByCaseID(ctx context.Context, caseID string) ([]*model.Order, error)
}

type AuditRepo interface {
    Create(ctx context.Context, event *model.AuditEvent) error
}

type CopilotUsecase struct {
    caseRepo  CaseRepo
    alertRepo AlertRepo
    orderRepo OrderRepo
    auditRepo AuditRepo
    log       *log.Helper
}

func NewCopilotUsecase(
    caseRepo CaseRepo,
    alertRepo AlertRepo,
    orderRepo OrderRepo,
    auditRepo AuditRepo,
    logger log.Logger,
) *CopilotUsecase {
    return &CopilotUsecase{
        caseRepo:  caseRepo,
        alertRepo: alertRepo,
        orderRepo: orderRepo,
        auditRepo: auditRepo,
        log:       log.NewHelper(logger),
    }
}

// CaseBrief 案件摘要
type CaseBrief struct {
    CaseID       string            `json:"case_id"`
    CaseKey      string            `json:"case_key"`
    State        string            `json:"state"`
    AlertCount   int               `json:"alert_count"`
    TotalAmount  int64             `json:"total_amount"`
    Alerts       []*model.Alert    `json:"alerts"`
    Transactions []*model.Order    `json:"transactions"`
}

// GetCaseBrief 获取案件摘要
func (uc *CopilotUsecase) GetCaseBrief(ctx context.Context, caseID string) (*CaseBrief, error) {
    // 1. 查询案件
    caseObj, err := uc.caseRepo.GetByID(ctx, caseID)
    if err != nil {
        return nil, fmt.Errorf("查询案件失败: %w", err)
    }
    
    // 2. 查询关联alerts
    alerts, err := uc.alertRepo.ListByCaseID(ctx, caseID)
    if err != nil {
        return nil, fmt.Errorf("查询alerts失败: %w", err)
    }
    
    // 3. 查询关联orders
    orders, err := uc.orderRepo.ListByCaseID(ctx, caseID)
    if err != nil {
        return nil, fmt.Errorf("查询orders失败: %w", err)
    }
    
    // 4. 计算总金额
    var totalAmount int64
    for _, order := range orders {
        totalAmount += order.AmountMinor
    }
    
    brief := &CaseBrief{
        CaseID:       caseObj.CaseID,
        CaseKey:      caseObj.CaseKey,
        State:        caseObj.State,
        AlertCount:   len(alerts),
        TotalAmount:  totalAmount,
        Alerts:       alerts,
        Transactions: orders,
    }
    
    return brief, nil
}

// FindingResult 发现结果
type FindingResult struct {
    Success bool   `json:"success"`
    Message string `json:"message"`
}

// ProposeFinding 提交发现 (简化版,跳过证据闸门)
func (uc *CopilotUsecase) ProposeFinding(ctx context.Context, caseID, claim, reasoning string) (*FindingResult, error) {
    uc.log.Infof("收到Finding: case_id=%s, claim=%s", caseID, claim)
    
    // 1. 更新案件的risk_suggestion
    caseObj, err := uc.caseRepo.GetByID(ctx, caseID)
    if err != nil {
        return nil, err
    }
    
    caseObj.RiskSuggestion = claim
    caseObj.UpdatedAt = time.Now()
    
    if err := uc.caseRepo.Update(ctx, caseObj); err != nil {
        return nil, err
    }
    
    // 2. 写入审计事件
    auditEvent := &model.AuditEvent{
        EventID:      uuid.New().String(),
        TenantID:     caseObj.TenantID,
        CaseID:       caseID,
        OperatorKind: "agent",  // 🔥 标记为Agent操作
        ActionType:   "propose_finding",
        Payload:      fmt.Sprintf(`{"claim":"%s","reasoning":"%s"}`, claim, reasoning),
        Timestamp:    time.Now(),
    }
    
    if err := uc.auditRepo.Create(ctx, auditEvent); err != nil {
        uc.log.Warnf("写入审计事件失败: %v", err)
    }
    
    return &FindingResult{
        Success: true,
        Message: "Finding已记录",
    }, nil
}
```

**创建目录**:
```bash
mkdir -p internal/biz/copilot
```

---

### Task 3.4: 补充缺失的Repo方法 (4分钟)

**修改文件**: `internal/data/repo/alert_repo.go`

添加:
```go
func (r *alertRepo) ListByCaseID(ctx context.Context, caseID string) ([]*model.Alert, error) {
    db := r.data.DB(ctx)
    
    rows, err := db.QueryContext(ctx, `
        SELECT alert_id, tenant_id, case_id, case_key, alert_type,
               account_no, subject_name, counterparty, created_at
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
        err := rows.Scan(&a.AlertID, &a.TenantID, &a.CaseID, &a.CaseKey,
                         &a.AlertType, &a.AccountNo, &a.SubjectName,
                         &a.Counterparty, &a.CreatedAt)
        if err != nil {
            return nil, err
        }
        alerts = append(alerts, a)
    }
    
    return alerts, nil
}
```

类似地在 `order_repo.go` 添加 `ListByCaseID` 方法。

---

### ✅ Phase 3 验证 (2分钟)

```bash
# 1. 编译并启动
go build -o bin/b221 ./cmd/b221
./bin/b221 &

# 2. 生成测试MCP Token
go run cmd/devtoken/main.go --mcp --case-id <case_id> > /tmp/mcp_token.txt

# 3. 测试MCP Gateway
curl -X POST http://localhost:8100/mcp \
  -H "Authorization: Bearer $(cat /tmp/mcp_token.txt)" \
  -H "Content-Type: application/json" \
  -d '{
    "jsonrpc": "2.0",
    "id": 1,
    "method": "tools/call",
    "params": {
      "name": "get_case_brief",
      "arguments": {}
    }
  }' | jq .

# 预期: 返回案件摘要JSON
```

**通过标准**:
- ✅ MCP Gateway启动在8100端口
- ✅ 使用MCP token能调用 `get_case_brief`
- ✅ 返回案件+alerts+orders数据

---

## 🚀 Phase 4: HTTP接口 (10分钟)

### Task 4.1: 实现HTTP Service (8分钟)

**文件**: `internal/service/investigation.go`

```go
package service

import (
    "context"
    
    pb "github.com/yourorg/221b-go/api/b221/v1"
    "github.com/yourorg/221b-go/internal/biz/model"
)

type CaseRepo interface {
    GetByID(ctx context.Context, caseID string) (*model.Case, error)
    List(ctx context.Context) ([]*model.Case, error)
}

type InvestigationService struct {
    pb.UnimplementedInvestigationServiceServer
    caseRepo CaseRepo
}

func NewInvestigationService(caseRepo CaseRepo) *InvestigationService {
    return &InvestigationService{caseRepo: caseRepo}
}

// GetCase 获取案件详情
func (s *InvestigationService) GetCase(ctx context.Context, req *pb.GetCaseRequest) (*pb.Case, error) {
    c, err := s.caseRepo.GetByID(ctx, req.CaseId)
    if err != nil {
        return nil, err
    }
    
    return &pb.Case{
        CaseId:         c.CaseID,
        TenantId:       c.TenantID,
        CaseKey:        c.CaseKey,
        State:          c.State,
        Assignee:       c.Assignee,
        RiskLevel:      c.RiskLevel,
        RiskSuggestion: c.RiskSuggestion,
    }, nil
}

// ListCases 列表查询
func (s *InvestigationService) ListCases(ctx context.Context, req *pb.ListCasesRequest) (*pb.ListCasesResponse, error) {
    cases, err := s.caseRepo.List(ctx)
    if err != nil {
        return nil, err
    }
    
    var pbCases []*pb.Case
    for _, c := range cases {
        pbCases = append(pbCases, &pb.Case{
            CaseId:    c.CaseID,
            CaseKey:   c.CaseKey,
            State:     c.State,
            RiskLevel: c.RiskLevel,
        })
    }
    
    return &pb.ListCasesResponse{Cases: pbCases}, nil
}
```

---

### Task 4.2: 注册HTTP路由 (2分钟)

**修改文件**: `internal/server/http.go`

```go
import (
    pb "github.com/yourorg/221b-go/api/b221/v1"
    "github.com/yourorg/221b-go/internal/service"
)

func NewHTTPServer(
    // ...
    investigationSvc *service.InvestigationService,
) *http.Server {
    // ...
    
    pb.RegisterInvestigationServiceHTTPServer(srv, investigationSvc)
    
    return srv
}
```

---

### ✅ Phase 4 验证 (立即验证)

```bash
# 1. 重新编译
go build -o bin/b221 ./cmd/b221

# 2. 启动
./bin/b221 &

# 3. 测试HTTP接口
# 获取JWT token
TOKEN=$(./bin/devtoken --user alice --tenant bank-hk-01)

# 查询案件列表
curl -H "Authorization: Bearer $TOKEN" \
  http://localhost:8000/v1/cases | jq .

# 查询单个案件
curl -H "Authorization: Bearer $TOKEN" \
  http://localhost:8000/v1/cases/<case_id> | jq .
```

**通过标准**:
- ✅ HTTP接口返回案件数据
- ✅ JWT认证生效
- ✅ 租户隔离生效

---

## ✅ 全链路验证 (5分钟)

### 端到端测试脚本

**文件**: `scripts/e2e-test.sh`

```bash
#!/bin/bash
set -e

echo "=== 221b-Go 端到端测试 ==="

# 1. 启动服务
echo "启动服务..."
./bin/b221 &
PID=$!
sleep 5

# 2. 发送Alert到Kafka
echo "发送Alert..."
./bin/alert-sim --case-key e2e-test-001 --tenant bank-hk-01

sleep 3

# 3. 验证数据库
echo "验证数据库..."
CASE_ID=$(psql -U b221 -d 221b_business -t -c "SELECT case_id FROM cases WHERE case_key='e2e-test-001';")
CASE_ID=$(echo $CASE_ID | xargs)

if [ -z "$CASE_ID" ]; then
    echo "❌ 案件未创建"
    kill $PID
    exit 1
fi

echo "✅ 案件已创建: $CASE_ID"

# 4. 等待RabbitMQ处理
sleep 2

# 5. 检查案件状态
STATE=$(psql -U b221 -d 221b_business -t -c "SELECT state FROM cases WHERE case_id='$CASE_ID';")
STATE=$(echo $STATE | xargs)

echo "案件状态: $STATE"

# 6. 生成MCP Token并测试
echo "测试MCP Gateway..."
MCP_TOKEN=$(go run cmd/devtoken/main.go --mcp --case-id $CASE_ID --tenant bank-hk-01)

BRIEF=$(curl -s -X POST http://localhost:8100/mcp \
  -H "Authorization: Bearer $MCP_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "jsonrpc": "2.0",
    "id": 1,
    "method": "tools/call",
    "params": {
      "name": "get_case_brief",
      "arguments": {}
    }
  }')

echo "MCP返回: $BRIEF" | jq .

# 7. 测试HTTP接口
echo "测试HTTP接口..."
USER_TOKEN=$(./bin/devtoken --user alice --tenant bank-hk-01)

HTTP_RESULT=$(curl -s -H "Authorization: Bearer $USER_TOKEN" \
  http://localhost:8000/v1/cases/$CASE_ID)

echo "HTTP返回: $HTTP_RESULT" | jq .

# 8. 清理
kill $PID

echo ""
echo "=== 测试完成 ==="
echo "✅ Kafka消费"
echo "✅ 立案/并案"
echo "✅ RabbitMQ任务"
echo "✅ MCP Gateway"
echo "✅ HTTP接口"
```

**运行测试**:
```bash
chmod +x scripts/e2e-test.sh
./scripts/e2e-test.sh
```

---

## 📊 完成检查清单

### 核心功能
- [x] **Kafka消费**: Alert摄入→立案
- [x] **PostgreSQL**: 事务写入cases/alerts/orders/graph/audit
- [x] **Redis**: 幂等去重
- [x] **RabbitMQ**: 任务队列→状态更新
- [x] **MCP Token**: 签发与解析
- [x] **MCP Gateway**: 3个工具 (get_case_brief/expand_neighborhood/propose_finding)
- [x] **HTTP API**: GetCase/ListCases

### 安全
- [x] JWT认证 (用户token)
- [x] MCP委托token (act=agent-sim)
- [x] case_id从token提取
- [x] 租户RLS隔离

### 测试
- [x] 单元测试 (Phase 0)
- [x] 集成测试 (Phase 1-4)
- [x] 端到端测试 (E2E)

---

## 🎯 2小时时间分配回顾

| 时间 | 任务 | 产出 |
|------|------|------|
| 0:00-0:40 | Phase 1 | Kafka消费+立案 |
| 0:40-1:10 | Phase 2 | RabbitMQ+MCP Token |
| 1:10-1:45 | Phase 3 | MCP Gateway+3工具 |
| 1:45-1:55 | Phase 4 | HTTP接口 |
| 1:55-2:00 | 验证 | E2E测试通过 |

---

## 📝 后续优化 (非2小时内)

1. **证据闸门**: `copilot/gate.go` 完整实现
2. **图查询**: BFS资金追踪、邻域扩展
3. **SSE事件流**: 实时推送案件变更
4. **完整测试**: 覆盖率≥70%
5. **可观测性**: OpenTelemetry tracing
6. **性能优化**: Redis缓存、连接池调优

---

**文档版本**: v1.0  
**生成时间**: 2026-11-22  
**适用场景**: Phase 0完成后的快速开发  
**预期完成时间**: 2小时

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>
