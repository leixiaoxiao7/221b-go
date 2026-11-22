# MCP Agent 网关设计

> v3.0 架构中 Go 与 Python Agent 的安全隔离层

## 🎯 设计目标

**核心问题**: 如何让外部 Python AI Agent 安全地访问业务能力？

**解决方案**: 独立的 MCP 网关 (端口 8100)

```
Python Agent (外部服务)
    ↓ MCP over HTTP
    ↓ Authorization: Bearer {mcp_delegate_token}
MCP Gateway :8100
    ↓ 解析委托token
    ↓ 工具白名单校验
    ↓ case_id强制从token提取
Biz层执行
    ↓ 写audit_events (operator_kind=agent)
返回结果
```

## 🔐 安全机制

### 1. MCP委托Token (核心安全)

**生成时机**: Go 在 `StartInvestigation` 时签发

**Claim结构**:
```json
{
  "sub": "alice",          // 原始操作人
  "act": "agent-sim",      // 代理主体标识
  "aud": "b221-agent",     // 受众
  "tenant": "bank-hk-01",  // 租户ID
  "case_id": "case-demo-002", // 🔒 绑定单个案件
  "exp": 1732256000        // 短有效期 (10分钟)
}
```

**安全特性**:
- ✅ 绑定单个 case_id (Agent无法跨案件访问)
- ✅ 短有效期 (10分钟)
- ✅ act=agent-sim 标识 (区分用户token)

### 2. 工具白名单

**允许的5个工具**:
```
✅ get_case_brief       - 获取案件摘要
✅ expand_neighborhood  - 扩展图邻域
✅ trace_funds          - 资金追踪
✅ radix_search         - 外部情报搜索
✅ propose_finding      - 提交发现 (证据闸门)

❌ SubmitReview         - 禁止 (结案审批只能人工)
❌ OpenOrAppend         - 禁止 (立案只能Kafka)
```

### 3. case_id 强制提取

**关键安全点**: 不信任 Agent 传入的 case_id

```go
func (g *MCPGateway) handleGetCaseBrief(ctx context.Context, args map[string]interface{}) (interface{}, error) {
    // 🔥 从token强制提取case_id
    p := principal.FromContext(ctx)
    caseID := p.CaseID // 从委托token claim读取
    
    // ❌ 不要用: args["case_id"] (不可信)
    
    // 调用biz层
    return g.copilot.GetCaseBrief(ctx, caseID)
}
```

**为什么？**
- Agent传入的 case_id 可能被篡改
- 从 token claim 提取的 case_id 是签名保护的

## 🏗️ 实现结构

### 文件组织

```
internal/server/agentgate/
├── server.go       # MCP Server 创建，监听 :8100
├── handler.go      # HTTP handler，解析委托token
├── tools.go        # 5个MCP工具注册
└── auth.go         # 委托token校验逻辑
```

### server.go - MCP Server 创建

```go
package agentgate

import (
    mcp "github.com/modelcontextprotocol/go-sdk"
)

type Gateway struct {
    server      *mcp.Server
    addr        string
    tokenParser *authn.MCPTokenParser
    copilot     *copilot.CopilotUsecase
    observation *observation.ObservationUsecase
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
    }
    
    // 创建MCP Server
    g.server = mcp.NewServer(&mcp.ServerOptions{
        Stateless: true, // 🔥 必须设置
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

func (g *Gateway) Start(ctx context.Context) error {
    mux := http.NewServeMux()
    
    // MCP endpoint
    mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
        // 1. 解析委托token
        authHeader := r.Header.Get("Authorization")
        tokenString := strings.TrimPrefix(authHeader, "Bearer ")
        principal, err := g.tokenParser.ParseMCPToken(tokenString)
        if err != nil {
            http.Error(w, "Invalid token", http.StatusUnauthorized)
            return
        }
        
        // 2. 检查是否为Agent token
        if !principal.IsAgent() { // act == "agent-sim"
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
    
    return server.ListenAndServe()
}
```

### tools.go - 工具注册

```go
package agentgate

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
            // 🔥 case_id从token强制提取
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

## 🚪 证据闸门 (propose_finding)

**文件**: `internal/biz/copilot/gate.go`

**功能**: 校验 Agent 提交的发现是否合规

**校验规则**:
1. ✅ claim 必须引用有效的 evidence_id
2. ✅ 提到的金额必须与 orders 表匹配
3. ✅ 不能提交空claim
4. ✅ reasoning 必须包含证据引用

```go
func (uc *CopilotUsecase) ProposeFinding(
    ctx context.Context,
    caseID string,
    claim string,
    reasoning string,
) (*FindingResult, error) {
    // 1. 提取evidence_id引用 (ev-xxx)
    evidenceIDs := extractEvidenceRefs(reasoning)
    if len(evidenceIDs) == 0 {
        return nil, errors.New("reasoning must reference evidence")
    }
    
    // 2. 校验evidence_id是否有效
    for _, evID := range evidenceIDs {
        exists, err := uc.evidenceRepo.Exists(ctx, evID)
        if err != nil || !exists {
            return nil, fmt.Errorf("invalid evidence reference: %s", evID)
        }
    }
    
    // 3. 校验金额 (如果提到金额)
    if amounts := extractAmounts(reasoning); len(amounts) > 0 {
        for _, amt := range amounts {
            matched, err := uc.orderRepo.AmountExists(ctx, caseID, amt)
            if err != nil || !matched {
                return nil, fmt.Errorf("amount %d not found in orders", amt)
            }
        }
    }
    
    // 4. 通过闸门，写入案件草稿
    err := uc.caseRepo.UpdateRiskSuggestion(ctx, caseID, claim, reasoning)
    if err != nil {
        return nil, err
    }
    
    // 5. 写审计事件
    auditEvent := &model.AuditEvent{
        CaseID:       caseID,
        OperatorKind: "agent",
        Action:       "propose_finding",
        Result:       "success",
    }
    uc.auditRepo.Create(ctx, auditEvent)
    
    return &FindingResult{Status: "accepted"}, nil
}
```

## 🔄 完整调用链路

```
1. RabbitMQ Worker收到任务
   ↓
2. Go调用 copilot.StartInvestigation(caseID)
   ↓
3. Go生成MCP委托token (绑定case_id)
   ↓
4. Go HTTP回调Python Agent服务
   POST http://agent-service:7000/start
   Body: {case_id, mcp_gateway_url, delegate_token}
   ↓
5. Python Agent收到请求
   ↓
6. Python Agent连接MCP Gateway
   POST http://go-service:8100/mcp
   Authorization: Bearer {delegate_token}
   Body: MCP JSON-RPC request
   ↓
7. MCP Gateway解析token
   - 提取Principal (case_id从claim)
   - 工具白名单校验
   ↓
8. 调用Biz层
   - copilot.GetCaseBrief(ctx, case_id)
   - 写audit_events (operator_kind=agent)
   ↓
9. 返回MCP Response给Python Agent
   ↓
10. Python Agent继续调用其他工具...
```

## 🧪 测试策略

### 单元测试 (Mock MCP Client)

```go
func TestMCPGateway_GetCaseBrief(t *testing.T) {
    // Mock biz层
    mockCopilot := &mockCopilotUsecase{}
    
    // 创建Gateway
    gateway := NewGateway(":8100", tokenParser, mockCopilot, ...)
    
    // Mock MCP请求
    ctx := principal.Principal{
        Sub:      "alice",
        Act:      "agent-sim",
        CaseID:   "case-test-001",
        TenantID: "bank-hk-01",
    }.IntoContext(context.Background())
    
    // 调用handler
    result, err := gateway.handleGetCaseBrief(ctx, map[string]interface{}{
        "case_id": "case-test-001", // 会被忽略，用token的case_id
    })
    
    // 验证
    assert.NoError(t, err)
    mockCopilot.AssertExpectations(t)
}
```

### 集成测试 (agent-sim)

```bash
# 1. 启动Go服务
./bin/b221 --enable-agentgate

# 2. 运行Agent模拟器
./bin/agent-sim --case-id case-demo-002 --token {mcp_token}

# 3. 查看审计日志
psql -U b221 -d 221b_business -c \
  "SELECT * FROM audit_events WHERE operator_kind='agent';"
```

## 📖 参考文档

- **完整设计**: `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md §4.3`
- **代码模板**: `docs/IMPLEMENTATION_GUIDE.md §2.5`
- **时序伪代码**: `docs/IMPLEMENTATION_GUIDE.md §3.3`
- **MCP SDK文档**: https://github.com/modelcontextprotocol/go-sdk

---

**核心原则**: 安全边界在Go，Agent不直连PG，全部通过MCP

**更新日期**: 2026-11-22  
**架构版本**: v3.0

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>
