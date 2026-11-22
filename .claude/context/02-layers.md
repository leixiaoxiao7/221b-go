# 分层规范 (Layering Rules) v3.0

> Kratos 分层架构与依赖方向 - 基于 CLAUDE.md

## 🏗️ 四层架构

```
client ──► DTO ──► server ──► service ──► DO ──► biz ──► DO ──► data ──► PO ──► storage
                                           ▲                ▲
                                           │ declares       │ implements
                                           └─── repo IF ────┘

DTO  Data Transfer Object — proto request / response
DO   Domain Object        — 纯业务模型，无 proto，无 storage tags
PO   Persistent Object    — storage 映射，data 层独有
```

## 📦 分层职责

### Server 层 (`internal/server/`)

**职责**: 协议处理，路由注册，中间件

**允许 import**:
- ✅ `service` 包
- ✅ Kratos transport (http/grpc)
- ✅ 中间件

**禁止 import**:
- ❌ `biz` 包
- ❌ `data` 包
- ❌ `model` 包

**示例**:
```go
// internal/server/http.go
func NewHTTPServer(
    cfg *conf.Server,
    svc *service.InvestigationService, // ✅ 只依赖 service
    authnFilter *authn.HTTPFilter,
) *http.Server {
    srv := http.NewServer(...)
    v1.RegisterInvestigationServiceHTTPServer(srv, svc)
    return srv
}
```

### Service 层 (`internal/service/`)

**职责**: DTO ↔ DO 转换，薄编排层

**允许 import**:
- ✅ `api/b221/v1` (DTO)
- ✅ `biz` 包 (DO, usecase)

**禁止 import**:
- ❌ `data` 包
- ❌ `server` 包
- ❌ storage 相关 (sql, gorm, redis)

**示例**:
```go
// internal/service/investigation.go
type InvestigationService struct {
    adler      *adler.AdlerUsecase      // ✅ 依赖 biz
    observation *observation.ObservationUsecase
    v1.UnimplementedInvestigationServiceServer
}

func (s *InvestigationService) OpenOrAppend(
    ctx context.Context,
    req *v1.OpenOrAppendRequest,
) (*v1.Case, error) {
    // DTO → DO
    alert := convertAlert(req.Alert) // ✅ 转换
    
    // 调用 biz 层
    caseObj, err := s.adler.OpenOrAppend(ctx, alert) // ✅
    if err != nil {
        return nil, err
    }
    
    // DO → DTO (内联)
    return &v1.Case{ // ✅ 直接返回 DTO
        CaseId:   caseObj.CaseID,
        TenantId: caseObj.TenantID,
        State:    caseObj.State,
        // ...
    }, nil
}
```

### Biz 层 (`internal/biz/`) 🔥 核心规则

**职责**: 纯业务逻辑，Transport 无关

**允许 import**:
- ✅ `internal/biz/model` (DO)
- ✅ `internal/biz/errs` (业务错误)
- ✅ `internal/pkg/*` (principal, clock, idgen)
- ✅ `context`, `time` 等标准库

**绝对禁止 import** (v3.0 铁律):
- ❌ `github.com/go-kratos/kratos/v3/transport/http`
- ❌ `google.golang.org/grpc`
- ❌ `github.com/twmb/franz-go` (Kafka)
- ❌ `github.com/rabbitmq/amqp091-go` (RabbitMQ)
- ❌ `github.com/modelcontextprotocol/go-sdk` (MCP)
- ❌ `database/sql`, `github.com/lib/pq` (PostgreSQL)
- ❌ `internal/server/*`
- ❌ `internal/service/*`
- ❌ `internal/data/*`

**为什么这么严格？**
- ✅ 同一套业务逻辑可以被 HTTP、gRPC、Kafka、MCP 复用
- ✅ 单元测试不依赖 transport 或 storage
- ✅ 业务逻辑清晰独立

**示例**:
```go
// internal/biz/adler/usecase.go
type AdlerUsecase struct {
    caseRepo  CaseRepo  // ✅ 接口，不是实现
    alertRepo AlertRepo
    txManager txmanager.TxManager
    idgen     idgen.IDGen
    clock     clock.Clock
}

func (uc *AdlerUsecase) OpenOrAppend(
    ctx context.Context,
    alert *model.Alert, // ✅ DO，不是 DTO
) (*model.Case, error) {
    // ✅ 纯业务逻辑
    // ❌ 不能有 HTTP、Kafka、SQL 相关代码
    
    return uc.caseRepo.Create(ctx, caseObj) // ✅ 通过接口
}
```

### Data 层 (`internal/data/`)

**职责**: Repository 实现，DO ↔ PO 转换

**允许 import**:
- ✅ `internal/biz/model` (DO)
- ✅ `database/sql`, `github.com/lib/pq`
- ✅ `github.com/redis/go-redis/v9`
- ✅ storage driver

**禁止 import**:
- ❌ `api/b221/v1` (DTO)
- ❌ `internal/service`
- ❌ `internal/server`

**示例**:
```go
// internal/data/repo/case_repo.go
type caseRepo struct {
    data *Data
}

// ✅ 返回接口类型
func NewCaseRepo(d *Data) biz.CaseRepo {
    return &caseRepo{data: d}
}

func (r *caseRepo) Create(ctx context.Context, c *model.Case) error {
    // DO → PO (如果需要)
    // 直接操作 SQL
    query := `INSERT INTO cases (...) VALUES (...)`
    _, err := r.data.db.ExecContext(ctx, query, ...)
    return err
}
```

## 🔄 v3.0 新增层：Transport 入口层

### Kafka Consumer (`internal/server/kafkaconsumer/`)

```go
// ✅ 只调用 biz 层
func (c *AlertConsumer) handleRecord(ctx context.Context, record *kgo.Record) error {
    var alert v1.Alert
    json.Unmarshal(record.Value, &alert)
    
    // ✅ 调用 biz
    _, err := c.adler.OpenOrAppend(ctx, convertAlert(&alert))
    return err
}
```

### RabbitMQ Worker (`internal/server/rabbitworker/`)

```go
// ✅ 只调用 biz 层
func (w *InvestigationWorker) handleTask(ctx context.Context, msg amqp.Delivery) error {
    var task InvestigationTask
    json.Unmarshal(msg.Body, &task)
    
    // ✅ 调用 biz
    return w.copilot.StartInvestigation(ctx, task.CaseID)
}
```

### MCP Agent Gateway (`internal/server/agentgate/`)

```go
// ✅ 只调用 biz 层
func (g *MCPGateway) handleGetCaseBrief(ctx context.Context, args map[string]interface{}) (interface{}, error) {
    p := principal.FromContext(ctx)
    
    // ✅ 调用 biz
    return g.copilot.GetCaseBrief(ctx, p.CaseID)
}
```

## 🚨 违反分层的常见错误

### ❌ 错误1: Biz 层 import transport

```go
// ❌ 错误
package biz

import "github.com/go-kratos/kratos/v3/transport/http" // ❌

func (uc *Usecase) DoSomething(req *http.Request) { ... }
```

**正确做法**:
```go
// ✅ 正确
package biz

func (uc *Usecase) DoSomething(ctx context.Context, data *model.Data) error {
    // 纯业务逻辑，不知道 HTTP 存在
}
```

### ❌ 错误2: Service 层直接操作 SQL

```go
// ❌ 错误
package service

func (s *Service) GetCase(ctx context.Context, req *v1.GetCaseRequest) (*v1.Case, error) {
    var c model.Case
    s.db.QueryRow("SELECT * FROM cases ...").Scan(&c) // ❌ 直接 SQL
    return &v1.Case{...}, nil
}
```

**正确做法**:
```go
// ✅ 正确
package service

func (s *Service) GetCase(ctx context.Context, req *v1.GetCaseRequest) (*v1.Case, error) {
    c, err := s.biz.GetCase(ctx, req.CaseId) // ✅ 调用 biz
    if err != nil {
        return nil, err
    }
    return &v1.Case{...}, nil
}
```

### ❌ 错误3: Data 层 import DTO

```go
// ❌ 错误
package repo

import v1 "github.com/yourname/b221/api/b221/v1" // ❌

func (r *repo) Create(ctx context.Context, req *v1.CreateCaseRequest) error {
    // ...
}
```

**正确做法**:
```go
// ✅ 正确
package repo

import "github.com/yourname/b221/internal/biz/model" // ✅

func (r *repo) Create(ctx context.Context, c *model.Case) error {
    // ...
}
```

## 📖 参考文档

- **Kratos 分层规范**: `CLAUDE.md`
- **完整架构**: `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md §2`
- **实施指南**: `docs/IMPLEMENTATION_GUIDE.md`

---

**核心原则**: Biz 层 Transport 无关，Data 层 DTO 无关

**更新日期**: 2026-11-22  
**架构版本**: v3.0

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>
