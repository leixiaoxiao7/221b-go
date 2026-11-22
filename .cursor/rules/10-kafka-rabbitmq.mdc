# Kafka & RabbitMQ 使用指南

> v3.0 架构中的消息队列职责与实现要点

## 🎯 职责划分 (核心原则)

| 中间件 | 职责 | 典型场景 | Demo使用 |
|--------|------|---------|---------|
| **Kafka** | 告警/交易**数据流** | 银行持续推送告警 | ✅ 是 |
| **RabbitMQ** | 异步**任务队列** | 启动调查、导出报告 | ✅ 是 |
| **Redis** | 缓存 + 分布式锁 | 幂等、缓存、锁 | ✅ 是 |

## 📥 Kafka: 告警数据流

### 用途

**生产环境**: 银行系统持续推送告警/交易流  
**Demo环境**: alert-sim 模拟银行发送 Alert

### Topic 设计

| Topic | Key | Value | 保留期 | 分区数 |
|-------|-----|-------|-------|--------|
| `alerts.v1` | `tenant_id:case_key` | Alert JSON (protojson) | 7天 | 3 |
| `alerts.dlq.v1` | `tenant_id:case_key` | 失败的Alert + 错误原因 | 30天 | 1 |

### 消费者实现

**文件**: `internal/server/kafkaconsumer/consumer.go`

**关键点**:
```go
// 1. 使用 franz-go v1.22.3
import "github.com/twmb/franz-go/pkg/kgo"

// 2. 手动 commit (DisableAutoCommit)
client, _ := kgo.NewClient(
    kgo.SeedBrokers("localhost:9092"),
    kgo.ConsumerGroup("b221-alert-consumer"),
    kgo.ConsumeTopics("alerts.v1"),
    kgo.DisableAutoCommit(), // 🔥 手动commit
)

// 3. 处理时序
func (c *AlertConsumer) handleRecord(ctx context.Context, record *kgo.Record) error {
    // 1. 解析Alert
    var alert v1.Alert
    json.Unmarshal(record.Value, &alert)
    
    // 2. Redis幂等检查
    if c.idempotent.IsProcessed(ctx, alert.AlertId) {
        return nil // 跳过重复
    }
    
    // 3. 调用biz层 (PG事务)
    _, err := c.adler.OpenOrAppend(ctx, &alert)
    if err != nil {
        return err // 失败→重试or DLQ
    }
    
    // 4. 标记已处理
    c.idempotent.MarkProcessed(ctx, alert.AlertId, 7*24*time.Hour)
    
    return nil
}

// 4. 成功后才commit
if err := handleRecord(ctx, record); err != nil {
    // 发送到DLQ
    c.dlq.Send(ctx, record, err)
} else {
    // 成功才commit
    c.client.CommitRecords(ctx, record)
}
```

### 错误处理策略

| 错误类型 | 处理方式 | 重试 |
|---------|---------|------|
| 解析失败 (JSON) | 直接→DLQ | ❌ 不重试 |
| 业务参数非法 | 直接→DLQ | ❌ 不重试 |
| PG临时故障 | 重试3次→DLQ | ✅ 最多3次 |
| Redis故障 | 跳过去重，继续处理 | - |

### 单元测试 (kfake)

**参考**: `docs/IMPLEMENTATION_GUIDE.md §5.1`

```go
import "github.com/twmb/franz-go/pkg/kfake"

func TestAlertConsumer(t *testing.T) {
    // 1. 启动fake Kafka
    cluster, _ := kfake.NewCluster(kfake.NumBrokers(1))
    defer cluster.Close()
    
    // 2. 创建topic
    cluster.CreateTopic("alerts.v1", 3)
    
    // 3. Mock biz层
    mockAdler := &mockAdlerUsecase{}
    
    // 4. 创建Consumer
    consumer := NewAlertConsumer(cluster.ListenAddrs(), mockAdler, ...)
    
    // 5. 发送测试Alert
    producer.ProduceSync(ctx, &kgo.Record{
        Topic: "alerts.v1",
        Value: alertJSON,
    })
    
    // 6. 验证Mock调用
    mockAdler.AssertExpectations(t)
}
```

## 📤 RabbitMQ: 异步任务队列

### 用途

**生产环境**: 
- 启动调查任务
- 导出报告任务
- 审计事件异步落库

**Demo环境**: 启动调查任务

### Exchange/Queue 设计

| Exchange | Type | Queue | Routing Key | 用途 |
|----------|------|-------|-------------|------|
| `investigation` | direct | `investigation.start` | `investigation.start` | 启动调查任务 |
| `investigation-dlx` | fanout | `investigation.dlq` | - | 死信队列 |

### Producer 实现

**文件**: `internal/data/rabbitmq/producer.go`

```go
type Producer struct {
    conn     *amqp.Connection
    channel  *amqp.Channel
    exchange string
}

func (p *Producer) PublishInvestigationStart(ctx context.Context, task *InvestigationTask) error {
    body, _ := json.Marshal(task)
    
    return p.channel.PublishWithContext(
        ctx,
        p.exchange,             // "investigation"
        "investigation.start",  // routing key
        false,                  // mandatory
        false,                  // immediate
        amqp.Publishing{
            ContentType:  "application/json",
            Body:         body,
            DeliveryMode: amqp.Persistent, // 持久化
            Timestamp:    time.Now(),
        },
    )
}
```

### Worker 实现

**文件**: `internal/server/rabbitworker/worker.go`

```go
func (w *InvestigationWorker) Start(ctx context.Context) error {
    msgs, _ := w.channel.Consume(
        "investigation.start", // queue
        "",                    // consumer
        false,                 // auto-ack (手动ack)
        false, false, false, nil,
    )
    
    for msg := range msgs {
        var task InvestigationTask
        json.Unmarshal(msg.Body, &task)
        
        // 调用biz层
        err := w.copilot.StartInvestigation(ctx, task.CaseID)
        
        if err != nil {
            // 重试逻辑
            retryCount := getRetryCount(msg.Headers)
            if retryCount < 3 {
                msg.Nack(false, true) // requeue
            } else {
                msg.Nack(false, false) // 进死信
            }
        } else {
            msg.Ack(false) // 成功
        }
    }
    return nil
}
```

### 关键时序 (重要!)

```
1. Kafka消费Alert
2. OpenOrAppend完成 (PG事务COMMIT成功)
3. 🔥 事务成功后才投递RabbitMQ任务
4. 🔥 RabbitMQ投递成功后才Commit Kafka offset
```

**为什么这样设计？**
- ✅ 防止DB失败但任务已发出
- ✅ 至少一次处理保证
- ✅ 幂等由Redis保证

## 🔐 Redis: 缓存 + 锁 + 去重

### 职责1: Alert去重 (幂等)

**文件**: `internal/data/redis/idempotent.go`

```go
type IdempotentChecker struct {
    client *redis.Client
}

func (c *IdempotentChecker) IsProcessed(ctx context.Context, alertID string) bool {
    key := fmt.Sprintf("alert:processed:%s", alertID)
    exists := c.client.Exists(ctx, key).Val()
    return exists == 1
}

func (c *IdempotentChecker) MarkProcessed(ctx context.Context, alertID string, ttl time.Duration) error {
    key := fmt.Sprintf("alert:processed:%s", alertID)
    return c.client.Set(ctx, key, "1", ttl).Err()
}
```

**Key模式**: `alert:processed:{alert_id}`  
**TTL**: 7天

### 职责2: 分布式锁

```go
func (s *CaseService) ProcessAlert(alert Alert) error {
    lockKey := fmt.Sprintf("lock:case:%s", alert.CaseID)
    
    // 获取锁 (TTL 30秒)
    locked, _ := s.redis.SetNX(ctx, lockKey, "1", 30*time.Second).Result()
    if !locked {
        return errors.New("case is being processed")
    }
    defer s.redis.Del(ctx, lockKey)
    
    // 处理逻辑
    return s.doProcess(alert)
}
```

### 职责3: 缓存热数据

| 缓存项 | Key模式 | TTL | 写入者 |
|--------|---------|-----|--------|
| 案件基本信息 | `case:{case_id}:basic` | 1小时 | Go Repository |
| 图节点列表 | `case:{case_id}:graph:nodes` | 1小时 | Go Repository |
| 权限矩阵 | `role:{role_id}:permissions` | 永久 | Go Service |

## 🧪 测试策略

### Kafka测试 (kfake)

```bash
# 单元测试 (不需要docker)
go test -v -race ./internal/server/kafkaconsumer/...

# 使用kfake模拟Kafka
```

### RabbitMQ测试 (Mock)

```bash
# 单元测试 (内存Mock)
go test -v -race ./internal/server/rabbitworker/...
```

### 集成测试 (真实中间件)

```bash
# 启动docker-compose
docker-compose -f deploy/docker-compose.yaml up -d

# 运行集成测试
./bin/alert-sim --case-key mule-001
psql -U b221 -d 221b_business -c "SELECT * FROM cases;"
```

## 📖 参考文档

- **完整架构**: `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md §4.1-4.2`
- **实施指南**: `docs/IMPLEMENTATION_GUIDE.md §2.3-2.4`
- **中间件架构**: `docs/middleware-architecture.md` (软链接)
- **时序伪代码**: `docs/IMPLEMENTATION_GUIDE.md §3`

---

**核心原则**: Kafka数据流，RabbitMQ任务队列，职责清晰

**更新日期**: 2026-11-22  
**架构版本**: v3.0

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>
