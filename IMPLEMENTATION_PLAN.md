# 221b-go 全面持久化与完善计划

## 📋 执行概览

**目标**：完成数据库全面对接、修复测试架构、集成 Wire 依赖注入、补充文档

**预计工时**：3-4 天  
**优先级**：P0 → P1 → P2  
**约束条件**：
- ✅ 测试必须在 `test/` 目录，禁止在 `internal/` 放任何测试
- ✅ 所有业务数据必须持久化到 PostgreSQL
- ✅ 保持现有架构分层（service → biz → data）

---

## 🎯 Phase 1: 数据持久化实现 (P0 - 关键阻塞)

### 1.1 Repository 实现清单

**当前状态**：
- ✅ `BusinessCaseRepo` - 已实现 ([internal/data/repo/case_repo.go](internal/data/repo/case_repo.go))
- ❌ 以下 7 个接口需要实现：

| 接口 | 定义位置 | 表名 | 优先级 |
|------|---------|------|--------|
| `adler.CaseRepo` | [internal/biz/adler/repo.go:15](internal/biz/adler/repo.go:15) | `cases` (扩展版) | P0 |
| `adler.AlertSeenRepo` | [internal/biz/adler/repo.go:23](internal/biz/adler/repo.go:23) | `alert_idempotency` | P0 |
| `observation.GraphRepo` | [internal/biz/observation/limits.go](internal/biz/observation/limits.go) | `graph_nodes`, `graph_edges` | P0 |
| `copilot.RunRepo` | [internal/biz/copilot/run.go](internal/biz/copilot/run.go) | `agent_runs` | P1 |
| `copilot.CaseRepo` | [internal/biz/copilot/run.go](internal/biz/copilot/run.go) | 复用 `adler.CaseRepo` | - |
| `copilot.GraphRepo` | [internal/biz/copilot/gate.go](internal/biz/copilot/gate.go) | 复用 `observation.GraphRepo` | - |
| `radix.ExternalSource` | [internal/biz/radix/source.go](internal/biz/radix/source.go) | 外部 API（已有 fixture） | P2 |

### 1.2 数据库 Schema 补充

**现有表**（来自 [business-schema.sql](deploy/db/business-schema.sql)）：
- ✅ cases, alerts, orders, evidences
- ✅ graph_nodes, graph_edges
- ✅ audit_events, users, roles, user_roles, review_requests

**缺失表**（需新增）：
```sql
-- 告警去重表（AlertSeenRepo）
CREATE TABLE alert_idempotency (
    tenant_id VARCHAR(64) NOT NULL,
    source VARCHAR(64) NOT NULL,
    alert_id VARCHAR(128) NOT NULL,
    case_id VARCHAR(64) NOT NULL,
    acked_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (tenant_id, source, alert_id)
);

-- Agent 运行记录表（RunRepo）
CREATE TABLE agent_runs (
    run_id VARCHAR(64) PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL,
    case_id VARCHAR(64) NOT NULL REFERENCES cases(case_id),
    agent_kind VARCHAR(64) NOT NULL, -- copilot, tracer, etc
    status VARCHAR(32) NOT NULL, -- running, completed, failed
    started_at TIMESTAMP NOT NULL,
    completed_at TIMESTAMP,
    error_message TEXT,
    context JSONB
);

-- 案件成员关联表（优化图查询）
CREATE TABLE case_members (
    tenant_id VARCHAR(64) NOT NULL,
    case_id VARCHAR(64) NOT NULL,
    node_id VARCHAR(64) NOT NULL,
    added_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (tenant_id, case_id, node_id)
);

CREATE INDEX idx_case_members_node_id ON case_members(node_id);
```

### 1.3 实现步骤

#### Step 1.1: 扩展 Schema (1h)
```bash
# 文件：deploy/db/migrations/001_add_missing_tables.sql
- 添加 alert_idempotency 表
- 添加 agent_runs 表
- 添加 case_members 表（优化 GraphRepo 的 CasesOfNode 查询）
- 为 cases 表添加缺失字段（如 closed_at, submitted_by, approved_by）
```

#### Step 1.2: 实现 AlertSeenRepo (2h)
```bash
# 文件：internal/data/repo/alert_seen_repo.go
- Get(ctx, tenant, source, alertID) (model.CaseAck, bool, error)
- Put(ctx, tenant, source, alertID, ack) error
- 使用 Redis 作为热数据缓存，Postgres 作为持久化存储
```

#### Step 1.3: 实现 adler.CaseRepo (3h)
```bash
# 文件：internal/data/repo/adler_case_repo.go
- FindOpenByKey(ctx, tenant, caseKey) (*model.Case, error)
- Get(ctx, tenant, caseID) (*model.Case, error)
- Save(ctx, c *model.Case, expectedVersion int64) error
  - 保存 case 主记录
  - 保存 case.Events 到 audit_events 表
  - 保存 case.Alerts 到 alerts 表
  - 保存 case.Orders 到 orders 表
- List(ctx, tenant, state, pageSize, token) ([]model.Case, string, error)
```

**关键设计**：
- `model.Case` 是聚合根，包含 Events/Alerts/Orders 子对象
- `Save()` 需要在事务中写入多表
- Events 使用 append-only 模式，支持事件溯源

#### Step 1.4: 实现 GraphRepo (4h)
```bash
# 文件：internal/data/repo/graph_repo.go
- UpsertNode(ctx, tenant, n model.Node) error
- UpsertEdge(ctx, tenant, e model.Edge) (created bool, err error)
- AddCaseMember(ctx, tenant, caseID, nodeID) (added bool, err error)
- CasesOfNode(ctx, tenant, nodeID) ([]string, error)
  - 查询 case_members 表（O(1)）而非扫描 graph_nodes（O(n)）
- CaseMembers(ctx, tenant, caseID) ([]string, error)
- EdgeByTxn(ctx, tenant, txnID) (model.Edge, bool, error)
```

**性能优化**：
- 使用 GIN 索引加速 JSONB 字段查询
- case_members 表作为物化视图，避免 JOIN 查询

#### Step 1.5: 实现 RunRepo (2h)
```bash
# 文件：internal/data/repo/run_repo.go
- ActiveByCase(ctx, tenant, caseID) (*model.AgentRun, error)
- Get(ctx, runID) (*model.AgentRun, error)
- Save(ctx, r *model.AgentRun) error
```

#### Step 1.6: 集成到 main.go (2h)
```go
// cmd/b221/main.go
func main() {
    // ... existing db setup ...
    
    txMgr := postgres.NewTxManager(d.DB())
    
    // Repos
    businessCases := repo.NewCaseRepo(d, txMgr)
    adlerCases := repo.NewAdlerCaseRepo(d, txMgr)
    alertSeen := repo.NewAlertSeenRepo(d, txMgr, redisClient)
    graph := repo.NewGraphRepo(d, txMgr)
    runs := repo.NewRunRepo(d, txMgr)
    
    // Usecases
    adlerUC := adler.NewUsecase(adlerCases, alertSeen, graph, txMgr, logger)
    observationUC := observation.NewUsecase(graph, logger)
    copilotUC := copilot.NewUsecase(runs, adlerCases, graph, txMgr, logger)
    
    // Services
    svc := service.NewInvestigationService(adlerUC, observationUC, copilotUC, logger)
    
    // ... rest of setup ...
}
```

---

## 🧪 Phase 2: 测试架构修复 (P0 - 阻塞 CI)

### 2.1 当前问题分析

**失败的 8 个测试包**：
```
FAIL  test/biz/adler [build failed]       - 访问 internal/biz/adler 私有函数
FAIL  test/biz/copilot [build failed]     - 访问 internal/biz/copilot 私有字段
FAIL  test/crosscut [build failed]        - 访问 internal/crosscut 私有类型
FAIL  test/data [build failed]            - 访问 internal/data.connStr()
FAIL  test/data/postgres [build failed]   - 访问 internal/data/postgres 内部函数
FAIL  test/data/repo [build failed]       - 访问 internal/data/repo 私有方法
FAIL  test/pkg/principal [build failed]   - 访问 internal/pkg/principal 私有函数
FAIL  test/testkit                         - 运行时失败（SSE 测试）
```

### 2.2 解决方案：Export Testing APIs

**原则**：
- ❌ 不在 `internal/` 放测试文件
- ✅ 导出测试专用的辅助函数/类型到 `internal/testkit/`
- ✅ 使用构建标签隔离测试代码

#### Step 2.1: 创建测试辅助包 (1h)
```bash
# 文件：internal/testkit/testing.go
package testkit

// ExportedForTesting exports private APIs for external tests.
// Only compiled with `-tags=testing` build tag.

//go:build testing

// Re-export private functions needed by tests
func ConnStr(cfg data.Config) string {
    return cfg.connStr()
}

func NewTestData(cfg data.Config) (*data.Data, error) {
    // ... 调用私有 newData()
}
```

#### Step 2.2: 导出必要的测试接口 (2h)
```go
// internal/biz/adler/testing_export.go
//go:build testing

package adler

// Exported for test/biz/adler
type ExportedUsecase = usecase // 导出私有类型
func NewTestUsecase(...) *ExportedUsecase { ... }
```

#### Step 2.3: 重写 8 个失败测试 (4h)
```bash
# test/biz/adler/*_test.go
- 替换所有私有 API 调用为 testkit.Exported* 版本
- 使用真实的 Postgres 数据库（Docker testcontainers）
- 每个测试独立事务，rollback 清理

# test/data/repo/*_test.go  
- 使用 testcontainers 启动隔离数据库
- 测试真实的 SQL 执行（不用 mock）
```

#### Step 2.4: 修复 testkit 运行时失败 (1h)
```bash
# test/testkit/testkit_test.go
- 调查 TestWatch_* 失败原因
- 可能是 SSE 连接未正确关闭
```

### 2.3 测试数据策略

#### 集成测试使用真实数据库
```go
// test/testkit/database.go
package testkit

import "github.com/testcontainers/testcontainers-go/modules/postgres"

func StartTestDB(t *testing.T) *sql.DB {
    ctx := context.Background()
    container, err := postgres.RunContainer(ctx,
        testcontainers.WithImage("postgres:14-alpine"),
        postgres.WithDatabase("test_221b"),
        postgres.WithInitScripts("../../deploy/db/business-schema.sql"),
    )
    require.NoError(t, err)
    
    t.Cleanup(func() {
        container.Terminate(ctx)
    })
    
    // ... 返回连接
}
```

#### 单元测试使用内存 Repo
```go
// internal/testkit/memory/ 保留现有内存实现
// 用于纯业务逻辑测试（不涉及 SQL）
```

---

## 🔌 Phase 3: Wire 依赖注入 (P1 - 高优先级)

### 3.1 当前问题

[cmd/b221/main.go](cmd/b221/main.go:79-194) 手动构造依赖图，**116 行代码**混合：
- 配置加载
- 数据库连接
- Repo 实例化
- Usecase 实例化  
- Server 实例化
- Kafka/RabbitMQ 启动

**风险**：
- 添加新依赖容易遗漏
- 测试时无法替换实现
- 循环依赖不易察觉

### 3.2 实现步骤

#### Step 3.1: 定义 ProviderSet (2h)
```go
// internal/data/provider.go
package data

import "github.com/google/wire"

var ProviderSet = wire.NewSet(
    NewData,
    postgres.NewTxManager,
    repo.NewCaseRepo,
    repo.NewAdlerCaseRepo,
    repo.NewAlertSeenRepo,
    repo.NewGraphRepo,
    repo.NewRunRepo,
    NewRedisClient,
    NewRadixFixture,
)

// internal/biz/provider.go
package biz

var ProviderSet = wire.NewSet(
    adler.NewUsecase,
    observation.NewUsecase,
    copilot.NewUsecase,
    radix.NewUsecase,
    casefeed.NewFeed,
)

// internal/service/provider.go
package service

var ProviderSet = wire.NewSet(
    NewInvestigationService,
)

// internal/server/provider.go
package server

var ProviderSet = wire.NewSet(
    NewHTTPServer,
    NewGRPCServer,
)
```

#### Step 3.2: 编写 Wire 配置 (1h)
```go
// cmd/b221/wire.go
//go:build wireinject

package main

import (
    "github.com/google/wire"
    "github.com/leixiaoxiao7/221b-go/internal/biz"
    "github.com/leixiaoxiao7/221b-go/internal/data"
    "github.com/leixiaoxiao7/221b-go/internal/server"
    "github.com/leixiaoxiao7/221b-go/internal/service"
)

func wireApp(*conf.Bootstrap, *slog.Logger) (*kratos.App, func(), error) {
    wire.Build(
        data.ProviderSet,
        biz.ProviderSet,
        service.ProviderSet,
        server.ProviderSet,
        newApp,
    )
    return nil, nil, nil
}
```

#### Step 3.3: 简化 main.go (1h)
```go
// cmd/b221/main.go
func main() {
    flag.Parse()
    logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
    
    bc, cleanup, err := conf.Load(flagconf)
    if err != nil {
        logger.Error("load config", "err", err)
        os.Exit(1)
    }
    defer cleanup()
    
    // Wire 自动注入所有依赖
    app, cleanup, err := wireApp(bc, logger)
    if err != nil {
        logger.Error("wire app", "err", err)
        os.Exit(1)
    }
    defer cleanup()
    
    if err := app.Run(); err != nil {
        logger.Error("server exit", "err", err)
        os.Exit(1)
    }
}
```

#### Step 3.4: 集成到 Makefile (0.5h)
```makefile
.PHONY: wire
wire:
	go install github.com/google/wire/cmd/wire@latest
	cd cmd/b221 && wire

.PHONY: generate
generate: wire
	go generate ./...
	go mod tidy
```

---

## 📚 Phase 4: 文档与可观测性 (P1-P2)

### 4.1 API 文档生成 (P1, 2h)

#### Step 4.1: 生成 OpenAPI 规范
```bash
# 安装工具
go install github.com/grpc-ecosystem/grpc-gateway/v2/protoc-gen-openapiv2@latest

# buf.gen.yaml 添加 openapi 插件
- plugin: openapiv2
  out: api
  opt:
    - logtostderr=true
    - json_names_for_fields=false

# 生成
make api
# 输出：api/b221/v1/investigation.swagger.json
```

#### Step 4.2: 部署 Swagger UI
```yaml
# deploy/docker-compose.yaml
services:
  swagger-ui:
    image: swaggerapi/swagger-ui:latest
    container_name: 221b-swagger
    ports:
      - "8080:8080"
    environment:
      SWAGGER_JSON: /api/investigation.swagger.json
    volumes:
      - ../api/b221/v1:/api
```

### 4.2 结构化日志规范 (P2, 3h)

#### Step 4.2.1: 统一日志格式
```go
// internal/crosscut/logger.go
package crosscut

import "log/slog"

// StandardFields 添加标准上下文字段
func StandardFields(ctx context.Context) []any {
    fields := []any{}
    
    if tenant := TenantFromContext(ctx); tenant != "" {
        fields = append(fields, "tenant", tenant)
    }
    if caseID := CaseIDFromContext(ctx); caseID != "" {
        fields = append(fields, "case_id", caseID)
    }
    if userID := UserIDFromContext(ctx); userID != "" {
        fields = append(fields, "user_id", userID)
    }
    if traceID := TraceIDFromContext(ctx); traceID != "" {
        fields = append(fields, "trace_id", traceID)
    }
    
    return fields
}

// LogWithContext 使用标准字段
func LogWithContext(ctx context.Context, logger *slog.Logger) *slog.Logger {
    return logger.With(StandardFields(ctx)...)
}
```

#### Step 4.2.2: 敏感数据脱敏
```go
// internal/crosscut/redact.go
package crosscut

import "regexp"

var (
    accountPattern = regexp.MustCompile(`\b\d{10,20}\b`)
    phonePattern   = regexp.MustCompile(`\b\d{3}[-.]?\d{4}[-.]?\d{4}\b`)
)

// RedactPII 脱敏 PII
func RedactPII(text string) string {
    text = accountPattern.ReplaceAllString(text, "[ACCOUNT]")
    text = phonePattern.ReplaceAllString(text, "[PHONE]")
    return text
}
```

### 4.3 Prometheus 指标 (P2, 2h)

```go
// internal/crosscut/metrics.go
package crosscut

import "github.com/prometheus/client_golang/prometheus"

var (
    CaseCreated = prometheus.NewCounterVec(
        prometheus.CounterOpts{
            Name: "b221_cases_created_total",
            Help: "Total number of cases created",
        },
        []string{"tenant", "state"},
    )
    
    TraceDuration = prometheus.NewHistogramVec(
        prometheus.HistogramOpts{
            Name: "b221_trace_duration_seconds",
            Help: "Time spent tracing funds",
            Buckets: prometheus.DefBuckets,
        },
        []string{"tenant"},
    )
)

func init() {
    prometheus.MustRegister(CaseCreated, TraceDuration)
}
```

### 4.4 配置管理优化 (P2, 2h)

#### 支持环境变量覆盖
```go
// internal/conf/load.go
func Load(dir string) (*Bootstrap, func(), error) {
    // 1. 加载 config.yaml
    // 2. 用环境变量覆盖
    // 3. 验证必填字段
    
    if secret := os.Getenv("B221_JWT_SECRET"); secret != "" {
        bc.Auth.DevSecret = secret
    }
    if dbHost := os.Getenv("B221_DB_HOST"); dbHost != "" {
        bc.Data.Database.Host = dbHost
    }
    
    return bc, cleanup, nil
}
```

---

## 📊 验收标准

### Phase 1: 数据持久化
- [ ] 所有 7 个 Repo 接口有 PostgreSQL 实现
- [ ] `make build` 成功编译
- [ ] 手动测试：启动应用 → 立案 → 重启 → 数据仍存在
- [ ] 事务回滚正常工作（Update 版本冲突时不部分提交）

### Phase 2: 测试架构
- [ ] `go test ./test/... -race` 全部通过（17/17）
- [ ] 测试覆盖率 ≥ 70%（`go test -cover ./...`）
- [ ] CI/CD 可正常运行（GitHub Actions）

### Phase 3: Wire 集成
- [ ] `make wire` 生成 `wire_gen.go` 无错误
- [ ] `cmd/b221/main.go` 代码行数 < 60 行
- [ ] 无手动 `New*()` 调用（除了 Wire injector）

### Phase 4: 文档与观测
- [ ] Swagger UI 可访问 `http://localhost:8080`
- [ ] 所有日志包含 `tenant_id`, `trace_id` 字段
- [ ] Prometheus metrics 端点 `/metrics` 可访问
- [ ] README 更新快速启动指南

---

## 📅 时间规划

| Phase | 任务 | 工时 | 负责人 |
|-------|------|------|--------|
| **Day 1** | Phase 1.1-1.3: Schema + AlertSeenRepo + adler.CaseRepo | 6h | DEV |
| **Day 2** | Phase 1.4-1.5: GraphRepo + RunRepo + 集成 | 6h | DEV |
| **Day 2** | Phase 2.1-2.2: 导出测试 API + 重写失败测试 | 4h | DEV |
| **Day 3** | Phase 2.3-2.4: 数据库测试 + testkit 修复 | 3h | DEV |
| **Day 3** | Phase 3: Wire 依赖注入 | 4h | DEV |
| **Day 4** | Phase 4.1: OpenAPI 文档 | 2h | DEV |
| **Day 4** | Phase 4.2-4.4: 日志/指标/配置 | 5h | DEV |
| **Day 4** | 集成测试 + 验收 | 2h | QA |

**总计**：32 小时（4 个工作日）

---

## 🚀 快速开始（完成后）

```bash
# 1. 启动基础设施
make demo-infra

# 2. 启动应用（自动连接 Postgres）
export B221_JWT_SECRET=my-secret
go run ./cmd/b221 -conf ./configs

# 3. 运行测试（17/17 通过）
go test ./test/... -v

# 4. 查看 API 文档
open http://localhost:8080

# 5. 查看指标
curl http://localhost:8000/metrics
```

---

## ⚠️ 风险与缓解

| 风险 | 影响 | 缓解措施 |
|------|------|----------|
| 现有内存实现与 SQL 实现不一致 | 数据丢失 | 写集成测试对比两种实现 |
| GraphRepo 查询性能差 | 请求超时 | 添加 case_members 物化表 + EXPLAIN ANALYZE |
| Wire 循环依赖 | 编译失败 | 引入 interface 解耦（如 Projector） |
| 测试数据库启动慢 | CI 超时 | 使用 testcontainers 复用容器 |

---

## 📎 参考资料

- [CLAUDE.md](CLAUDE.md) - 架构分层规则
- [business-schema.sql](deploy/db/business-schema.sql) - 当前数据库 Schema
- [REORGANIZATION_STATUS.md](REORGANIZATION_STATUS.md) - 测试重组记录
- [Wire Tutorial](https://github.com/google/wire/blob/main/docs/guide.md)
- [Testcontainers Go](https://golang.testcontainers.org/)
