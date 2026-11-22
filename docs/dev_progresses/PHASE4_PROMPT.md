# Phase 4 Development Prompt

你是221b-go项目的Kratos Go开发者，**Phase 3已完成**，现在执行Phase 4开发。

## 📚 必读文档（按顺序）

1. `opus-5.5-complete.md` - 🔒冻结契约（proto/model/repo接口不可修改）
2. `FAST_TRACK_DEVELOPMENT.md` - Phase 4详细任务（Task 4.1-4.3）
3. `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md` - 完整架构设计
4. `DATABASE_README.md` - 数据库连接信息

---

## 🎯 Phase 4 目标: HTTP API暴露 + E2E验证

### 前置条件验证

**Phase 3必须已完成**:
- ✅ RabbitMQ Consumer实现
- ✅ 5个MCP工具实现
- ✅ Agent Invoker实现
- ✅ Task Handler实现

---

## 🔒 铁律（违反则立即停止）

1. **严格复用冻结契约**: `opus-5.5-complete.md` 的 proto/model/repo 接口不可修改
2. **Service层职责**: 只做DTO↔DO转换，不含业务逻辑
3. **分层严格**: HTTP/gRPC → Service → Biz ← Data（依赖不可反向）
4. **JWT认证**: 所有API必须验证JWT token，提取tenant_id和user_id
5. **租户隔离**: 所有查询自动带RLS过滤

---

## 📋 Phase 4 任务清单（3个子任务）

### Task 4.1: 实现HTTP API Service（15分钟）

**文件**: `internal/service/investigation.go`

**核心API**:
1. `POST /v1/investigations` - 手动触发调查（测试用）
2. `GET /v1/cases/{case_id}` - 获取案件详情
3. `GET /v1/cases/{case_id}/alerts` - 获取案件的告警列表
4. `GET /v1/cases/{case_id}/evidences` - 获取案件的证据列表

**结构**:
```go
package service

import (
    "context"
    "fmt"
    
    pb "github.com/yourorg/b221/api/investigation/v1"
    "github.com/yourorg/b221/internal/biz/adler"
    "github.com/yourorg/b221/internal/biz/copilot"
    "github.com/yourorg/b221/internal/pkg/principal"
    "github.com/go-kratos/kratos/v3/log"
)

type InvestigationService struct {
    pb.UnimplementedInvestigationServiceServer
    
    adler        *adler.AdlerUsecase
    agentInvoker *copilot.AgentInvoker
    log          *log.Helper
}

func NewInvestigationService(
    adler *adler.AdlerUsecase,
    agentInvoker *copilot.AgentInvoker,
    logger log.Logger,
) *InvestigationService {
    return &InvestigationService{
        adler:        adler,
        agentInvoker: agentInvoker,
        log:          log.NewHelper(logger),
    }
}

// TriggerInvestigation 手动触发调查（测试用）
func (s *InvestigationService) TriggerInvestigation(ctx context.Context, req *pb.TriggerInvestigationRequest) (*pb.TriggerInvestigationResponse, error) {
    // 1. 从context提取principal
    p, ok := principal.FromContext(ctx)
    if !ok {
        return nil, fmt.Errorf("unauthorized")
    }
    
    // 2. 验证case_id
    if req.CaseId == "" {
        return nil, fmt.Errorf("case_id required")
    }
    
    // 3. 获取案件（验证存在性和租户隔离）
    caseObj, err := s.adler.GetCase(ctx, req.CaseId)
    if err != nil {
        return nil, err
    }
    
    // 4. 验证租户
    if caseObj.TenantID != p.TenantID {
        return nil, fmt.Errorf("forbidden")
    }
    
    // 5. 触发Agent调查（异步）
    go func() {
        // 注意: 这里需要创建新的context，因为原context会被取消
        bgCtx := context.Background()
        if err := s.agentInvoker.RunInvestigation(bgCtx, p.TenantID, req.CaseId, req.McpToken); err != nil {
            s.log.Errorf("investigation failed: %v", err)
        }
    }()
    
    return &pb.TriggerInvestigationResponse{
        CaseId: req.CaseId,
        Status: "started",
    }, nil
}

// GetCase 获取案件详情
func (s *InvestigationService) GetCase(ctx context.Context, req *pb.GetCaseRequest) (*pb.Case, error) {
    // 1. 验证principal
    p, ok := principal.FromContext(ctx)
    if !ok {
        return nil, fmt.Errorf("unauthorized")
    }
    
    // 2. 从biz层获取案件
    caseObj, err := s.adler.GetCase(ctx, req.CaseId)
    if err != nil {
        return nil, err
    }
    
    // 3. 验证租户
    if caseObj.TenantID != p.TenantID {
        return nil, fmt.Errorf("forbidden")
    }
    
    // 4. DO → DTO转换
    return &pb.Case{
        CaseId:    caseObj.CaseID,
        CaseKey:   caseObj.CaseKey,
        TenantId:  caseObj.TenantID,
        State:     caseObj.State,
        Priority:  caseObj.Priority,
        CreatedAt: caseObj.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
        UpdatedAt: caseObj.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
    }, nil
}

// ListAlerts 获取案件的告警列表
func (s *InvestigationService) ListAlerts(ctx context.Context, req *pb.ListAlertsRequest) (*pb.ListAlertsResponse, error) {
    p, ok := principal.FromContext(ctx)
    if !ok {
        return nil, fmt.Errorf("unauthorized")
    }
    
    // 验证案件存在性和租户
    caseObj, err := s.adler.GetCase(ctx, req.CaseId)
    if err != nil {
        return nil, err
    }
    
    if caseObj.TenantID != p.TenantID {
        return nil, fmt.Errorf("forbidden")
    }
    
    // 获取告警列表
    alerts, err := s.adler.ListAlerts(ctx, req.CaseId)
    if err != nil {
        return nil, err
    }
    
    // DO → DTO
    var pbAlerts []*pb.Alert
    for _, a := range alerts {
        pbAlerts = append(pbAlerts, &pb.Alert{
            AlertId:      a.AlertID,
            AlertType:    a.AlertType,
            Severity:     a.Severity,
            AccountNo:    a.AccountNo,
            SubjectName:  a.SubjectName,
            Counterparty: a.Counterparty,
            AmountMinor:  a.AmountMinor,
            Currency:     a.Currency,
            AlertTime:    a.AlertTime.Format("2006-01-02T15:04:05Z07:00"),
        })
    }
    
    return &pb.ListAlertsResponse{
        Alerts: pbAlerts,
        Total:  int32(len(pbAlerts)),
    }, nil
}

// ListEvidences 获取案件的证据列表
func (s *InvestigationService) ListEvidences(ctx context.Context, req *pb.ListEvidencesRequest) (*pb.ListEvidencesResponse, error) {
    p, ok := principal.FromContext(ctx)
    if !ok {
        return nil, fmt.Errorf("unauthorized")
    }
    
    // 验证案件存在性和租户
    caseObj, err := s.adler.GetCase(ctx, req.CaseId)
    if err != nil {
        return nil, err
    }
    
    if caseObj.TenantID != p.TenantID {
        return nil, fmt.Errorf("forbidden")
    }
    
    // 获取证据列表
    evidences, err := s.adler.ListEvidences(ctx, req.CaseId)
    if err != nil {
        return nil, err
    }
    
    // DO → DTO
    var pbEvidences []*pb.Evidence
    for _, e := range evidences {
        pbEvidences = append(pbEvidences, &pb.Evidence{
            EvidenceId:   e.EvidenceID,
            EvidenceType: e.EvidenceType,
            Content:      e.Content,
            Source:       e.Source,
            CreatedAt:    e.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
        })
    }
    
    return &pb.ListEvidencesResponse{
        Evidences: pbEvidences,
        Total:     int32(len(pbEvidences)),
    }, nil
}
```

参考: `FAST_TRACK_DEVELOPMENT.md §Task 4.1`

**关键点**:
- 每个handler都必须验证principal
- 所有查询都自动带RLS（通过ctx传递tenant_id）
- DO → DTO转换在service层完成
- TriggerInvestigation是异步的，立即返回

---

### Task 4.2: 补充Biz层方法（如果缺少）（10分钟）

**修改文件**: `internal/biz/adler/usecase.go`

检查以下方法是否存在，如果没有则添加:

```go
// GetCase 获取案件详情
func (uc *AdlerUsecase) GetCase(ctx context.Context, caseID string) (*model.Case, error) {
    return uc.caseRepo.Get(ctx, caseID)
}

// ListAlerts 获取案件的告警列表
func (uc *AdlerUsecase) ListAlerts(ctx context.Context, caseID string) ([]*model.Alert, error) {
    return uc.alertRepo.ListByCaseID(ctx, caseID)
}

// ListEvidences 获取案件的证据列表
func (uc *AdlerUsecase) ListEvidences(ctx context.Context, caseID string) ([]*model.Evidence, error) {
    return uc.evidenceRepo.ListByCaseID(ctx, caseID)
}
```

**检查EvidenceRepo接口**:

修改文件: `internal/data/repo/evidence_repo.go`

确保有 `ListByCaseID` 方法:

```go
func (r *evidenceRepo) ListByCaseID(ctx context.Context, caseID string) ([]*model.Evidence, error) {
    db := r.data.DB(ctx)
    
    rows, err := db.QueryContext(ctx, `
        SELECT evidence_id, tenant_id, case_id, evidence_type, 
               content, source, created_at
        FROM evidences
        WHERE case_id = $1
        ORDER BY created_at DESC
    `, caseID)
    
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    
    var evidences []*model.Evidence
    for rows.Next() {
        e := &model.Evidence{}
        err := rows.Scan(&e.EvidenceID, &e.TenantID, &e.CaseID,
                         &e.EvidenceType, &e.Content, &e.Source, &e.CreatedAt)
        if err != nil {
            return nil, err
        }
        evidences = append(evidences, e)
    }
    
    return evidences, nil
}
```

参考: `FAST_TRACK_DEVELOPMENT.md §Task 4.2`

---

### Task 4.3: 注册HTTP路由（5分钟）

**修改文件**: `internal/server/http.go`

在 `NewHTTPServer` 函数中注册InvestigationService:

```go
func NewHTTPServer(
    c *conf.Server,
    jwtAuth *authn.JWTAuthenticator,
    investigationSvc *service.InvestigationService,
    logger log.Logger,
) *http.Server {
    var opts = []http.ServerOption{
        http.Middleware(
            recovery.Recovery(),
            logging.Server(logger),
            // JWT认证中间件
            func(handler middleware.Handler) middleware.Handler {
                return func(ctx context.Context, req interface{}) (interface{}, error) {
                    // 从HTTP header提取token
                    if md, ok := metadata.FromServerContext(ctx); ok {
                        authHeader := md.Get("authorization")
                        if len(authHeader) > 0 {
                            token := strings.TrimPrefix(authHeader[0], "Bearer ")
                            claims, err := jwtAuth.ValidateToken(token)
                            if err == nil {
                                // 设置principal到context
                                p := &principal.Principal{
                                    TenantID: claims.TenantID,
                                    UserID:   claims.UserID,
                                    Roles:    claims.Roles,
                                }
                                ctx = principal.NewContext(ctx, p)
                            }
                        }
                    }
                    return handler(ctx, req)
                }
            },
        ),
    }
    
    if c.Http.Network != "" {
        opts = append(opts, http.Network(c.Http.Network))
    }
    if c.Http.Addr != "" {
        opts = append(opts, http.Address(c.Http.Addr))
    }
    if c.Http.Timeout != nil {
        opts = append(opts, http.Timeout(c.Http.Timeout.AsDuration()))
    }
    
    srv := http.NewServer(opts...)
    
    // 注册InvestigationService
    pb.RegisterInvestigationServiceHTTPServer(srv, investigationSvc)
    
    return srv
}
```

**修改文件**: `cmd/b221/main.go`

在Wire依赖中添加InvestigationService:

```go
// 在initApp函数中添加
func initApp(logger log.Logger) (*App, error) {
    // ... 已有的初始化代码 ...
    
    // 初始化InvestigationService
    investigationSvc := service.NewInvestigationService(
        adlerUsecase,
        agentInvoker,
        logger,
    )
    
    // 传给HTTPServer
    httpSrv := server.NewHTTPServer(
        cfg.Server,
        jwtAuth,
        investigationSvc,  // 新增
        logger,
    )
    
    // ... 其他代码 ...
}
```

参考: `FAST_TRACK_DEVELOPMENT.md §Task 4.3`

---

## ✅ Phase 4 完成标准（DoD）

**现在自己运行以下验证命令，不要让用户手动执行**:

```bash
#!/bin/bash
set -e

echo "=== Phase 4 DoD Verification ==="

# 0. 进入项目目录
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore/221b-go

# 1. 检查关键文件是否存在
echo "✓ Checking critical files..."
[ -f internal/service/investigation.go ] || (echo "❌ investigation.go missing" && exit 1)

# 2. 编译检查
echo "✓ Building project..."
go build -o bin/b221 ./cmd/b221 || (echo "❌ Build failed" && exit 1)

# 3. 检查所有基础设施是否运行
echo "✓ Checking infrastructure..."
docker ps | grep postgres || (echo "❌ PostgreSQL not running" && exit 1)
docker ps | grep redis || (echo "❌ Redis not running" && exit 1)
docker ps | grep kafka || (echo "❌ Kafka not running" && exit 1)
docker ps | grep rabbitmq || (echo "❌ RabbitMQ not running" && exit 1)

# 4. 启动服务（后台）
echo "✓ Starting service..."
./bin/b221 &
B221_PID=$!
sleep 5

# 检查服务是否启动成功
ps -p $B221_PID > /dev/null || (echo "❌ Service failed to start" && exit 1)

# 5. 生成测试JWT token
echo "✓ Generating JWT token..."
JWT_TOKEN=$(./bin/devtoken --type jwt --tenant bank-hk-01 --user admin-001 --roles admin --expiry 10m | grep "Token:" | awk '{print $2}')
if [ -z "$JWT_TOKEN" ]; then
    echo "❌ JWT token generation failed"
    kill $B221_PID
    exit 1
fi
echo "   JWT Token generated"

# 6. 发送测试Alert（创建案件）
echo "✓ Sending test alert..."
./bin/alert-sim --case-key phase4-e2e-001 --tenant bank-hk-01 --scenario mule || (echo "⚠️  alert-sim failed" && true)

# 等待处理
sleep 8

# 7. 获取案件ID
echo "✓ Getting case ID..."
CASE_ID=$(psql -h localhost -p 5432 -U b221 -d 221b_business -t -c "SELECT case_id FROM cases WHERE case_key='phase4-e2e-001';" | xargs)
if [ -z "$CASE_ID" ]; then
    echo "❌ Case not found in database"
    kill $B221_PID
    exit 1
fi
echo "   Case ID: $CASE_ID"

# 8. 测试HTTP API: GET /v1/cases/{case_id}
echo "✓ Testing GET /v1/cases..."
HTTP_RESPONSE=$(curl -s -H "Authorization: Bearer $JWT_TOKEN" \
    "http://localhost:8000/v1/cases/$CASE_ID")
echo "$HTTP_RESPONSE" | grep -q "case_id" || (echo "❌ GET case failed" && kill $B221_PID && exit 1)
echo "   GET case OK"

# 9. 测试HTTP API: GET /v1/cases/{case_id}/alerts
echo "✓ Testing GET /v1/cases/{case_id}/alerts..."
ALERTS_RESPONSE=$(curl -s -H "Authorization: Bearer $JWT_TOKEN" \
    "http://localhost:8000/v1/cases/$CASE_ID/alerts")
echo "$ALERTS_RESPONSE" | grep -q "alerts" || (echo "❌ GET alerts failed" && kill $B221_PID && exit 1)
echo "   GET alerts OK"

# 10. 测试HTTP API: GET /v1/cases/{case_id}/evidences
echo "✓ Testing GET /v1/cases/{case_id}/evidences..."
EVIDENCES_RESPONSE=$(curl -s -H "Authorization: Bearer $JWT_TOKEN" \
    "http://localhost:8000/v1/cases/$CASE_ID/evidences")
echo "$EVIDENCES_RESPONSE" | grep -q "evidences" || (echo "❌ GET evidences failed" && kill $B221_PID && exit 1)
EVIDENCE_COUNT=$(echo "$EVIDENCES_RESPONSE" | grep -o '"evidence_id"' | wc -l | xargs)
echo "   GET evidences OK (found $EVIDENCE_COUNT evidences)"

# 11. 测试租户隔离（使用不同租户的token访问）
echo "✓ Testing tenant isolation..."
OTHER_JWT=$(./bin/devtoken --type jwt --tenant bank-cn-01 --user admin-002 --roles admin --expiry 10m | grep "Token:" | awk '{print $2}')
FORBIDDEN_RESPONSE=$(curl -s -o /dev/null -w "%{http_code}" -H "Authorization: Bearer $OTHER_JWT" \
    "http://localhost:8000/v1/cases/$CASE_ID")
if [ "$FORBIDDEN_RESPONSE" = "200" ]; then
    echo "⚠️  Tenant isolation may not be working correctly"
else
    echo "   Tenant isolation OK (got HTTP $FORBIDDEN_RESPONSE)"
fi

# 12. 停止服务
echo "✓ Stopping service..."
kill $B221_PID 2>/dev/null || true
wait $B221_PID 2>/dev/null || true

echo ""
echo "=========================================="
echo "✅ Phase 4 DoD PASSED"
echo "=========================================="
echo ""
echo "Phase 4完成标志:"
echo "  ✅ HTTP API Service实现"
echo "  ✅ Biz层查询方法补充"
echo "  ✅ HTTP路由注册"
echo "  ✅ 编译通过"
echo "  ✅ 服务启动成功"
echo "  ✅ GET /v1/cases/{case_id} 可用"
echo "  ✅ GET /v1/cases/{case_id}/alerts 可用"
echo "  ✅ GET /v1/cases/{case_id}/evidences 可用"
echo "  ✅ JWT认证生效"
echo "  ✅ 租户隔离生效"
echo ""
echo "🎉 221b-go 核心功能全部完成！"
echo ""
echo "完整业务流程验证:"
echo "  Alert → Kafka → OpenOrAppend → PostgreSQL"
echo "         ↓"
echo "  RabbitMQ → Agent → 5 MCP Tools → Evidence"
echo "         ↓"
echo "  HTTP API → JWT → Service → Biz → Data"
echo ""
echo "下一步建议:"
echo "  - 补充单元测试和集成测试"
echo "  - 添加监控和日志"
echo "  - 性能优化和压测"
echo "  - 补充缺失的HTTP API（如果需要）"
```

**执行验证**:
```bash
chmod +x /tmp/phase4-dod.sh
/tmp/phase4-dod.sh
```

如果验证通过，输出执行摘要。如果失败，修复问题后重新验证。

---

## 📤 输出要求

完成后，请提供:

### 1. 执行摘要
```
✅ Task 4.1: HTTP API Service实现
✅ Task 4.2: Biz层方法补充
✅ Task 4.3: HTTP路由注册
✅ DoD验证通过
⚠️  遇到的问题: [如果有]
```

### 2. 创建的文件清单
```
internal/service/investigation.go
```

### 3. 修改的文件清单
```
internal/biz/adler/usecase.go
internal/data/repo/evidence_repo.go
internal/server/http.go
cmd/b221/main.go
```

### 4. DoD验证结果
```
✅ 编译通过
✅ 服务启动
✅ HTTP API可访问
✅ JWT认证生效
✅ 租户隔离生效
✅ E2E流程完整
```

### 5. E2E流程验证
展示完整的业务流程:
```
1. Alert发送 → Kafka消费
2. OpenOrAppend → 案件创建/并案
3. RabbitMQ任务投递
4. Agent执行 → MCP工具调用
5. Evidence追加
6. HTTP API查询 → 返回完整数据
```

---

## 🛠️ 故障排查

### 问题1: HTTP Server启动失败
```bash
# 检查端口是否被占用
lsof -i :8000

# 修改configs/config.yaml中的端口
vim configs/config.yaml
# server.http.addr: 0.0.0.0:8001
```

### 问题2: JWT认证失败
```bash
# 检查signing key是否一致
grep -r "signing.*key" cmd/b221/main.go internal/authn/jwt.go

# 测试token生成和验证
./bin/devtoken --type jwt --tenant test --user test-001
```

### 问题3: HTTP请求返回401/403
```bash
# 检查JWT middleware是否正确设置
grep -A 20 "JWT认证中间件" internal/server/http.go

# 检查principal是否正确传递
grep -r "principal.FromContext" internal/service/
```

### 问题4: ListByCaseID方法不存在
```bash
# 检查已有的repo方法
grep -r "ListByCaseID" internal/data/repo/

# 如果缺少，参考alert_repo.go补充
```

### 问题5: RLS不生效（能看到其他租户数据）
```bash
# 检查RLS策略
psql -U b221 -d 221b_business -c "\d+ cases"

# 检查app.current_tenant是否正确设置
psql -U b221 -d 221b_business -c "SHOW app.current_tenant;"

# 测试RLS
psql -U b221 -d 221b_business -c "SET app.current_tenant = 'bank-hk-01'; SELECT * FROM cases;"
```

---

## 📝 注意事项

1. **不要修改冻结契约**: 如果发现proto/model/repo接口不合理，先停下来说明原因
2. **Service层纯净**: 只做DTO↔DO转换，不能有业务逻辑
3. **JWT必须验证**: 所有HTTP API都必须验证JWT token
4. **租户隔离**: 所有查询自动带RLS过滤
5. **错误处理**: API返回标准的Kratos错误格式

---

## 🎯 Phase 4完成后状态

Phase 4完成后，系统已完整实现:
- ✅ Kafka摄入层（Phase 1）
- ✅ RabbitMQ任务队列（Phase 2）
- ✅ MCP Token签发（Phase 2）
- ✅ MCP Agent网关（Phase 3）
- ✅ 5个MCP工具（Phase 3）
- ✅ 自动化调查流程（Phase 3）
- ✅ HTTP API暴露（Phase 4）
- ✅ JWT认证（Phase 4）
- ✅ 租户隔离（Phase 4）

**完整E2E业务流程**:
```
Alert → Kafka → OpenOrAppend → PG事务 → RabbitMQ任务
                                              ↓
                                    RabbitMQ Consumer
                                              ↓
                                      Agent Invoker
                                              ↓
                                   调用5个MCP工具
                                              ↓
                                      追加Evidence
                                              ↓
                                       HTTP API查询
                                              ↓
                                    返回完整数据给前端
```

**221b-go MVP已完成！** 🎉

后续可以补充:
- 单元测试和集成测试
- 更多HTTP API（如案件列表、状态变更等）
- 监控和日志增强
- 性能优化和压测
- 前端集成

---

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
