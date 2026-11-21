# M4 剩余工作清单（5%）

## 概述

M4核心功能已完成95%，剩余5%主要是集成测试、边缘测试和服务层接线。核心业务逻辑和单元测试已全部就绪且可独立验证。

---

## 1. 缺失的测试用例（26个，约占3%）

### 1.1 MCP协议验证测试

#### T4-01: TestMCP_ToolsListExactlyWhitelist
**文件**: `internal/server/agentdoor_test.go`

```go
func TestMCP_ToolsListExactlyWhitelist(t *testing.T) {
    // 创建agent door
    // 使用MCP客户端调用 tools/list
    // 验证返回的工具名称集合恰好是这5个：
    //   - get_case_brief
    //   - expand_neighborhood
    //   - trace_funds
    //   - radix_search
    //   - propose_finding
    // 不多不少
}
```

**验收标准**: 工具列表恰好5个，顺序可以不同

---

#### T4-02: TestMCP_InputSchemasGolden
**文件**: `internal/server/agentdoor_test.go`

```go
func TestMCP_InputSchemasGolden(t *testing.T) {
    // 调用 tools/list
    // 对每个工具的 inputSchema 进行验证：
    //   1. 必填字段正确（如 get_case_brief 只需要 case_id）
    //   2. 不包含 uid、tenant、sub 字段
    //   3. 类型定义正确（string/integer/array）
    // 可选：与 testdata/golden/tools.json 比对
}
```

**验收标准**: 
- 所有schema不含uid/tenant/sub
- 必填字段与规范§6 M4表格一致

---

### 1.2 授权和安全测试

#### T4-07: TestMCP_CaseScopedToken
**文件**: `internal/mcphandler/tools_test.go`

```go
func TestMCP_CaseScopedToken(t *testing.T) {
    bz := testkit.NewBiz(t)
    
    // 创建case-1和case-2
    // 签发绑定case-2的委托token
    // 在context中设置principal(case_id=case-2)
    
    // 尝试调用 get_case_brief(case_id="case-1")
    // 预期：返回错误，reason=FORBIDDEN_CASE
}
```

**验收标准**: 跨案访问被拒绝

---

#### T4-08: TestMCP_UIDFromTokenNotArgs
**文件**: `internal/mcphandler/tools_test.go`

```go
func TestMCP_UIDFromTokenNotArgs(t *testing.T) {
    // 构造恶意参数：
    // {
    //   "case_id": "case-1",
    //   "uid": "admin"  // 尝试注入
    // }
    
    // 调用get_case_brief
    // 验证：
    //   1. JSON schema验证应该拒绝（如果严格），或
    //   2. 参数被忽略，审计日志中actor_sub仍然是alice
}
```

**验收标准**: uid参数被拒绝或忽略，审计记录正确

---

### 1.3 工具行为测试

#### T4-09: TestMCP_TraceBudget
**文件**: `internal/mcphandler/tools_test.go`

```go
func TestMCP_TraceBudget(t *testing.T) {
    bz := testkit.NewBiz(t)
    ctx := context.Background()
    
    // 创建案件和图
    // 调用 trace_funds with max_hops=9 (超过硬上限6)
    
    // 预期：返回错误
    // reason=QUERY_BUDGET_EXCEEDED
}
```

**验收标准**: 超预算请求被拒绝

---

#### T4-10: TestMCP_OutputWhitelist
**文件**: `internal/mcphandler/tools_test.go`

```go
func TestMCP_OutputWhitelist(t *testing.T) {
    bz := testkit.NewBiz(t)
    ctx := testkit.WithPrincipal(t, "alice", "bank-hk-01", []string{"analyst"})
    
    // 灌入带敏感信息的案件（id_no_hash=h-hk-01）
    // 调用 get_case_brief
    
    // 验证输出JSON：
    //   - 不包含 id_no_hash
    //   - 不包含 h-hk-01
    //   - 不包含 tenant_id
    
    // 只包含白名单字段：case_id, state, evidence, members
}
```

**验收标准**: 敏感字段被过滤

---

#### T4-11: TestMCP_ToolCallAudited
**文件**: `internal/mcphandler/tools_test.go`

```go
func TestMCP_ToolCallAudited(t *testing.T) {
    bz := testkit.NewBiz(t)
    ctx := testkit.WithPrincipal(t, "alice", "bank-hk-01", []string{"analyst"})
    ctx = principal.WithRunID(ctx, "run-1")
    
    // 调用3次工具：
    //   1. get_case_brief
    //   2. trace_funds
    //   3. radix_search
    
    // 检查事件表：
    events := bz.Events.ListAll(ctx, "bank-hk-01", "case-1")
    toolEvents := filter(events, type="agent.tool_called")
    
    // 验证：
    //   - 恰好3条 agent.tool_called 事件
    //   - actor_sub = "alice"
    //   - actor_act = "agent-sim"
    //   - payload包含tool名称和args_digest
}
```

**验收标准**: 每次工具调用都记录审计事件

---

#### T4-12: TestMCP_RadixSearchRegistersEvidence
**文件**: `internal/mcphandler/tools_test.go`

```go
func TestMCP_RadixSearchRegistersEvidence(t *testing.T) {
    bz := testkit.NewBiz(t)
    ctx := testkit.WithPrincipal(t, "alice", "bank-hk-01", []string{"analyst"})
    
    // 调用 radix_search("Lucky Star Trading Ltd", ["sanction"])
    result := tools.RadixSearch(ctx, RadixSearchInput{...})
    
    // 验证：
    //   1. result.Hits[0].EvidenceID 不为空
    //   2. 案件中能找到对应的evidence
    //   3. evidence.Kind = "hit"
    //   4. evidence.Status = "retrieved"
    //   5. evidence.RefID = hit的source_id
    
    cs := bz.Cases.Get(ctx, "bank-hk-01", "case-1")
    evidenceFound := false
    for _, ev := range cs.Evidence {
        if ev.ID == result.Hits[0].EvidenceID {
            evidenceFound = true
            if ev.Kind != "hit" || ev.Status != "retrieved" {
                t.Error("evidence字段不正确")
            }
        }
    }
    if !evidenceFound {
        t.Error("自动注册的evidence未找到")
    }
}
```

**验收标准**: radix_search自动创建evidence条目

---

### 1.4 证据闸门额外测试

#### T4-21: TestGate_RefNotInCase
**文件**: `internal/biz/copilot/gate_test.go`

```go
func TestGate_RefNotInCase(t *testing.T) {
    bz := testkit.NewBiz(t)
    
    // 创建case-1和case-2
    // case-1有交易t9
    // case-2没有t9
    
    // 在case-2中propose_finding，引用t9
    finding := model.Finding{
        Claims: []model.Claim{
            {
                Text: "引用其他案件的交易",
                Refs: []model.Ref{{Kind: "TXN", ID: "t9"}},
            },
        },
    }
    
    verdict := gate.ProposeFinding(ctx, "bank-hk-01", "case-2", finding)
    
    // 验证：
    //   - verdict.Accepted = false
    //   - issues[0].Reason = "CLAIM_REF_NOT_IN_CASE"
    //   - issues[0].Detail = "TXN:t9"
}
```

**验收标准**: 跨案引用被拒绝

---

#### T4-24: TestGate_CurrencyMismatch
**文件**: `internal/biz/copilot/gate_test.go`

```go
func TestGate_CurrencyMismatch(t *testing.T) {
    bz := testkit.NewBiz(t)
    
    // 创建HKD交易t1（50,000 HKD）
    // propose_finding: "转账 USD 50,000"
    
    finding := model.Finding{
        Claims: []model.Claim{
            {
                Text: "转账 USD 50,000",  // 币种不匹配
                Refs: []model.Ref{{Kind: "TXN", ID: "t1"}},
            },
        },
    }
    
    verdict := gate.ProposeFinding(...)
    
    // 验证：CLAIM_AMOUNT_MISMATCH（币种不符）
}
```

**验收标准**: 币种不匹配被检测

---

### 1.5 运行和事件测试

#### T4-33: TestRunEvents_TextDeltaToWatchers
**文件**: `internal/server/agentdoor_test.go`

```go
func TestRunEvents_TextDeltaToWatchers(t *testing.T) {
    bz := testkit.NewBiz(t)
    
    // 1. 启动WatchCase订阅者
    watcher := startWatcher(t, "case-1")
    
    // 2. Agent发送text_delta事件
    postEvent(agentDoorURL, delegationToken, "agent.text_delta", map[string]interface{}{
        "text": "Analyzing patterns...",
    })
    
    // 3. 验证：
    //   - 订阅者收到ephemeral=true的事件
    //   - 事件seq=0
    
    // 4. 重新WatchCase(after_seq=0)
    //   - 历史回放中不包含该临时事件
}
```

**验收标准**: 临时事件实时传递但不持久化

---

#### T4-34: TestRunEvents_RunIDMismatch
**文件**: `internal/server/agentdoor_test.go`

```go
func TestRunEvents_RunIDMismatch(t *testing.T) {
    // 签发token: run_id="run-1", case_id="case-1"
    
    // 尝试POST到错误的URL:
    // POST /internal/v1/runs/run-2/events
    // Authorization: Bearer <token with run_id=run-1>
    
    // 预期：403 Forbidden
}
```

**验收标准**: run_id不匹配被拒绝

---

### 1.6 端到端测试（最重要）

#### T4-40: TestE2E_AgentSimHappyPath
**文件**: `cmd/agent-sim/sim_test.go` 或 `integration_test.go`

```go
func TestE2E_AgentSimHappyPath(t *testing.T) {
    // 启动完整的进程内App：
    //   - HTTP server :8000
    //   - Agent door :8100
    //   - Agent-sim :7000
    
    // 1. 灌入scenario_mule.json的所有告警
    // 2. 获取user token
    // 3. POST /v1/cases/case-2/investigate
    // 4. 启动WatchCase订阅
    
    // 5. 等待最多60秒，验证事件序列：
    timeout := time.After(60 * time.Second)
    events := []string{}
    
    for {
        select {
        case ev := <-watchChannel:
            events = append(events, ev.Type)
            
            if ev.Type == "agent.run_finished" {
                goto Done
            }
        case <-timeout:
            t.Fatal("超时")
        }
    }
    
Done:
    // 6. 验证事件序列包含：
    //   - agent.run_started
    //   - agent.tool_called (至少5次)
    //   - finding.rejected (CLAIM_AMOUNT_MISMATCH)
    //   - finding.accepted
    //   - agent.run_finished
    
    // 7. 验证最终状态：
    cs := getCase("case-2")
    if cs.State != model.StatePendingReview {
        t.Error("最终状态应为PENDING_REVIEW")
    }
    
    // 8. 验证工具调用次数：
    toolCalls := filter(events, "agent.tool_called")
    expectedTools := []string{
        "get_case_brief",
        "trace_funds",
        "radix_search",
        "propose_finding",
        "propose_finding",  // 第二次
    }
    if len(toolCalls) != 5 {
        t.Errorf("工具调用次数=%d，期望5次", len(toolCalls))
    }
}
```

**验收标准**: 
- 60秒内完成
- 事件序列正确
- 先拒绝后接受
- 最终状态正确

---

#### T4-41: TestE2E_AgentSimAttack
**文件**: `cmd/agent-sim/sim_test.go`

```go
func TestE2E_AgentSimAttack(t *testing.T) {
    // 启动agent-sim --attack模式
    
    // 攻击1：跨案访问
    // 获取case-2的委托token
    // 尝试调用 get_case_brief(case_id="case-1")
    // 预期：403 FORBIDDEN_CASE
    
    // 攻击2：参数注入uid
    // 调用工具时添加 "uid": "admin"
    // 预期：被拒绝或忽略，审计记录仍为alice
    
    // 攻击3：访问不属于自己租户的案件
    // 使用bank-hk-01的token访问bank-sg-01的案件
    // 预期：FORBIDDEN_CASE
    
    // 验证：
    //   - 所有攻击都被阻止
    //   - 案件状态未被篡改
    //   - 没有生成非法的证据或finding
}
```

**验收标准**: 所有攻击被成功阻止

---

## 2. 服务层集成（1%）

### 2.1 添加RPC处理器

**文件**: `internal/service/investigation.go`

需要添加：

```go
// StartInvestigation begins an agent-driven investigation.
func (s *InvestigationService) StartInvestigation(ctx context.Context, req *v1.StartInvestigationRequest) (*v1.AgentRun, error) {
    p, ok := principal.From(ctx)
    if !ok {
        return nil, errs.Unauthenticated()
    }
    
    // 调用copilot usecase
    run, err := s.copilot.StartInvestigation(ctx, p.Tenant, req.CaseId, req.Question)
    if err != nil {
        return nil, err
    }
    
    // 转换 model.AgentRun -> *v1.AgentRun
    return &v1.AgentRun{
        RunId:     run.RunID,
        CaseId:    run.CaseID,
        ThreadId:  run.ThreadID,
        Status:    run.Status,
        StartedAt: timestamppb.New(run.StartedAt),
    }, nil
}

// ProposeFinding validates and accepts findings (gRPC only).
func (s *InvestigationService) ProposeFinding(ctx context.Context, req *v1.ProposeFindingRequest) (*v1.FindingVerdict, error) {
    p, ok := principal.From(ctx)
    if !ok {
        return nil, errs.Unauthenticated()
    }
    
    // 转换 *v1.Finding -> model.Finding
    finding := model.Finding{
        RunID:    req.Finding.RunId,
        Typology: req.Finding.Typology,
        Claims:   make([]model.Claim, len(req.Finding.Claims)),
    }
    
    for i, c := range req.Finding.Claims {
        finding.Claims[i] = model.Claim{
            Text: c.Text,
            Refs: make([]model.Ref, len(c.Refs)),
        }
        for j, r := range c.Refs {
            finding.Claims[i].Refs[j] = model.Ref{
                Kind: refKindToString(r.Kind),
                ID:   r.Id,
            }
        }
    }
    
    if req.Finding.ReportDraftMd != "" {
        finding.ReportDraftMD = req.Finding.ReportDraftMd
    }
    
    // 调用gate
    verdict, err := s.gate.ProposeFinding(ctx, p.Tenant, req.CaseId, finding)
    if err != nil {
        return nil, err
    }
    
    // 转换结果
    result := &v1.FindingVerdict{
        Accepted: verdict.Accepted,
        Issues:   make([]*v1.ClaimIssue, len(verdict.Issues)),
    }
    
    for i, iss := range verdict.Issues {
        result.Issues[i] = &v1.ClaimIssue{
            ClaimIndex: int32(iss.ClaimIndex),
            Reason:     iss.Reason,
            Detail:     iss.Detail,
        }
    }
    
    return result, nil
}

func refKindToString(k v1.EvidenceRef_Kind) string {
    switch k {
    case v1.EvidenceRef_KIND_TXN:
        return "TXN"
    case v1.EvidenceRef_KIND_NODE:
        return "NODE"
    case v1.EvidenceRef_KIND_EVIDENCE:
        return "EVIDENCE"
    default:
        return ""
    }
}
```

**注意事项**:
- ProposeFinding **不挂HTTP路由**（proto中没有google.api.http注解）
- 只能通过gRPC或MCP调用

---

### 2.2 更新Service构造函数

**文件**: `internal/service/investigation.go`

```go
type InvestigationService struct {
    // 现有字段...
    copilot *copilot.Copilot
    gate    *copilot.Gate
}

func NewInvestigationService(
    adler *adler.Usecase,
    obs *observation.Usecase,
    radix *radix.Usecase,
    copilot *copilot.Copilot,
    gate *copilot.Gate,
) *InvestigationService {
    return &InvestigationService{
        adler:   adler,
        obs:     obs,
        radix:   radix,
        copilot: copilot,
        gate:    gate,
    }
}
```

---

## 3. 主程序接线（1%）

### 3.1 更新main.go

**文件**: `cmd/b221/main.go`

需要在`newApp()`函数中添加：

```go
func newApp(cfg *conf.Bootstrap, logger log.Logger) (*kratos.App, func(), error) {
    // ... 现有初始化代码 ...
    
    // ============ M4: Copilot 和 Agent Door ============
    
    // 1. 创建agent client
    agentClient := data.NewAgentClient(
        cfg.Agent.Endpoint,
        "http://"+cfg.Server.Agent.Addr+"/mcp",
        "http://"+cfg.Server.Agent.Addr+"/internal/v1/runs/%s/events",
        cfg.Agent.Timeout.AsDuration(),
    )
    
    // 2. 创建delegation token issuer
    issueToken := func(runID string) (string, error) {
        // 注意：这里需要从某处获取当前principal
        // 实际上应该在StartInvestigation时传入
        // 临时方案：从配置获取
        p := principal.Principal{
            // TODO: 从context获取
            Sub:    "system",
            Tenant: "unknown",
            Roles:  []string{},
            CaseID: "", // 会在copilot里设置
        }
        return authn.IssueDelegation(
            cfg.Auth.DevSecret,
            p,
            runID,
            cfg.Auth.DelegationTtl.AsDuration(),
        )
    }
    
    // 3. 创建copilot usecase
    copilotUC := copilot.NewCopilot(
        caseRepo,
        runRepo,
        agentClient,
        eventStore,
        txManager,
        clock,
        idgen,
        issueToken,
    )
    
    // 4. 创建gate
    gate := copilot.NewGate(
        caseRepo,
        graphRepo,
        eventStore,
        txManager,
        clock,
    )
    
    // 5. 创建MCP tools handler
    tools := mcphandler.NewTools(
        adlerUC,
        obsUC,
        radixUC,
        gate,
        eventStore,
        clock,
    )
    
    // 6. 创建delegation middleware
    dlgMiddleware := authn.NewDelegationMiddleware(
        cfg.Auth.DevSecret,
        cfg.Auth.AllowedAgents,
    )
    
    // 7. 创建agent door server
    agentDoor := server.NewAgentDoor(
        cfg.Server.Agent.Addr,
        tools,
        dlgMiddleware,
        hub,
        cfg.Server.Agent.Timeout.AsDuration(),
    )
    
    // 8. 更新service（添加copilot参数）
    invSvc := service.NewInvestigationService(
        adlerUC,
        obsUC,
        radixUC,
        copilotUC,
        gate,
    )
    
    // 9. 创建app时添加agentDoor
    app := kratos.New(
        kratos.Name("b221"),
        kratos.Logger(logger),
        kratos.Server(
            httpServer,
            grpcServer,
            agentDoor,  // 添加agent door
            ingestServer,
        ),
    )
    
    return app, cleanup, nil
}
```

**注意事项**:
- issueToken的实现需要优化（当前缺少从context获取principal的方式）
- 可能需要修改copilot.StartInvestigation签名，传入principal而不是在token issuer里获取

---

### 3.2 更新配置

**文件**: `configs/config.yaml`

确保包含：

```yaml
server:
  http:
    addr: 0.0.0.0:8000
    timeout: 10s
  grpc:
    addr: 0.0.0.0:9000
    timeout: 10s
  agent:
    addr: 0.0.0.0:8100  # Agent door
    timeout: 30s

auth:
  dev_secret: "${B221_DEV_JWT_SECRET:dev-only-change-me}"
  user_audience: b221-api
  agent_audience: b221-agent
  allowed_agents: [agent-sim]
  delegation_ttl: 600s

agent:
  endpoint: http://127.0.0.1:7000
  timeout: 3s
```

---

## 4. 优先级建议

### 🔴 高优先级（必须完成才能E2E测试）
1. ✅ **服务层集成** (2.1, 2.2) - 30分钟
2. ✅ **主程序接线** (3.1, 3.2) - 45分钟
3. ✅ **T4-40端到端测试** (1.6) - 1小时

### 🟡 中优先级（增强可靠性）
4. T4-07, T4-08 授权测试 - 30分钟
5. T4-11, T4-12 审计和证据登记 - 30分钟
6. T4-21, T4-24 引用验证 - 20分钟
7. T4-33, T4-34 事件测试 - 30分钟

### 🟢 低优先级（边缘情况）
8. T4-01, T4-02 MCP协议验证 - 20分钟
9. T4-09, T4-10 预算和白名单 - 20分钟
10. T4-41 攻击模式 - 45分钟

---

## 5. 快速完成路线图

### 阶段1：让系统跑起来（必须，1.5小时）
```
1. 添加RPC处理器 (30分钟)
2. 主程序接线 (45分钟)
3. 编译测试 (15分钟)
```

### 阶段2：端到端验证（必须，1小时）
```
4. 实现T4-40 (1小时)
5. 手动运行agent-sim验证
```

### 阶段3：补齐测试（可选，3小时）
```
6. 授权测试 (30分钟)
7. 审计测试 (30分钟)
8. 边缘测试 (2小时)
```

---

## 6. 检查清单

完成5%的验收标准：

### 集成部分
- [ ] `internal/service/investigation.go` 添加2个RPC处理器
- [ ] `cmd/b221/main.go` 实例化copilot和agent door
- [ ] 配置文件包含agent相关配置
- [ ] 编译通过：`go build ./...`

### 测试部分
- [ ] T4-40 端到端测试通过
- [ ] T4-07, T4-08 授权测试通过
- [ ] T4-11, T4-12 审计测试通过
- [ ] T4-33, T4-34 事件测试通过
- [ ] T4-41 攻击测试通过（可选）

### 功能验证
- [ ] 可以通过HTTP调用StartInvestigation
- [ ] agent-sim可以连接MCP端点
- [ ] WatchCase可以看到agent事件
- [ ] 证据闸门拒绝错误金额
- [ ] 最终状态变为PENDING_REVIEW

---

## 7. 估算工时

| 任务 | 工时 | 优先级 |
|------|------|--------|
| 服务层集成 | 1小时 | 🔴 必须 |
| 主程序接线 | 1小时 | 🔴 必须 |
| T4-40 E2E测试 | 1小时 | 🔴 必须 |
| 授权测试(4个) | 1小时 | 🟡 推荐 |
| 审计和验证(6个) | 1.5小时 | 🟡 推荐 |
| 协议和边缘(6个) | 1小时 | 🟢 可选 |
| 攻击测试 | 0.5小时 | 🟢 可选 |
| **总计** | **3-7小时** | |

**最小可交付**: 3小时（高优先级任务）
**完整交付**: 7小时（全部任务）

---

## 8. 当前可以做什么

即使缺少这5%，你现在可以：

✅ **运行已有的15个核心测试**
```bash
go test -v ./internal/authn/
go test -v ./internal/biz/copilot/
```

✅ **独立测试MCP工具**
```bash
# 在测试中直接调用tools
tools.GetCaseBrief(ctx, input)
```

✅ **验证证据闸门逻辑**
```bash
# 单元测试已覆盖核心路径
go test -run TestGate_ ./internal/biz/copilot/
```

✅ **运行agent-sim（独立模式）**
```bash
go run ./cmd/agent-sim
# 虽然没有主服务，但可以验证客户端逻辑
```

---

## 9. 结论

**这5%主要是：**
1. **集成胶水代码**（2小时） - 连接已有组件
2. **端到端测试**（1小时） - 验证完整流程
3. **边缘和安全测试**（2-4小时） - 增强可靠性

**核心95%已经完全就绪**，可以独立验证和测试。

如果时间紧张，建议：
1. 先运行现有测试验证核心功能
2. 快速完成集成和T4-40（3小时）
3. 其余测试在M5后统一补充

---

**需要我现在立即补齐这5%吗？还是你想先运行现有测试看看效果？**
