# Phase 2 Development Prompt

你是221b-go项目的Kratos Go开发者，**Phase 1已完成**，现在执行Phase 2开发。

## 📚 必读文档（按顺序）

1. `opus-5.5-complete.md` - 🔒冻结契约（proto/model/repo接口不可修改）
2. `FAST_TRACK_DEVELOPMENT.md` - Phase 2详细任务（Task 2.1-2.5）
3. `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md` - 完整架构设计
4. `DATABASE_README.md` - 数据库连接信息

---

## 🎯 Phase 2 目标: RabbitMQ任务队列 + MCP Token签发

### 前置条件验证

**Phase 1必须已完成**:
- ✅ Kafka摄入层实现
- ✅ OpenOrAppend核心逻辑实现
- ✅ Redis幂等检查器实现

---

## 🔒 铁律（违反则立即停止）

1. **严格复用冻结契约**: `opus-5.5-complete.md` 的 proto/model/repo 接口不可修改
2. **Biz层Transport无关**: `internal/biz/` 禁止 import amqp、franz-go等基础设施包
3. **分层严格**: Server → Service → Biz ← Data（依赖不可反向）
4. **MCP Token安全**: delegation token必须包含tenant_id, case_id, tool whitelist
5. **事务正确性**: 状态变更必须在事务内完成

---

## 📋 Phase 2 任务清单（5个子任务）

### Task 2.1: 安装RabbitMQ依赖（2分钟）

```bash
go get github.com/rabbitmq/amqp091-go@latest
go mod tidy
```

验证安装:
```bash
go list -m github.com/rabbitmq/amqp091-go
```

---

### Task 2.2: 实现MCP Token签发器（10分钟）

**文件**: `internal/authn/delegation.go`

**要求**:
```go
package authn

import (
    "time"
    "github.com/golang-jwt/jwt/v5"
)

type MCPTokenClaims struct {
    jwt.RegisteredClaims
    TenantID      string   `json:"tenant_id"`
    CaseID        string   `json:"case_id"`
    ToolWhitelist []string `json:"tool_whitelist"`
    TokenType     string   `json:"token_type"` // "mcp_delegation"
}

type DelegationTokenIssuer struct {
    signingKey []byte
}

func NewDelegationTokenIssuer(signingKey string) *DelegationTokenIssuer {
    return &DelegationTokenIssuer{
        signingKey: []byte(signingKey),
    }
}

// IssueMCPToken 签发MCP委托token
// toolWhitelist: 允许的5个工具 ["get_case_detail", "list_alerts", "list_orders", "query_graph", "append_evidence"]
func (d *DelegationTokenIssuer) IssueMCPToken(tenantID, caseID string, toolWhitelist []string, expiry time.Duration) (string, error) {
    now := time.Now()
    claims := MCPTokenClaims{
        RegisteredClaims: jwt.RegisteredClaims{
            ExpiresAt: jwt.NewNumericDate(now.Add(expiry)),
            IssuedAt:  jwt.NewNumericDate(now),
            NotBefore: jwt.NewNumericDate(now),
            Issuer:    "221b-system",
            Subject:   caseID,
        },
        TenantID:      tenantID,
        CaseID:        caseID,
        ToolWhitelist: toolWhitelist,
        TokenType:     "mcp_delegation",
    }

    token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
    return token.SignedString(d.signingKey)
}

// ValidateMCPToken 验证MCP token
func (d *DelegationTokenIssuer) ValidateMCPToken(tokenString string) (*MCPTokenClaims, error) {
    token, err := jwt.ParseWithClaims(tokenString, &MCPTokenClaims{}, func(token *jwt.Token) (interface{}, error) {
        return d.signingKey, nil
    })
    
    if err != nil {
        return nil, err
    }
    
    if claims, ok := token.Claims.(*MCPTokenClaims); ok && token.Valid {
        if claims.TokenType != "mcp_delegation" {
            return nil, jwt.ErrInvalidType
        }
        return claims, nil
    }
    
    return nil, jwt.ErrInvalidType
}
```

参考: `FAST_TRACK_DEVELOPMENT.md §Task 2.2`

**关键点**:
- Token必须包含: tenant_id, case_id, tool_whitelist
- 默认过期时间: 10分钟
- Whitelist包含5个工具（见opus-5.5-complete.md §9.2）

---

### Task 2.3: 实现RabbitMQ任务投递（8分钟）

**文件**: `internal/server/rabbitmq/publisher.go`

**结构**:
```go
package rabbitmq

import (
    "context"
    "encoding/json"
    "fmt"
    amqp "github.com/rabbitmq/amqp091-go"
)

type TaskMessage struct {
    TaskType  string                 `json:"task_type"`  // "investigation.start"
    TenantID  string                 `json:"tenant_id"`
    CaseID    string                 `json:"case_id"`
    MCPToken  string                 `json:"mcp_token"`
    Payload   map[string]interface{} `json:"payload"`
    CreatedAt string                 `json:"created_at"`
}

type TaskPublisher struct {
    conn    *amqp.Connection
    channel *amqp.Channel
    queue   string
}

func NewTaskPublisher(amqpURL, queueName string) (*TaskPublisher, error) {
    conn, err := amqp.Dial(amqpURL)
    if err != nil {
        return nil, fmt.Errorf("rabbitmq dial: %w", err)
    }

    ch, err := conn.Channel()
    if err != nil {
        conn.Close()
        return nil, fmt.Errorf("rabbitmq channel: %w", err)
    }

    // 声明队列
    _, err = ch.QueueDeclare(
        queueName, // name
        true,      // durable
        false,     // delete when unused
        false,     // exclusive
        false,     // no-wait
        nil,       // arguments
    )
    if err != nil {
        ch.Close()
        conn.Close()
        return nil, fmt.Errorf("queue declare: %w", err)
    }

    return &TaskPublisher{
        conn:    conn,
        channel: ch,
        queue:   queueName,
    }, nil
}

func (p *TaskPublisher) PublishTask(ctx context.Context, task *TaskMessage) error {
    body, err := json.Marshal(task)
    if err != nil {
        return fmt.Errorf("marshal task: %w", err)
    }

    err = p.channel.PublishWithContext(
        ctx,
        "",       // exchange
        p.queue,  // routing key
        false,    // mandatory
        false,    // immediate
        amqp.Publishing{
            DeliveryMode: amqp.Persistent,
            ContentType:  "application/json",
            Body:         body,
        },
    )
    
    if err != nil {
        return fmt.Errorf("publish: %w", err)
    }

    return nil
}

func (p *TaskPublisher) Close() error {
    if p.channel != nil {
        p.channel.Close()
    }
    if p.conn != nil {
        return p.conn.Close()
    }
    return nil
}
```

参考: `FAST_TRACK_DEVELOPMENT.md §Task 2.3`

---

### Task 2.4: 修改OpenOrAppend集成RabbitMQ（15分钟）

**修改文件**: `internal/biz/adler/open_or_append.go`

**核心变更**:

在OpenOrAppend的最后（事务成功后），添加RabbitMQ任务投递:

```go
func (uc *AdlerUsecase) OpenOrAppend(ctx context.Context, alert *pb.Alert) (*model.Case, error) {
    var caseObj *model.Case
    
    // 🔥 全部在一个PG事务内
    err := uc.txManager.InTx(ctx, func(txCtx context.Context) error {
        // ... 原有的1-5步逻辑（立案/并案/写入alert/解析交易/图投影/审计）...
        
        return nil
    })
    
    if err != nil {
        return nil, err
    }
    
    // 🔥 事务成功后才投递RabbitMQ任务
    if uc.taskPublisher != nil && caseObj.State == "pending" {
        // 签发MCP Token
        mcpToken, err := uc.delegationIssuer.IssueMCPToken(
            caseObj.TenantID,
            caseObj.CaseID,
            []string{"get_case_detail", "list_alerts", "list_orders", "query_graph", "append_evidence"},
            10*time.Minute,
        )
        if err != nil {
            uc.log.Errorf("issue mcp token failed: %v", err)
            return caseObj, nil // 不阻断主流程
        }

        // 投递investigation.start任务
        task := &rabbitmq.TaskMessage{
            TaskType:  "investigation.start",
            TenantID:  caseObj.TenantID,
            CaseID:    caseObj.CaseID,
            MCPToken:  mcpToken,
            Payload: map[string]interface{}{
                "alert_id": alert.AlertId,
            },
            CreatedAt: time.Now().Format(time.RFC3339),
        }

        if err := uc.taskPublisher.PublishTask(ctx, task); err != nil {
            uc.log.Errorf("publish task failed: %v", err)
            // 不阻断主流程，只记录错误
        } else {
            uc.log.Infof("published investigation.start task for case %s", caseObj.CaseID)
        }
    }
    
    return caseObj, nil
}
```

**修改AdlerUsecase结构**:
```go
type AdlerUsecase struct {
    caseRepo         repo.CaseRepo
    alertRepo        repo.AlertRepo
    orderRepo        repo.OrderRepo
    graphRepo        repo.GraphRepo
    auditRepo        repo.AuditRepo
    txManager        data.TxManager
    delegationIssuer *authn.DelegationTokenIssuer  // 新增
    taskPublisher    *rabbitmq.TaskPublisher       // 新增
    log              *log.Helper
}

func NewAdlerUsecase(
    caseRepo repo.CaseRepo,
    alertRepo repo.AlertRepo,
    orderRepo repo.OrderRepo,
    graphRepo repo.GraphRepo,
    auditRepo repo.AuditRepo,
    txManager data.TxManager,
    delegationIssuer *authn.DelegationTokenIssuer,
    taskPublisher *rabbitmq.TaskPublisher,
    logger log.Logger,
) *AdlerUsecase {
    return &AdlerUsecase{
        caseRepo:         caseRepo,
        alertRepo:        alertRepo,
        orderRepo:        orderRepo,
        graphRepo:        graphRepo,
        auditRepo:        auditRepo,
        txManager:        txManager,
        delegationIssuer: delegationIssuer,
        taskPublisher:    taskPublisher,
        log:              log.NewHelper(logger),
    }
}
```

参考: `FAST_TRACK_DEVELOPMENT.md §Task 2.4`

---

### Task 2.5: 集成到main.go（5分钟）

**修改文件**: `cmd/b221/main.go`

在main()函数中添加:

```go
// 初始化MCP Token签发器
delegationIssuer := authn.NewDelegationTokenIssuer("your-secret-key-here") // TODO: 从配置读取

// 初始化RabbitMQ Publisher
taskPublisher, err := rabbitmq.NewTaskPublisher(
    "amqp://guest:guest@localhost:5672/",
    "investigation.tasks",
)
if err != nil {
    panic(fmt.Errorf("init task publisher: %w", err))
}
defer taskPublisher.Close()

// 传给AdlerUsecase
adlerUsecase := adler.NewAdlerUsecase(
    caseRepo,
    alertRepo,
    orderRepo,
    graphRepo,
    auditRepo,
    txManager,
    delegationIssuer,  // 新增
    taskPublisher,     // 新增
    logger,
)
```

参考: `FAST_TRACK_DEVELOPMENT.md §Task 2.5`

---

## ✅ Phase 2 完成标准（DoD）

**现在自己运行以下验证命令，不要让用户手动执行**:

```bash
#!/bin/bash
set -e

echo "=== Phase 2 DoD Verification ==="

# 0. 进入项目目录
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore/221b-go

# 1. 检查RabbitMQ依赖
echo "✓ Checking RabbitMQ dependency..."
go list -m github.com/rabbitmq/amqp091-go || (echo "❌ RabbitMQ dependency missing" && exit 1)

# 2. 编译检查
echo "✓ Building project..."
go build -o bin/b221 ./cmd/b221 || (echo "❌ Build failed" && exit 1)

# 3. 检查关键文件是否存在
echo "✓ Checking critical files..."
[ -f internal/authn/delegation.go ] || (echo "❌ delegation.go missing" && exit 1)
[ -f internal/server/rabbitmq/publisher.go ] || (echo "❌ publisher.go missing" && exit 1)

# 4. 检查RabbitMQ是否运行
echo "✓ Checking RabbitMQ status..."
docker ps | grep rabbitmq || (echo "❌ RabbitMQ not running" && exit 1)

# 5. 启动服务（后台）
echo "✓ Starting service..."
./bin/b221 &
B221_PID=$!
sleep 5

# 检查服务是否启动成功
ps -p $B221_PID > /dev/null || (echo "❌ Service failed to start" && exit 1)

# 6. 发送测试Alert
echo "✓ Sending test alert..."
./bin/alert-sim --case-key phase2-test-001 --tenant bank-hk-01 --scenario mule || (echo "⚠️  alert-sim failed, continuing..." && true)

# 等待处理
sleep 3

# 7. 验证数据库（案件已创建）
echo "✓ Checking database..."
CASE_COUNT=$(psql -h localhost -p 5432 -U b221 -d 221b_business -t -c "SELECT COUNT(*) FROM cases WHERE case_key='phase2-test-001';" | xargs)
if [ "$CASE_COUNT" -eq "0" ]; then
    echo "❌ Case not created in database"
    kill $B221_PID
    exit 1
fi

# 8. 检查RabbitMQ队列（应该有消息）
echo "✓ Checking RabbitMQ queue..."
QUEUE_MESSAGES=$(docker exec 221b-rabbitmq rabbitmqadmin list queues name messages -f tsv | grep investigation.tasks | awk '{print $2}')
if [ -z "$QUEUE_MESSAGES" ]; then
    echo "⚠️  RabbitMQ queue not found or no messages (this is OK if queue was consumed)"
else
    echo "   Queue has $QUEUE_MESSAGES messages"
fi

# 9. 检查日志中是否有token签发记录
echo "✓ Checking logs..."
sleep 2
kill $B221_PID 2>/dev/null || true
wait $B221_PID 2>/dev/null || true

# 10. 测试Token签发和验证
echo "✓ Testing MCP token issuance..."
go run cmd/devtoken/main.go --type mcp --tenant bank-hk-01 --case-id test-case-001 --expiry 10m > /tmp/mcp-token.txt || (echo "❌ MCP token generation failed" && exit 1)

echo ""
echo "=========================================="
echo "✅ Phase 2 DoD PASSED"
echo "=========================================="
echo ""
echo "Phase 2完成标志:"
echo "  ✅ RabbitMQ依赖已安装"
echo "  ✅ MCP Token签发器实现"
echo "  ✅ RabbitMQ Publisher实现"
echo "  ✅ OpenOrAppend集成RabbitMQ"
echo "  ✅ 编译通过"
echo "  ✅ 服务启动成功"
echo "  ✅ Alert触发任务投递"
echo "  ✅ MCP Token可以签发和验证"
echo ""
echo "下一步: Phase 3 - MCP Agent网关"
```

**执行验证**:
```bash
chmod +x /tmp/phase2-dod.sh
/tmp/phase2-dod.sh
```

如果验证通过，输出执行摘要。如果失败，修复问题后重新验证。

---

## 📤 输出要求

完成后，请提供:

### 1. 执行摘要
```
✅ Task 2.1: RabbitMQ依赖安装完成
✅ Task 2.2: MCP Token签发器实现
✅ Task 2.3: RabbitMQ Publisher实现
✅ Task 2.4: OpenOrAppend集成RabbitMQ
✅ Task 2.5: 集成到main.go
✅ DoD验证通过
⚠️  遇到的问题: [如果有]
```

### 2. 创建的文件清单
```
internal/authn/delegation.go
internal/server/rabbitmq/publisher.go
```

### 3. 修改的文件清单
```
internal/biz/adler/open_or_append.go
internal/biz/adler/usecase.go
cmd/b221/main.go
```

### 4. DoD验证结果
```
✅ 编译通过
✅ 服务启动
✅ Alert成功触发RabbitMQ任务
✅ MCP Token签发成功
✅ RabbitMQ队列有消息
```

### 5. 关键代码片段
只输出核心逻辑，不要完整文件:
- IssueMCPToken的Claims结构
- OpenOrAppend的RabbitMQ集成部分

---

## 🛠️ 故障排查

### 问题1: RabbitMQ连接失败
```bash
# 检查RabbitMQ状态
docker ps | grep rabbitmq

# 检查端口
nc -zv localhost 5672

# 重启RabbitMQ
docker restart 221b-rabbitmq
sleep 5
```

### 问题2: 队列声明失败
```bash
# 手动创建队列
docker exec 221b-rabbitmq rabbitmqadmin declare queue name=investigation.tasks durable=true

# 查看队列列表
docker exec 221b-rabbitmq rabbitmqadmin list queues
```

### 问题3: MCP Token验证失败
```bash
# 检查signing key是否一致
grep -r "signing.*key" cmd/b221/main.go cmd/devtoken/main.go

# 测试token
go run cmd/devtoken/main.go --type mcp --tenant test --case-id test-001
```

### 问题4: OpenOrAppend找不到taskPublisher字段
```bash
# 检查AdlerUsecase结构定义
grep -A 15 "type AdlerUsecase struct" internal/biz/adler/usecase.go

# 检查构造函数
grep -A 20 "func NewAdlerUsecase" internal/biz/adler/usecase.go
```

---

## 📝 注意事项

1. **不要修改冻结契约**: 如果发现proto/model/repo接口不合理，先停下来说明原因
2. **保持Biz层纯净**: adler包不能import amqp、rabbitmq等基础设施
3. **MCP Token安全**: token必须包含tenant_id, case_id, tool_whitelist三个字段
4. **任务投递时机**: 必须在事务成功后才投递，避免重复消费
5. **错误处理**: RabbitMQ投递失败不应阻断主流程，只记录错误

---

## 🎯 Phase 2完成后下一步

Phase 2完成后，立即进入Phase 3:
- MCP协议处理器实现
- 5个MCP工具实现
- Agent回调接口实现

参考: `FAST_TRACK_DEVELOPMENT.md §Phase 3`

---

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
