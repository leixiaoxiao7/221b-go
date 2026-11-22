# 221b-Go 实施指南
## 基于 KRATOS_ARCHITECTURE_DESIGN_V3.md 的详细实现说明

> **前置文档**: 请先阅读 `KRATOS_ARCHITECTURE_DESIGN_V3.md`  
> **本文档定位**: 提供具体实现细节、代码模板、Sonnet-5.5开发指引

---

## 📋 目录

1. [快速开始](#1-快速开始)
2. [关键模块实现模板](#2-关键模块实现模板)
3. [时序伪代码](#3-时序伪代码)
4. [配置开关设计](#4-配置开关设计)
5. [单元测试设计要点](#5-单元测试设计要点)
6. [Sonnet-5.5开发路径](#6-sonnet-55开发路径)

---

## 1. 快速开始

### 1.1 环境准备

```bash
# 1. 克隆Kratos模板
git clone https://github.com/go-kratos/kratos-layout.git 221b-go
cd 221b-go

# 2. 清理模板示例
rm -rf internal/biz/greeter.go
rm -rf internal/service/greeter.go
rm -rf internal/data/greeter.go
rm -rf api/helloworld/

# 3. 初始化依赖
go mod init github.com/yourname/b221
go get github.com/go-kratos/kratos/v3@latest
go get github.com/twmb/franz-go@v1.22.3
go get github.com/rabbitmq/amqp091-go@latest
go get github.com/modelcontextprotocol/go-sdk@v1.7.0
go get github.com/golang-jwt/jwt/v5@latest
go get github.com/google/uuid@latest
go get github.com/lib/pq@latest  # PostgreSQL driver
```

### 1.2 项目初始化脚本

```bash
#!/bin/bash
# scripts/init-project.sh

echo "初始化221b-go项目..."

# 创建目录结构
mkdir -p api/b221/v1
mkdir -p cmd/{b221,devtoken,alert-sim,agent-sim}
mkdir -p internal/{conf,pkg/{principal,authn,authz,clock,idgen,errdefs},server/{agentgate,kafkaconsumer,rabbitworker},service,biz/{model,errs,adler,observation,radix,copilot,authz,txmanager},data/{repo,kafka,rabbitmq,redis,adapter,postgres}}
mkdir -p configs
mkdir -p deploy/db
mkdir -p testdata/fixtures
mkdir -p scripts
mkdir -p docs

echo "目录结构创建完成"

# 复制proto定义
cp ../opus-5.5-complete.md ./docs/

echo "项目初始化完成！"
```

---

## 2. 关键模块实现模板

### 2.1 Principal上下文模型

**文件**: `internal/pkg/principal/principal.go`

```go
package principal

import (
    "context"
    "errors"
)

// Principal 表示请求的主体身份
type Principal struct {
    // 主体标识
    Sub string `json:"sub"` // 用户名或系统标识
    
    // 代理标识 (MCP委托token专用)
    Act string `json:"act,omitempty"` // "agent-sim" 表示AI代理
    
    // 受众
    Aud string `json:"aud,omitempty"` // "b221-agent" for MCP
    
    // 租户ID
    TenantID string `json:"tenant_id"`
    
    // 角色列表
    Roles []string `json:"roles,omitempty"`
    
    // 绑定的案件ID (MCP委托token专用)
    CaseID string `json:"case_id,omitempty"`
}

// IsAgent 判断是否为AI Agent
func (p *Principal) IsAgent() bool {
    return p.Act == "agent-sim"
}

// HasRole 检查是否拥有某角色
func (p *Principal) HasRole(role string) bool {
    for _, r := range p.Roles {
        if r == role {
            return true
        }
    }
    return false
}

// Context相关
type principalKey struct{}

// IntoContext 将Principal注入context
func (p *Principal) IntoContext(ctx context.Context) context.Context {
    return context.WithValue(ctx, principalKey{}, p)
}

// FromContext 从context提取Principal
func FromContext(ctx context.Context) (*Principal, error) {
    p, ok := ctx.Value(principalKey{}).(*Principal)
    if !ok {
        return nil, errors.New("principal not found in context")
    }
    return p, nil
}

// MustFromContext 从context提取Principal，不存在则panic
func MustFromContext(ctx context.Context) *Principal {
    p, err := FromContext(ctx)
    if err != nil {
        panic(err)
    }
    return p
}
```

### 2.2 JWT认证Filter

**文件**: `internal/pkg/authn/http_filter.go`

```go
package authn

import (
    "context"
    "net/http"
    "strings"
    
    "github.com/go-kratos/kratos/v3/middleware"
    "github.com/go-kratos/kratos/v3/transport"
    kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
    "github.com/yourname/b221/internal/pkg/principal"
)

type HTTPFilter struct {
    parser *JWTParser
}

func NewHTTPFilter(parser *JWTParser) *HTTPFilter {
    return &HTTPFilter{parser: parser}
}

// Filter 返回Kratos HTTP中间件
func (f *HTTPFilter) Filter() middleware.Middleware {
    return func(handler middleware.Handler) middleware.Handler {
        return func(ctx context.Context, req interface{}) (interface{}, error) {
            // 从transport获取HTTP请求
            tr, ok := transport.FromServerContext(ctx)
            if !ok {
                return nil, errors.New("transport not found")
            }
            
            httpTr, ok := tr.(*kratoshttp.Transport)
            if !ok {
                return nil, errors.New("not http transport")
            }
            
            // 提取Authorization header
            authHeader := httpTr.Request().Header.Get("Authorization")
            if authHeader == "" {
                return nil, errors.New("missing authorization header")
            }
            
            // 解析Bearer token
            tokenString := strings.TrimPrefix(authHeader, "Bearer ")
            if tokenString == authHeader {
                return nil, errors.New("invalid authorization format")
            }
            
            // 解析JWT
            principal, err := f.parser.ParseJWT(tokenString)
            if err != nil {
                return nil, err
            }
            
            // 注入context
            ctx = principal.IntoContext(ctx)
            
            return handler(ctx, req)
        }
    }
}
```

### 2.3 Kafka消费者完整实现

**文件**: `internal/server/kafkaconsumer/consumer.go`

```go
package kafkaconsumer

import (
    "context"
    "encoding/json"
    "fmt"
    "time"
    
    "github.com/twmb/franz-go/pkg/kgo"
    "github.com/go-kratos/kratos/v3/log"
    
    v1 "github.com/yourname/b221/api/b221/v1"
    "github.com/yourname/b221/internal/biz/adler"
    "github.com/yourname/b221/internal/data/redis"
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
    adler *adler.AdlerUsecase,
    idempotent *redis.IdempotentChecker,
    logger log.Logger,
) (*AlertConsumer, error) {
    
    // 配置franz-go客户端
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
        adler:      adler,
        idempotent: idempotent,
        dlq:        dlq,
        log:        log.NewHelper(logger),
    }, nil
}

// Start 启动消费循环
func (c *AlertConsumer) Start(ctx context.Context) error {
    c.log.Info("Starting Kafka alert consumer")
    
    for {
        select {
        case <-ctx.Done():
            c.log.Info("Stopping Kafka consumer")
            c.client.Close()
            return ctx.Err()
        default:
            fetches := c.client.PollFetches(ctx)
            
            // 处理错误
            if errs := fetches.Errors(); len(errs) > 0 {
                for _, err := range errs {
                    c.log.Errorf("Kafka fetch error: %v", err.Err)
                }
                continue
            }
            
            // 处理消息
            fetches.EachPartition(func(p kgo.FetchTopicPartition) {
                for _, record := range p.Records {
                    if err := c.handleRecord(ctx, record); err != nil {
                        c.log.Errorf("Failed to handle record: %v", err)
                        // 发送到DLQ
                        c.dlq.Send(ctx, record, err)
                    } else {
                        // 成功才commit
                        if err := c.client.CommitRecords(ctx, record); err != nil {
                            c.log.Errorf("Failed to commit offset: %v", err)
                        }
                    }
                }
            })
        }
    }
}

// handleRecord 处理单条消息
func (c *AlertConsumer) handleRecord(ctx context.Context, record *kgo.Record) error {
    start := time.Now()
    
    // 1. 解析Alert
    var alert v1.Alert
    if err := json.Unmarshal(record.Value, &alert); err != nil {
        c.log.Errorf("Failed to unmarshal alert: %v", err)
        return fmt.Errorf("parse_error: %w", err) // 解析失败→DLQ
    }
    
    c.log.Infof("Processing alert: %s", alert.AlertId)
    
    // 2. 幂等检查
    if c.idempotent.IsProcessed(ctx, alert.AlertId) {
        c.log.Infof("Alert %s already processed, skipping", alert.AlertId)
        return nil // 跳过重复
    }
    
    // 3. 调用biz层OpenOrAppend
    _, err := c.adler.OpenOrAppend(ctx, &alert)
    if err != nil {
        c.log.Errorf("OpenOrAppend failed: %v", err)
        return err // 业务错误，可能重试
    }
    
    // 4. 标记已处理
    if err := c.idempotent.MarkProcessed(ctx, alert.AlertId, 7*24*time.Hour); err != nil {
        c.log.Warnf("Failed to mark processed: %v", err)
        // 不阻塞主流程
    }
    
    c.log.Infof("Alert %s processed successfully in %v", alert.AlertId, time.Since(start))
    return nil
}

// Close 关闭消费者
func (c *AlertConsumer) Close() {
    c.client.Close()
}
```

**DLQ实现**: `internal/server/kafkaconsumer/dlq.go`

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
    OriginalKey       string    `json:"original_key"`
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
        OriginalKey:       string(record.Key),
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

### 2.4 RabbitMQ Producer

**文件**: `internal/data/rabbitmq/producer.go`

```go
package rabbitmq

import (
    "context"
    "encoding/json"
    "fmt"
    
    amqp "github.com/rabbitmq/amqp091-go"
    "github.com/go-kratos/kratos/v3/log"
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

func NewProducer(url string, exchange string, logger log.Logger) (*Producer, error) {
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
        exchange,
        "direct",
        true,  // durable
        false, // auto-deleted
        false, // internal
        false, // no-wait
        nil,   // arguments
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

// PublishInvestigationStart 投递启动调查任务
func (p *Producer) PublishInvestigationStart(ctx context.Context, task *InvestigationTask) error {
    body, err := json.Marshal(task)
    if err != nil {
        return err
    }
    
    return p.channel.PublishWithContext(
        ctx,
        p.exchange,             // exchange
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

### 2.5 MCP Agent网关核心

**文件**: `internal/server/agentgate/server.go`

```go
package agentgate

import (
    "context"
    "net/http"
    
    mcp "github.com/modelcontextprotocol/go-sdk"
    "github.com/go-kratos/kratos/v3/log"
    
    "github.com/yourname/b221/internal/biz/copilot"
    "github.com/yourname/b221/internal/biz/observation"
    "github.com/yourname/b221/internal/pkg/authn"
)

type Gateway struct {
    server      *mcp.Server
    addr        string
    tokenParser *authn.MCPTokenParser
    copilot     *copilot.CopilotUsecase
    observation *observation.ObservationUsecase
    log         *log.Helper
}

func NewGateway(
    addr string,
    tokenParser *authn.MCPTokenParser,
    copilot *copilot.CopilotUsecase,
    observation *observation.ObservationUsecase,
    logger log.Logger,
) *Gateway {
    
    g := &Gateway{
        addr:        addr,
        tokenParser: tokenParser,
        copilot:     copilot,
        observation: observation,
        log:         log.NewHelper(logger),
    }
    
    // 创建MCP Server
    g.server = mcp.NewServer(&mcp.ServerOptions{
        Stateless: true,
        ToolHandlers: []mcp.ToolHandler{
            g.registerGetCaseBrief(),
            g.registerExpandNeighborhood(),
            g.registerTraceFunds(),
            g.registerRadixSearch(),
            g.registerProposeFinding(),
        },
    })
    
    return g
}

// Start 启动MCP网关
func (g *Gateway) Start(ctx context.Context) error {
    g.log.Infof("Starting MCP Agent Gateway on %s", g.addr)
    
    mux := http.NewServeMux()
    
    // MCP endpoint
    mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
        // 1. 解析MCP委托token
        authHeader := r.Header.Get("Authorization")
        if authHeader == "" {
            http.Error(w, "Missing Authorization", http.StatusUnauthorized)
            return
        }
        
        tokenString := strings.TrimPrefix(authHeader, "Bearer ")
        principal, err := g.tokenParser.ParseMCPToken(tokenString)
        if err != nil {
            g.log.Errorf("Invalid MCP token: %v", err)
            http.Error(w, "Invalid token", http.StatusUnauthorized)
            return
        }
        
        // 2. 检查是否为Agent token
        if !principal.IsAgent() {
            http.Error(w, "Not an agent token", http.StatusForbidden)
            return
        }
        
        // 3. 注入Principal到context
        ctx := principal.IntoContext(r.Context())
        
        // 4. MCP Server处理
        g.server.ServeHTTP(w, r.WithContext(ctx))
    })
    
    // Health check
    mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(http.StatusOK)
        w.Write([]byte("OK"))
    })
    
    server := &http.Server{
        Addr:    g.addr,
        Handler: mux,
    }
    
    // Graceful shutdown
    go func() {
        <-ctx.Done()
        g.log.Info("Shutting down MCP gateway")
        server.Shutdown(context.Background())
    }()
    
    return server.ListenAndServe()
}
```

**工具注册**: `internal/server/agentgate/tools.go`

```go
package agentgate

import (
    mcp "github.com/modelcontextprotocol/go-sdk"
    "github.com/yourname/b221/internal/pkg/principal"
)

// registerGetCaseBrief 注册get_case_brief工具
func (g *Gateway) registerGetCaseBrief() mcp.ToolHandler {
    return mcp.ToolHandler{
        Tool: mcp.Tool{
            Name:        "get_case_brief",
            Description: "Get case brief information",
            InputSchema: map[string]interface{}{
                "type": "object",
                "properties": map[string]interface{}{
                    "case_id": map[string]interface{}{
                        "type":        "string",
                        "description": "Case ID",
                    },
                },
                "required": []string{"case_id"},
            },
        },
        Handler: func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
            // 🔥 case_id从token强制提取，不信任入参
            p := principal.MustFromContext(ctx)
            caseID := p.CaseID
            
            g.log.Infof("Agent calling get_case_brief: case=%s, sub=%s", caseID, p.Sub)
            
            // 调用biz层
            result, err := g.copilot.GetCaseBrief(ctx, caseID)
            if err != nil {
                return nil, err
            }
            
            return result, nil
        },
    }
}

// registerProposeFinding 注册propose_finding工具
func (g *Gateway) registerProposeFinding() mcp.ToolHandler {
    return mcp.ToolHandler{
        Tool: mcp.Tool{
            Name:        "propose_finding",
            Description: "Propose a finding with evidence gate validation",
            InputSchema: map[string]interface{}{
                "type": "object",
                "properties": map[string]interface{}{
                    "claim": map[string]interface{}{
                        "type":        "string",
                        "description": "Finding claim",
                    },
                    "reasoning": map[string]interface{}{
                        "type":        "string",
                        "description": "Reasoning with evidence references",
                    },
                },
                "required": []string{"claim", "reasoning"},
            },
        },
        Handler: func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
            p := principal.MustFromContext(ctx)
            caseID := p.CaseID
            
            claim := args["claim"].(string)
            reasoning := args["reasoning"].(string)
            
            g.log.Infof("Agent proposing finding: case=%s, claim=%s", caseID, claim)
            
            // 调用biz层证据闸门
            result, err := g.copilot.ProposeFinding(ctx, caseID, claim, reasoning)
            if err != nil {
                return nil, err
            }
            
            return result, nil
        },
    }
}
```

---

## 3. 时序伪代码

### 3.1 Kafka消费链路

```
┌─────────────────────────────────────────────────────────────────┐
│ 时序: Kafka告警摄入 → 立案 → RabbitMQ任务投递                      │
└─────────────────────────────────────────────────────────────────┘

FUNCTION kafka_consume_loop():
    WHILE true:
        fetches = kafka_client.poll_fetches(ctx)
        
        FOR EACH record IN fetches:
            TRY:
                // 1. 解析Alert
                alert = json.unmarshal(record.value)
                
                // 2. Redis幂等检查
                IF redis.is_processed(alert.alert_id):
                    CONTINUE  // 跳过重复
                
                // 3. 调用biz层
                BEGIN_TRANSACTION:
                    // 3.1 写入alerts表
                    pg.insert("alerts", alert)
                    
                    // 3.2 立案/并案
                    case = pg.select("cases WHERE case_key = ?", alert.case_key)
                    IF case IS NULL:
                        case = create_new_case(alert)
                        pg.insert("cases", case)
                    ELSE:
                        pg.update("cases", case)
                    
                    // 3.3 解析交易
                    FOR EACH txn IN alert.transactions:
                        order = convert_txn_to_order(txn, case.case_id)
                        pg.upsert("orders", order)
                    
                    // 3.4 投影生成图
                    nodes, edges = projector.project_alert(alert)
                    pg.insert("graph_nodes", nodes)
                    pg.insert("graph_edges", edges)
                    
                    // 3.5 写审计事件
                    audit = create_audit_event("system", "alert_ingested", case.case_id)
                    pg.insert("audit_events", audit)
                    
                COMMIT_TRANSACTION
                
                // 4. 事务成功后投递RabbitMQ任务
                IF case.state == "pending":
                    task = {
                        "case_id": case.case_id,
                        "tenant_id": case.tenant_id
                    }
                    rabbitmq.publish("investigation.start", task)
                
                // 5. 标记Redis已处理
                redis.mark_processed(alert.alert_id, ttl=7d)
                
                // 6. Commit Kafka offset
                kafka_client.commit_offset(record)
                
            CATCH parse_error:
                // 解析失败→DLQ
                dlq.send(record, error)
                kafka_client.commit_offset(record)
                
            CATCH business_error:
                // 业务错误→重试3次→DLQ
                retry_count = get_retry_count(record)
                IF retry_count < 3:
                    // 不commit，重新消费
                    CONTINUE
                ELSE:
                    dlq.send(record, error)
                    kafka_client.commit_offset(record)
```

### 3.2 RabbitMQ任务链路

```
┌─────────────────────────────────────────────────────────────────┐
│ 时序: RabbitMQ任务消费 → 启动调查 → 回调Agent                     │
└─────────────────────────────────────────────────────────────────┘

FUNCTION rabbitmq_worker_loop():
    WHILE true:
        message = rabbitmq.consume("investigation.start")
        
        TRY:
            // 1. 解析任务
            task = json.unmarshal(message.body)
            case_id = task.case_id
            
            // 2. 查询案件状态
            case = pg.select("cases WHERE case_id = ?", case_id)
            IF case.state != "pending":
                // 状态不对，跳过
                message.ack()
                CONTINUE
            
            // 3. 更新状态为running
            pg.update("cases SET state = 'running' WHERE case_id = ?", case_id)
            
            // 4. 生成MCP委托token
            principal = {
                "sub": "system",
                "act": "agent-sim",
                "aud": "b221-agent",
                "tenant_id": case.tenant_id,
                "case_id": case_id,
                "exp": now() + 10min
            }
            delegate_token = jwt.sign(principal, secret)
            
            // 5. 回调Python Agent服务
            callback_req = {
                "case_id": case_id,
                "mcp_gateway_url": "http://go-service:8100/mcp",
                "delegate_token": delegate_token
            }
            http.post("http://agent-service:7000/start", callback_req)
            
            // 6. 成功
            message.ack()
            
        CATCH error:
            // 重试逻辑
            retry_count = get_retry_count(message.headers)
            IF retry_count < 3:
                message.nack(requeue=true)  // 重新入队
            ELSE:
                message.nack(requeue=false) // 进死信队列
```

### 3.3 MCP Agent调用链路

```
┌─────────────────────────────────────────────────────────────────┐
│ 时序: Agent MCP调用 → 工具白名单校验 → Biz层执行 → 审计记录       │
└─────────────────────────────────────────────────────────────────┘

FUNCTION mcp_gateway_handle_request(http_request):
    // 1. 解析Authorization header
    auth_header = http_request.headers["Authorization"]
    token_string = extract_bearer_token(auth_header)
    
    // 2. 解析MCP委托token
    principal = jwt.parse(token_string, secret)
    
    // 3. 校验token类型
    IF principal.act != "agent-sim":
        RETURN http_error(403, "Not an agent token")
    
    // 4. 解析MCP JSON-RPC请求
    mcp_request = json.unmarshal(http_request.body)
    tool_name = mcp_request.params.name
    tool_args = mcp_request.params.arguments
    
    // 5. 工具白名单校验
    IF tool_name NOT IN ["get_case_brief", "expand_neighborhood", 
                          "trace_funds", "radix_search", "propose_finding"]:
        RETURN mcp_error("Tool not allowed")
    
    // 6. 🔥 case_id从token强制提取
    case_id = principal.case_id  // 不信任tool_args传入的case_id
    
    // 7. 注入Principal到context
    ctx = context_with_principal(principal)
    
    // 8. 调用对应biz层方法
    SWITCH tool_name:
        CASE "get_case_brief":
            result = copilot_usecase.get_case_brief(ctx, case_id)
            
        CASE "expand_neighborhood":
            node_id = tool_args["node_id"]
            result = observation_usecase.expand_neighborhood(ctx, case_id, node_id)
            
        CASE "propose_finding":
            claim = tool_args["claim"]
            reasoning = tool_args["reasoning"]
            
            // 证据闸门校验
            result = copilot_usecase.propose_finding(ctx, case_id, claim, reasoning)
            
            // 内部逻辑:
            // - 检查reasoning是否引用有效evidence_id
            // - 校验金额数字是否匹配orders表
            // - 通过后写入case.risk_suggestion
            // - 写入audit_events (operator_kind=agent)
    
    // 9. 返回MCP响应
    mcp_response = {
        "jsonrpc": "2.0",
        "id": mcp_request.id,
        "result": {
            "content": [{"type": "text", "text": json.dumps(result)}]
        }
    }
    
    RETURN http_response(200, mcp_response)
```

---

## 4. 配置开关设计

### 4.1 cmd/b221/flags.go

```go
package main

import (
    "flag"
)

type Flags struct {
    // 配置文件
    ConfigPath string
    
    // 功能开关
    EnableKafka     bool
    EnableRabbitMQ  bool
    EnableAgentGate bool
    
    // 调试选项
    Debug bool
}

func ParseFlags() *Flags {
    flags := &Flags{}
    
    flag.StringVar(&flags.ConfigPath, "conf", "configs/config.yaml", "config file path")
    flag.BoolVar(&flags.EnableKafka, "enable-kafka", true, "enable Kafka consumer")
    flag.BoolVar(&flags.EnableRabbitMQ, "enable-rabbitmq", true, "enable RabbitMQ worker")
    flag.BoolVar(&flags.EnableAgentGate, "enable-agentgate", true, "enable MCP Agent gateway")
    flag.BoolVar(&flags.Debug, "debug", false, "debug mode")
    
    flag.Parse()
    
    return flags
}
```

### 4.2 配置优先级

```
环境变量 > 命令行参数 > 配置文件 > 默认值

示例:
# 只启动HTTP/gRPC，不启动消息队列
./bin/b221 --enable-kafka=false --enable-rabbitmq=false --enable-agentgate=false

# 使用自定义配置文件
./bin/b221 --conf=/etc/b221/config.yaml

# Debug模式
./bin/b221 --debug
```

---

## 5. 单元测试设计要点

### 5.1 Kafka测试 (使用kfake)

```go
// internal/server/kafkaconsumer/consumer_test.go
package kafkaconsumer

import (
    "context"
    "testing"
    "time"
    
    "github.com/twmb/franz-go/pkg/kfake"
    "github.com/twmb/franz-go/pkg/kgo"
    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/mock"
    
    v1 "github.com/yourname/b221/api/b221/v1"
)

// Mock AdlerUsecase
type mockAdlerUsecase struct {
    mock.Mock
}

func (m *mockAdlerUsecase) OpenOrAppend(ctx context.Context, alert *v1.Alert) (*model.Case, error) {
    args := m.Called(ctx, alert)
    if args.Get(0) == nil {
        return nil, args.Error(1)
    }
    return args.Get(0).(*model.Case), args.Error(1)
}

func TestAlertConsumer_HandleAlert_Success(t *testing.T) {
    // 1. 启动fake Kafka cluster
    cluster, err := kfake.NewCluster(kfake.NumBrokers(1))
    assert.NoError(t, err)
    defer cluster.Close()
    
    // 2. 创建topic
    cluster.CreateTopic("alerts.v1", 3)
    
    // 3. Mock依赖
    mockAdler := new(mockAdlerUsecase)
    mockIdempotent := &mockIdempotentChecker{processed: make(map[string]bool)}
    
    // 4. 创建Consumer
    consumer, err := NewAlertConsumer(&Config{
        Brokers:       cluster.ListenAddrs(),
        Topic:         "alerts.v1",
        ConsumerGroup: "test-group",
    }, mockAdler, mockIdempotent, log.DefaultLogger)
    assert.NoError(t, err)
    defer consumer.Close()
    
    // 5. 准备测试数据
    alert := &v1.Alert{
        AlertId:  "al-test-001",
        TenantId: "bank-hk-01",
        CaseKey:  "mule-001",
        // ...
    }
    
    // 6. Mock期望调用
    mockAdler.On("OpenOrAppend", mock.Anything, alert).Return(&model.Case{
        CaseID: "case-test-001",
    }, nil)
    
    // 7. 发送消息到fake Kafka
    producer, _ := kgo.NewClient(kgo.SeedBrokers(cluster.ListenAddrs()...))
    alertJSON, _ := json.Marshal(alert)
    producer.ProduceSync(context.Background(), &kgo.Record{
        Topic: "alerts.v1",
        Key:   []byte("bank-hk-01:mule-001"),
        Value: alertJSON,
    })
    producer.Close()
    
    // 8. 启动Consumer处理
    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()
    
    go consumer.Start(ctx)
    
    // 9. 等待处理完成
    time.Sleep(2 * time.Second)
    
    // 10. 验证Mock调用
    mockAdler.AssertExpectations(t)
    assert.True(t, mockIdempotent.IsProcessed(context.Background(), "al-test-001"))
}
```

### 5.2 Biz层测试 (Mock Repository)

```go
// internal/biz/adler/open_or_append_test.go
package adler

import (
    "context"
    "testing"
    
    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/mock"
    
    "github.com/yourname/b221/internal/biz/model"
    v1 "github.com/yourname/b221/api/b221/v1"
)

// Mock CaseRepo
type mockCaseRepo struct {
    mock.Mock
}

func (m *mockCaseRepo) Create(ctx context.Context, c *model.Case) error {
    args := m.Called(ctx, c)
    return args.Error(0)
}

func (m *mockCaseRepo) FindByCaseKey(ctx context.Context, tenantID, caseKey string) (*model.Case, error) {
    args := m.Called(ctx, tenantID, caseKey)
    if args.Get(0) == nil {
        return nil, args.Error(1)
    }
    return args.Get(0).(*model.Case), args.Error(1)
}

func TestAdlerUsecase_OpenOrAppend_NewCase(t *testing.T) {
    // 1. Mock所有依赖
    mockCaseRepo := new(mockCaseRepo)
    mockAlertRepo := new(mockAlertRepo)
    mockOrderRepo := new(mockOrderRepo)
    mockGraphRepo := new(mockGraphRepo)
    mockAuditRepo := new(mockAuditRepo)
    mockTxManager := new(mockTxManager)
    mockRabbitProd := new(mockRabbitProducer)
    
    // 2. 创建Usecase
    uc := &AdlerUsecase{
        caseRepo:    mockCaseRepo,
        alertRepo:   mockAlertRepo,
        orderRepo:   mockOrderRepo,
        graphRepo:   mockGraphRepo,
        auditRepo:   mockAuditRepo,
        txManager:   mockTxManager,
        rabbitProd:  mockRabbitProd,
        idgen:       &fixedIDGen{}, // 固定ID生成器
        clock:       &fixedClock{},  // 固定时钟
    }
    
    // 3. 准备测试数据
    alert := &v1.Alert{
        AlertId:  "al-test-001",
        TenantId: "bank-hk-01",
        CaseKey:  "mule-001",
        Transactions: []*v1.Transaction{
            {TxnId: "txn-001", AmountMinor: 50000, Currency: "HKD"},
        },
    }
    
    // 4. Mock期望: case不存在→立案
    mockCaseRepo.On("FindByCaseKey", mock.Anything, "bank-hk-01", "mule-001").
        Return(nil, model.ErrCaseNotFound)
    
    mockCaseRepo.On("Create", mock.Anything, mock.MatchedBy(func(c *model.Case) bool {
        return c.TenantID == "bank-hk-01" && c.State == "pending"
    })).Return(nil)
    
    mockAlertRepo.On("Create", mock.Anything, alert).Return(nil)
    mockOrderRepo.On("Upsert", mock.Anything, mock.Anything).Return(nil)
    mockGraphRepo.On("CreateNodes", mock.Anything, mock.Anything).Return(nil)
    mockGraphRepo.On("CreateEdges", mock.Anything, mock.Anything).Return(nil)
    mockAuditRepo.On("Create", mock.Anything, mock.Anything).Return(nil)
    
    // Mock事务
    mockTxManager.On("InTx", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
        fn := args.Get(1).(func(context.Context) error)
        fn(args.Get(0).(context.Context))
    }).Return(nil)
    
    // Mock RabbitMQ
    mockRabbitProd.On("PublishInvestigationStart", mock.Anything, mock.Anything).Return(nil)
    
    // 5. 执行
    ctx := context.Background()
    caseObj, err := uc.OpenOrAppend(ctx, alert)
    
    // 6. 验证
    assert.NoError(t, err)
    assert.NotNil(t, caseObj)
    assert.Equal(t, "bank-hk-01", caseObj.TenantID)
    assert.Equal(t, "pending", caseObj.State)
    
    // 验证所有Mock调用
    mockCaseRepo.AssertExpectations(t)
    mockRabbitProd.AssertExpectations(t)
}
```

### 5.3 测试覆盖率命令

```bash
# 运行全部测试
make test

# 只运行单元测试 (不需要docker)
go test -v -race -short ./...

# 生成覆盖率报告
go test -v -race -coverprofile=coverage.out ./...
go tool cover -html=coverage.out -o coverage.html

# 集成测试 (需要docker-compose up)
go test -v -race -run Integration ./...
```

---

## 6. Sonnet-5.5开发路径

### 6.1 分阶段开发提示词模板

#### 阶段1: 基础架构 (提示词)

```
你是221b-go项目的开发者。当前任务：搭建基础Kratos架构。

参考文档:
- docs/KRATOS_ARCHITECTURE_DESIGN_V3.md
- docs/IMPLEMENTATION_GUIDE.md
- opus-5.5-complete.md (冻结契约)

当前阶段: 阶段1 - 基础架构

要求:
1. 严格复用opus-5.5-complete.md的proto定义、model结构体、repo接口
2. 实现PostgreSQL Repository连接Business-DB
3. 实现JWT认证Filter和gRPC Interceptor
4. 实现Principal上下文模型
5. 单元测试覆盖率≥70%

技术栈:
- Go 1.26
- Kratos v3
- PostgreSQL driver: lib/pq
- JWT: golang-jwt/v5

输出:
1. 实现的代码文件列表
2. 单元测试通过截图
3. 遇到的问题和解决方案
```

#### 阶段2: Kafka摄入层 (提示词)

```
当前任务：实现Kafka消费者模块

参考:
- docs/KRATOS_ARCHITECTURE_DESIGN_V3.md §4.3 Kafka消费者模块
- docs/IMPLEMENTATION_GUIDE.md §2.3 完整实现

要求:
1. 使用franz-go v1.22.3实现消费者
2. 实现OpenOrAppend立案逻辑（完整事务）
3. Redis幂等去重
4. DLQ处理失败消息
5. 单元测试使用kfake，不启动docker

关键时序:
消费Alert → Redis去重 → PG事务(alerts+cases+orders+graph+audit) 
→ 事务成功 → RabbitMQ投递任务 → Commit offset

测试验证:
- 发送重复Alert，验证去重
- 模拟DB失败，验证回滚
- 验证DLQ正确投递

输出:
1. internal/server/kafkaconsumer/完整实现
2. internal/biz/adler/open_or_append.go完整实现
3. 单元测试通过(使用kfake)
```

#### 阶段3: MCP Agent网关 (提示词)

```
当前任务：实现MCP Agent网关

参考:
- docs/KRATOS_ARCHITECTURE_DESIGN_V3.md §4.5 MCP Agent网关核心
- docs/IMPLEMENTATION_GUIDE.md §2.5 完整实现

要求:
1. 使用github.com/modelcontextprotocol/go-sdk v1.7.0
2. 只接受MCP委托token (act=agent-sim)
3. 工具白名单: get_case_brief, expand_neighborhood, trace_funds, radix_search, propose_finding
4. 禁止SubmitReview
5. case_id从token.claim强制提取，不信任入参
6. 所有调用写audit_events (operator_kind=agent)

安全检查清单:
- [ ] token必须包含act=agent-sim
- [ ] case_id从token提取
- [ ] 工具白名单强制校验
- [ ] SubmitReview被拒绝
- [ ] audit_events全部记录

输出:
1. internal/server/agentgate/完整实现
2. 5个MCP工具Handler实现
3. 单元测试Mock MCP Client调用
```

### 6.2 逐模块验证清单

| 模块 | 验证命令 | 预期结果 |
|------|---------|---------|
| **PostgreSQL连接** | `psql -U b221 -d 221b_business -c "\dt"` | 显示14张表 |
| **JWT认证** | `./bin/devtoken --user alice` | 生成JWT |
| **Kafka消费** | `./bin/alert-sim --case-key mule-001` | 数据库出现新案件 |
| **RabbitMQ任务** | `curl -u guest:guest http://localhost:15672/api/queues/%2F/investigation.start` | 队列有消息 |
| **MCP网关** | `./bin/agent-sim --case-id case-demo-002` | Agent成功调用工具 |
| **SSE流** | `curl -N http://localhost:8000/v1/cases/{id}/watch` | 实时事件流 |

### 6.3 Sonnet-5.5上下文管理建议

**每次对话开始时提供**:
1. 当前阶段目标
2. 相关文档章节引用
3. 冻结契约提醒
4. 依赖版本锁定

**避免的反模式**:
- ❌ 一次性要求实现全部功能
- ❌ 跳过单元测试
- ❌ 修改冻结契约
- ❌ 使用错误的依赖版本

**推荐的迭代节奏**:
1. 实现一个模块
2. 编写单元测试
3. 验证通过
4. 提交代码
5. 进入下一个模块

---

## 7. 故障排查指南

### 7.1 Kafka连接失败

```bash
# 检查RedPanda是否启动
docker ps | grep redpanda

# 检查端口
lsof -i :9092

# 手动测试连接
docker exec 221b-redpanda rpk cluster info

# 查看topic列表
docker exec 221b-redpanda rpk topic list
```

### 7.2 RabbitMQ消息未消费

```bash
# 查看队列状态
curl -u guest:guest http://localhost:15672/api/queues/%2F/investigation.start

# 查看连接数
curl -u guest:guest http://localhost:15672/api/connections

# 手动发送测试消息
curl -u guest:guest -X POST http://localhost:15672/api/exchanges/%2F/investigation/publish \
  -H "Content-Type: application/json" \
  -d '{"routing_key":"investigation.start","payload":"{\"case_id\":\"test\"}"}'
```

### 7.3 PostgreSQL RLS不生效

```sql
-- 检查RLS是否启用
SELECT schemaname, tablename, rowsecurity 
FROM pg_tables 
WHERE schemaname = 'public';

-- 查看策略
SELECT * FROM pg_policies WHERE schemaname = 'public';

-- 测试租户隔离
SET app.tenant_id = 'bank-hk-01';
SELECT * FROM cases; -- 应该只返回bank-hk-01的案件
```

---

## 8. 交付检查清单

### 8.1 代码交付

- [ ] 所有模块实现完成
- [ ] 单元测试覆盖率≥70%
- [ ] 集成测试通过
- [ ] 代码格式化 (`make fmt`)
- [ ] Lint检查通过 (`make lint`)
- [ ] 文档更新 (README、CHANGELOG)

### 8.2 配置交付

- [ ] configs/config.yaml完整
- [ ] deploy/docker-compose.yaml可用
- [ ] deploy/db/business-schema.sql正确
- [ ] Makefile命令测试通过

### 8.3 部署验证

- [ ] `make demo`一键启动成功
- [ ] 所有容器健康 (`docker-compose ps`)
- [ ] 数据库初始化成功 (`scripts/verify-business-db.sh`)
- [ ] HTTP接口可访问 (`curl http://localhost:8000/health`)
- [ ] MCP网关可访问 (`curl http://localhost:8100/health`)

---

**文档维护**: Claude Opus 5.5  
**版本**: v1.0  
**日期**: 2026-11-22  
**配套文档**: KRATOS_ARCHITECTURE_DESIGN_V3.md

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
