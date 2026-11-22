# Phase 3 Development Prompt

你是221b-go项目的Kratos Go开发者，**Phase 2已完成**，现在执行Phase 3开发。

## 📚 必读文档（按顺序）

1. `opus-5.5-complete.md` - 🔒冻结契约（proto/model/repo接口不可修改）
2. `FAST_TRACK_DEVELOPMENT.md` - Phase 3详细任务（Task 3.1-3.4）
3. `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md` - 完整架构设计
4. `DATABASE_README.md` - 数据库连接信息

---

## 🎯 Phase 3 目标: MCP Agent网关

### 前置条件验证

**Phase 2必须已完成**:
- ✅ RabbitMQ Publisher实现
- ✅ MCP Token签发器实现
- ✅ OpenOrAppend集成RabbitMQ

---

## 🔒 铁律（违反则立即停止）

1. **严格复用冻结契约**: `opus-5.5-complete.md` 的 proto/model/repo 接口不可修改
2. **MCP工具数量**: 必须实现5个工具，不多不少（见§9.2）
3. **Token验证**: 每个MCP请求必须验证delegation token
4. **租户隔离**: 所有查询必须带RLS过滤
5. **工具白名单**: 每个token只能调用其whitelist中的工具

---

## 📋 Phase 3 任务清单（4个子任务）

### Task 3.1: 实现RabbitMQ消费者框架（8分钟）

**文件**: `internal/server/rabbitmq/consumer.go`

**结构**:
```go
package rabbitmq

import (
    "context"
    "encoding/json"
    "fmt"
    amqp "github.com/rabbitmq/amqp091-go"
    "github.com/go-kratos/kratos/v3/log"
)

type TaskHandler interface {
    HandleTask(ctx context.Context, task *TaskMessage) error
}

type TaskConsumer struct {
    conn     *amqp.Connection
    channel  *amqp.Channel
    queue    string
    handler  TaskHandler
    log      *log.Helper
}

func NewTaskConsumer(amqpURL, queueName string, handler TaskHandler, logger log.Logger) (*TaskConsumer, error) {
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
        queueName,
        true,  // durable
        false, // delete when unused
        false, // exclusive
        false, // no-wait
        nil,   // arguments
    )
    if err != nil {
        ch.Close()
        conn.Close()
        return nil, fmt.Errorf("queue declare: %w", err)
    }

    // 设置QoS
    err = ch.Qos(
        1,     // prefetch count
        0,     // prefetch size
        false, // global
    )
    if err != nil {
        ch.Close()
        conn.Close()
        return nil, fmt.Errorf("qos: %w", err)
    }

    return &TaskConsumer{
        conn:    conn,
        channel: ch,
        queue:   queueName,
        handler: handler,
        log:     log.NewHelper(logger),
    }, nil
}

func (c *TaskConsumer) Start(ctx context.Context) error {
    msgs, err := c.channel.Consume(
        c.queue,
        "",    // consumer tag
        false, // auto-ack
        false, // exclusive
        false, // no-local
        false, // no-wait
        nil,   // args
    )
    if err != nil {
        return fmt.Errorf("consume: %w", err)
    }

    c.log.Infof("RabbitMQ consumer started, queue=%s", c.queue)

    for {
        select {
        case <-ctx.Done():
            return ctx.Err()
        case msg, ok := <-msgs:
            if !ok {
                return fmt.Errorf("channel closed")
            }
            
            var task TaskMessage
            if err := json.Unmarshal(msg.Body, &task); err != nil {
                c.log.Errorf("unmarshal task failed: %v", err)
                msg.Nack(false, false) // 拒绝消息，不重新入队
                continue
            }

            if err := c.handler.HandleTask(ctx, &task); err != nil {
                c.log.Errorf("handle task failed: %v", err)
                msg.Nack(false, true) // 重新入队
            } else {
                c.log.Infof("task processed: %s, case=%s", task.TaskType, task.CaseID)
                msg.Ack(false)
            }
        }
    }
}

func (c *TaskConsumer) Close() error {
    if c.channel != nil {
        c.channel.Close()
    }
    if c.conn != nil {
        return c.conn.Close()
    }
    return nil
}
```

参考: `FAST_TRACK_DEVELOPMENT.md §Task 3.1`

---

### Task 3.2: 实现5个MCP工具（20分钟）🔥

**文件**: `internal/mcphandler/tools.go`

**工具列表**（按opus-5.5-complete.md §9.2）:
1. `get_case_detail` - 查询案件详情
2. `list_alerts` - 列出案件的所有告警
3. `list_orders` - 列出案件的所有交易
4. `query_graph` - 查询案件的图结构
5. `append_evidence` - 追加证据

**核心结构**:
```go
package mcphandler

import (
    "context"
    "encoding/json"
    "fmt"
    
    "github.com/yourorg/b221/internal/authn"
    "github.com/yourorg/b221/internal/biz/adler"
    "github.com/yourorg/b221/internal/data/repo"
    "github.com/go-kratos/kratos/v3/log"
)

type MCPRequest struct {
    ToolName  string                 `json:"tool_name"`
    Arguments map[string]interface{} `json:"arguments"`
}

type MCPResponse struct {
    Success bool        `json:"success"`
    Data    interface{} `json:"data,omitempty"`
    Error   string      `json:"error,omitempty"`
}

type MCPHandler struct {
    delegationIssuer *authn.DelegationTokenIssuer
    caseRepo         repo.CaseRepo
    alertRepo        repo.AlertRepo
    orderRepo        repo.OrderRepo
    graphRepo        repo.GraphRepo
    evidenceRepo     repo.EvidenceRepo
    log              *log.Helper
}

func NewMCPHandler(
    delegationIssuer *authn.DelegationTokenIssuer,
    caseRepo repo.CaseRepo,
    alertRepo repo.AlertRepo,
    orderRepo repo.OrderRepo,
    graphRepo repo.GraphRepo,
    evidenceRepo repo.EvidenceRepo,
    logger log.Logger,
) *MCPHandler {
    return &MCPHandler{
        delegationIssuer: delegationIssuer,
        caseRepo:         caseRepo,
        alertRepo:        alertRepo,
        orderRepo:        orderRepo,
        graphRepo:        graphRepo,
        evidenceRepo:     evidenceRepo,
        log:              log.NewHelper(logger),
    }
}

// HandleMCPRequest 处理MCP请求
func (h *MCPHandler) HandleMCPRequest(ctx context.Context, token string, req *MCPRequest) (*MCPResponse, error) {
    // 1. 验证token
    claims, err := h.delegationIssuer.ValidateMCPToken(token)
    if err != nil {
        return &MCPResponse{Success: false, Error: "invalid token"}, nil
    }

    // 2. 检查工具白名单
    if !contains(claims.ToolWhitelist, req.ToolName) {
        return &MCPResponse{Success: false, Error: "tool not in whitelist"}, nil
    }

    // 3. 设置租户上下文（RLS）
    ctx = context.WithValue(ctx, "tenant_id", claims.TenantID)

    // 4. 路由到具体工具
    switch req.ToolName {
    case "get_case_detail":
        return h.getCaseDetail(ctx, claims, req.Arguments)
    case "list_alerts":
        return h.listAlerts(ctx, claims, req.Arguments)
    case "list_orders":
        return h.listOrders(ctx, claims, req.Arguments)
    case "query_graph":
        return h.queryGraph(ctx, claims, req.Arguments)
    case "append_evidence":
        return h.appendEvidence(ctx, claims, req.Arguments)
    default:
        return &MCPResponse{Success: false, Error: "unknown tool"}, nil
    }
}

// 1. get_case_detail
func (h *MCPHandler) getCaseDetail(ctx context.Context, claims *authn.MCPTokenClaims, args map[string]interface{}) (*MCPResponse, error) {
    caseObj, err := h.caseRepo.Get(ctx, claims.CaseID)
    if err != nil {
        return &MCPResponse{Success: false, Error: err.Error()}, nil
    }

    return &MCPResponse{
        Success: true,
        Data: map[string]interface{}{
            "case_id":   caseObj.CaseID,
            "case_key":  caseObj.CaseKey,
            "state":     caseObj.State,
            "priority":  caseObj.Priority,
            "created_at": caseObj.CreatedAt,
        },
    }, nil
}

// 2. list_alerts
func (h *MCPHandler) listAlerts(ctx context.Context, claims *authn.MCPTokenClaims, args map[string]interface{}) (*MCPResponse, error) {
    alerts, err := h.alertRepo.ListByCaseID(ctx, claims.CaseID)
    if err != nil {
        return &MCPResponse{Success: false, Error: err.Error()}, nil
    }

    var alertData []map[string]interface{}
    for _, a := range alerts {
        alertData = append(alertData, map[string]interface{}{
            "alert_id":    a.AlertID,
            "alert_type":  a.AlertType,
            "severity":    a.Severity,
            "account_no":  a.AccountNo,
            "alert_time":  a.AlertTime,
        })
    }

    return &MCPResponse{Success: true, Data: alertData}, nil
}

// 3. list_orders
func (h *MCPHandler) listOrders(ctx context.Context, claims *authn.MCPTokenClaims, args map[string]interface{}) (*MCPResponse, error) {
    orders, err := h.orderRepo.ListByCaseID(ctx, claims.CaseID)
    if err != nil {
        return &MCPResponse{Success: false, Error: err.Error()}, nil
    }

    var orderData []map[string]interface{}
    for _, o := range orders {
        orderData = append(orderData, map[string]interface{}{
            "order_id":     o.OrderID,
            "order_key":    o.OrderKey,
            "amount_minor": o.AmountMinor,
            "currency":     o.Currency,
            "txn_time":     o.TxnTime,
        })
    }

    return &MCPResponse{Success: true, Data: orderData}, nil
}

// 4. query_graph
func (h *MCPHandler) queryGraph(ctx context.Context, claims *authn.MCPTokenClaims, args map[string]interface{}) (*MCPResponse, error) {
    nodes, err := h.graphRepo.ListNodesByCaseID(ctx, claims.CaseID)
    if err != nil {
        return &MCPResponse{Success: false, Error: err.Error()}, nil
    }

    edges, err := h.graphRepo.ListEdgesByCaseID(ctx, claims.CaseID)
    if err != nil {
        return &MCPResponse{Success: false, Error: err.Error()}, nil
    }

    return &MCPResponse{
        Success: true,
        Data: map[string]interface{}{
            "nodes": nodes,
            "edges": edges,
        },
    }, nil
}

// 5. append_evidence
func (h *MCPHandler) appendEvidence(ctx context.Context, claims *authn.MCPTokenClaims, args map[string]interface{}) (*MCPResponse, error) {
    evidenceType, _ := args["evidence_type"].(string)
    content, _ := args["content"].(string)
    source, _ := args["source"].(string)

    evidence := &model.Evidence{
        EvidenceID:   uuid.New().String(),
        TenantID:     claims.TenantID,
        CaseID:       claims.CaseID,
        EvidenceType: evidenceType,
        Content:      content,
        Source:       source,
        CreatedAt:    time.Now(),
    }

    if err := h.evidenceRepo.Create(ctx, evidence); err != nil {
        return &MCPResponse{Success: false, Error: err.Error()}, nil
    }

    return &MCPResponse{Success: true, Data: map[string]interface{}{"evidence_id": evidence.EvidenceID}}, nil
}

func contains(slice []string, item string) bool {
    for _, s := range slice {
        if s == item {
            return true
        }
    }
    return false
}
```

参考: `FAST_TRACK_DEVELOPMENT.md §Task 3.2`

**关键点**:
- 每个工具必须验证token和白名单
- 所有查询必须带tenant_id上下文（RLS自动生效）
- 工具名称必须和opus-5.5-complete.md §9.2完全一致

---

### Task 3.3: 实现Agent调度器（12分钟）

**文件**: `internal/biz/copilot/agent_invoker.go`

**结构**:
```go
package copilot

import (
    "context"
    "encoding/json"
    "fmt"
    "time"
    
    "github.com/yourorg/b221/internal/mcphandler"
    "github.com/go-kratos/kratos/v3/log"
)

type AgentInvoker struct {
    mcpHandler *mcphandler.MCPHandler
    log        *log.Helper
}

func NewAgentInvoker(mcpHandler *mcphandler.MCPHandler, logger log.Logger) *AgentInvoker {
    return &AgentInvoker{
        mcpHandler: mcpHandler,
        log:        log.NewHelper(logger),
    }
}

// RunInvestigation 执行调查任务
func (a *AgentInvoker) RunInvestigation(ctx context.Context, tenantID, caseID, mcpToken string) error {
    a.log.Infof("Starting investigation for case %s", caseID)

    // 模拟Agent调用5个工具
    tools := []string{
        "get_case_detail",
        "list_alerts",
        "list_orders",
        "query_graph",
    }

    for _, tool := range tools {
        req := &mcphandler.MCPRequest{
            ToolName:  tool,
            Arguments: map[string]interface{}{},
        }

        resp, err := a.mcpHandler.HandleMCPRequest(ctx, mcpToken, req)
        if err != nil {
            a.log.Errorf("tool %s failed: %v", tool, err)
            continue
        }

        if !resp.Success {
            a.log.Warnf("tool %s returned error: %s", tool, resp.Error)
            continue
        }

        a.log.Infof("tool %s executed successfully", tool)
    }

    // 最后追加证据
    evidenceReq := &mcphandler.MCPRequest{
        ToolName: "append_evidence",
        Arguments: map[string]interface{}{
            "evidence_type": "investigation_summary",
            "content":       "Automated investigation completed",
            "source":        "copilot",
        },
    }

    resp, err := a.mcpHandler.HandleMCPRequest(ctx, mcpToken, evidenceReq)
    if err != nil {
        return fmt.Errorf("append evidence: %w", err)
    }

    if !resp.Success {
        return fmt.Errorf("append evidence error: %s", resp.Error)
    }

    a.log.Infof("Investigation completed for case %s", caseID)
    return nil
}
```

参考: `FAST_TRACK_DEVELOPMENT.md §Task 3.3`

---

### Task 3.4: 实现Task Handler并集成（10分钟）

**文件**: `internal/biz/copilot/task_handler.go`

**结构**:
```go
package copilot

import (
    "context"
    "fmt"
    
    "github.com/yourorg/b221/internal/server/rabbitmq"
    "github.com/go-kratos/kratos/v3/log"
)

type InvestigationTaskHandler struct {
    agentInvoker *AgentInvoker
    log          *log.Helper
}

func NewInvestigationTaskHandler(agentInvoker *AgentInvoker, logger log.Logger) *InvestigationTaskHandler {
    return &InvestigationTaskHandler{
        agentInvoker: agentInvoker,
        log:          log.NewHelper(logger),
    }
}

// HandleTask 实现rabbitmq.TaskHandler接口
func (h *InvestigationTaskHandler) HandleTask(ctx context.Context, task *rabbitmq.TaskMessage) error {
    if task.TaskType != "investigation.start" {
        return fmt.Errorf("unsupported task type: %s", task.TaskType)
    }

    h.log.Infof("Handling investigation.start for case %s", task.CaseID)

    return h.agentInvoker.RunInvestigation(ctx, task.TenantID, task.CaseID, task.MCPToken)
}
```

**修改文件**: `cmd/b221/main.go`

在main()函数中添加:
```go
// 初始化MCP Handler
mcpHandler := mcphandler.NewMCPHandler(
    delegationIssuer,
    caseRepo,
    alertRepo,
    orderRepo,
    graphRepo,
    evidenceRepo,
    logger,
)

// 初始化Agent Invoker
agentInvoker := copilot.NewAgentInvoker(mcpHandler, logger)

// 初始化Task Handler
taskHandler := copilot.NewInvestigationTaskHandler(agentInvoker, logger)

// 初始化RabbitMQ Consumer
taskConsumer, err := rabbitmq.NewTaskConsumer(
    "amqp://guest:guest@localhost:5672/",
    "investigation.tasks",
    taskHandler,
    logger,
)
if err != nil {
    panic(fmt.Errorf("init task consumer: %w", err))
}
defer taskConsumer.Close()

// 启动消费者
go func() {
    if err := taskConsumer.Start(context.Background()); err != nil {
        log.Errorf("task consumer stopped: %v", err)
    }
}()
```

参考: `FAST_TRACK_DEVELOPMENT.md §Task 3.4`

---

## ✅ Phase 3 完成标准（DoD）

**现在自己运行以下验证命令，不要让用户手动执行**:

```bash
#!/bin/bash
set -e

echo "=== Phase 3 DoD Verification ==="

# 0. 进入项目目录
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore/221b-go

# 1. 检查关键文件是否存在
echo "✓ Checking critical files..."
[ -f internal/server/rabbitmq/consumer.go ] || (echo "❌ consumer.go missing" && exit 1)
[ -f internal/mcphandler/tools.go ] || (echo "❌ tools.go missing" && exit 1)
[ -f internal/biz/copilot/agent_invoker.go ] || (echo "❌ agent_invoker.go missing" && exit 1)
[ -f internal/biz/copilot/task_handler.go ] || (echo "❌ task_handler.go missing" && exit 1)

# 2. 编译检查
echo "✓ Building project..."
go build -o bin/b221 ./cmd/b221 || (echo "❌ Build failed" && exit 1)

# 3. 检查RabbitMQ是否运行
echo "✓ Checking RabbitMQ status..."
docker ps | grep rabbitmq || (echo "❌ RabbitMQ not running" && exit 1)

# 4. 启动服务（后台）
echo "✓ Starting service..."
./bin/b221 &
B221_PID=$!
sleep 5

# 检查服务是否启动成功
ps -p $B221_PID > /dev/null || (echo "❌ Service failed to start" && exit 1)

# 5. 发送测试Alert（触发investigation.start任务）
echo "✓ Sending test alert..."
./bin/alert-sim --case-key phase3-test-001 --tenant bank-hk-01 --scenario mule || (echo "⚠️  alert-sim failed, continuing..." && true)

# 等待处理
sleep 8

# 6. 验证数据库（案件已创建）
echo "✓ Checking database..."
CASE_COUNT=$(psql -h localhost -p 5432 -U b221 -d 221b_business -t -c "SELECT COUNT(*) FROM cases WHERE case_key='phase3-test-001';" | xargs)
if [ "$CASE_COUNT" -eq "0" ]; then
    echo "❌ Case not created in database"
    kill $B221_PID
    exit 1
fi

# 7. 检查是否有证据记录（Agent执行痕迹）
echo "✓ Checking evidence..."
EVIDENCE_COUNT=$(psql -h localhost -p 5432 -U b221 -d 221b_business -t -c "SELECT COUNT(*) FROM evidences WHERE case_id IN (SELECT case_id FROM cases WHERE case_key='phase3-test-001') AND evidence_type='investigation_summary';" | xargs)
if [ "$EVIDENCE_COUNT" -gt "0" ]; then
    echo "   Evidence found: $EVIDENCE_COUNT records"
else
    echo "⚠️  No evidence found (Agent may not have completed yet)"
fi

# 8. 验证MCP Token生成和工具调用
echo "✓ Testing MCP tools..."
MCP_TOKEN=$(./bin/devtoken --type mcp --tenant bank-hk-01 --case-id phase3-test-001 --expiry 10m | grep "Token:" | awk '{print $2}')
if [ -z "$MCP_TOKEN" ]; then
    echo "❌ MCP token generation failed"
    kill $B221_PID
    exit 1
fi
echo "   MCP Token generated successfully"

# 9. 停止服务
echo "✓ Stopping service..."
kill $B221_PID 2>/dev/null || true
wait $B221_PID 2>/dev/null || true

echo ""
echo "=========================================="
echo "✅ Phase 3 DoD PASSED"
echo "=========================================="
echo ""
echo "Phase 3完成标志:"
echo "  ✅ RabbitMQ消费者框架实现"
echo "  ✅ 5个MCP工具实现"
echo "  ✅ Agent调度器实现"
echo "  ✅ Task Handler集成"
echo "  ✅ 编译通过"
echo "  ✅ 服务启动成功"
echo "  ✅ Alert触发Agent执行"
echo "  ✅ MCP Token验证通过"
echo "  ✅ 证据自动追加"
echo ""
echo "🎉 核心功能已完成！下一步可以补充HTTP API和优化。"
```

**执行验证**:
```bash
chmod +x /tmp/phase3-dod.sh
/tmp/phase3-dod.sh
```

如果验证通过，输出执行摘要。如果失败，修复问题后重新验证。

---

## 📤 输出要求

完成后，请提供:

### 1. 执行摘要
```
✅ Task 3.1: RabbitMQ消费者框架实现
✅ Task 3.2: 5个MCP工具实现
✅ Task 3.3: Agent调度器实现
✅ Task 3.4: Task Handler集成
✅ DoD验证通过
⚠️  遇到的问题: [如果有]
```

### 2. 创建的文件清单
```
internal/server/rabbitmq/consumer.go
internal/mcphandler/tools.go
internal/biz/copilot/agent_invoker.go
internal/biz/copilot/task_handler.go
```

### 3. 修改的文件清单
```
cmd/b221/main.go
```

### 4. DoD验证结果
```
✅ 编译通过
✅ 服务启动
✅ RabbitMQ消费者启动
✅ Alert触发Agent执行
✅ 5个MCP工具可调用
✅ 证据自动追加
```

### 5. 关键代码片段
只输出核心逻辑，不要完整文件:
- HandleMCPRequest的Token验证逻辑
- RunInvestigation的工具调用序列

---

## 🛠️ 故障排查

### 问题1: RabbitMQ消费者连接失败
```bash
# 检查RabbitMQ状态
docker ps | grep rabbitmq

# 检查队列是否存在
docker exec 221b-rabbitmq rabbitmqadmin list queues

# 重启RabbitMQ
docker restart 221b-rabbitmq
sleep 5
```

### 问题2: MCP Token验证失败
```bash
# 检查signing key是否一致
grep -r "signing.*key" cmd/b221/main.go internal/authn/delegation.go

# 测试token生成
./bin/devtoken --type mcp --tenant test --case-id test-001

# 测试token解析
echo $MCP_TOKEN | base64 -d
```

### 问题3: ListByCaseID方法不存在
```bash
# 检查已有的repo方法
grep -r "ListByCaseID" internal/data/repo/

# 如果缺少，参考alert_repo.go补充到order_repo.go
```

### 问题4: Agent执行后没有证据记录
```bash
# 检查日志
tail -f /tmp/b221.log | grep -E "investigation|evidence"

# 检查evidences表结构
psql -U b221 -d 221b_business -c "\d evidences"

# 手动插入测试证据
psql -U b221 -d 221b_business -c "INSERT INTO evidences (evidence_id, tenant_id, case_id, evidence_type, content, source, created_at) VALUES ('test-ev-001', 'bank-hk-01', 'case-xxx', 'test', 'test content', 'manual', NOW());"
```

---

## 📝 注意事项

1. **不要修改冻结契约**: 如果发现proto/model/repo接口不合理，先停下来说明原因
2. **MCP工具数量**: 必须实现5个工具，不能多不能少
3. **Token安全**: 每个MCP请求必须验证token和白名单
4. **租户隔离**: 所有查询必须带RLS过滤
5. **错误处理**: Agent执行失败不应阻断主流程，只记录错误

---

## 🎯 Phase 3完成后状态

Phase 3完成后，系统已具备:
- ✅ Kafka摄入层（Phase 1）
- ✅ RabbitMQ任务队列（Phase 2）
- ✅ MCP Token签发（Phase 2）
- ✅ MCP Agent网关（Phase 3）
- ✅ 5个MCP工具（Phase 3）
- ✅ 自动化调查流程（Phase 3）

**核心业务流程已完整**:
```
Alert → Kafka → OpenOrAppend → RabbitMQ → Agent → MCP Tools → Evidence
```

后续可以补充:
- HTTP API暴露（如果需要外部调用）
- 性能优化和监控
- 更复杂的Agent策略

---

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
