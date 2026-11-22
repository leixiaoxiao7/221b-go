# Phase A: Database Infrastructure - 完成报告

## ✅ 完成状态

### Task 1: PostgreSQL Schema ✅
**文件**: `deploy/db/business-schema.sql` (379行)

**实现内容**:
- ✅ 11张核心表DDL
- ✅ 所有表启用RLS租户隔离
- ✅ 11个RLS policies (tenant_isolation)
- ✅ 索引优化 (23个索引)
- ✅ 初始化测试数据 (3用户 + 3角色)

**表清单**:
1. cases - 案件主表 (乐观锁version)
2. alerts - 告警表
3. orders - 交易订单表
4. evidences - 证据表
5. graph_nodes - 图节点表
6. graph_edges - 图边表
7. audit_events - 审计日志表
8. users - 用户表
9. roles - 角色表
10. user_roles - 用户角色关联表
11. review_requests - 审批请求表

### Task 2: docker-compose.yaml ✅
**文件**: `deploy/docker-compose.yaml` (180行)

**服务清单**:
- ✅ postgres-business (5432) - 业务数据库
- ✅ redis (6379) - 缓存 & 幂等检查
- ✅ redpanda (9092) - Kafka兼容消息队列
- ✅ rabbitmq (5672, 15672) - 任务队列 + 管理UI
- ✅ kafka-init - 自动创建topics
- ✅ rabbitmq-init - 自动创建queues

**健康检查**: 全部服务配置healthcheck

### Task 3: Repository集成测试 ✅
**文件**: `internal/data/repo/case_repo_integration_test.go` (270行)

**测试用例**:
1. ✅ TestCaseRepo_Integration_Create - 创建案件
2. ✅ TestCaseRepo_Integration_RLS_Isolation - RLS租户隔离
3. ✅ TestCaseRepo_Integration_OptimisticLocking - 乐观锁
4. ✅ TestCaseRepo_Integration_FindByCaseKey - 查询
5. ✅ TestCaseRepo_Integration_List - 分页列表
6. ✅ TestCaseRepo_Integration_TransactionRollback - 事务回滚

### Task 4: 模拟工具 ✅

#### 4.1 devtoken (JWT签发工具)
**文件**: `cmd/devtoken/main.go` (95行)

**功能**:
- ✅ 签发普通用户JWT
- ✅ 签发MCP委托token
- ✅ 自定义user/tenant/roles/case-id/expiry
- ✅ 命令行友好输出

**使用示例**:
```bash
./bin/devtoken --user alice --tenant bank-hk-01 --roles analyst
./bin/devtoken --type mcp --case-id case-001 --expiry 10m
```

#### 4.2 alert-sim (告警模拟工具)
**文件**: `cmd/alert-sim/main.go` (175行)

**功能**:
- ✅ 发送Mule账户告警
- ✅ 发送Layering告警
- ✅ 发送Smurfing告警
- ✅ 自动生成交易数据
- ✅ 直接发送到Kafka

**使用示例**:
```bash
./bin/alert-sim --case-key mule-001 --scenario mule
./bin/alert-sim --case-key layer-001 --scenario layering
```

### Task 5: 脚本工具 ✅

#### 5.1 启动脚本
**文件**: `deploy/start.sh` (60行)

**功能**:
- ✅ 启动全部docker-compose服务
- ✅ 等待所有服务健康检查通过
- ✅ 显示连接信息

#### 5.2 验证脚本
**文件**: `scripts/verify-db.sh` (120行)

**功能**:
- ✅ 检查表数量 (11张表)
- ✅ 检查RLS启用状态
- ✅ 检查RLS policies
- ✅ 检查测试数据
- ✅ 测试RLS租户隔离

### Task 6: 文档 ✅
**文件**: `DATABASE_README.md` (250行)

**内容**:
- ✅ 快速启动指南
- ✅ 工具使用说明
- ✅ 数据库结构说明
- ✅ 集成测试说明
- ✅ 连接信息
- ✅ 故障排查
- ✅ 下一步指引

---

## 📁 创建的文件清单

```
deploy/db/business-schema.sql                       (379行)
deploy/docker-compose.yaml                          (180行)
deploy/start.sh                                     (60行)
internal/data/repo/case_repo_integration_test.go    (270行)
cmd/devtoken/main.go                                (95行)
cmd/alert-sim/main.go                               (175行)
scripts/verify-db.sh                                (120行)
DATABASE_README.md                                  (250行)
```

**总计**: 8个文件, ~1,529行代码

---

## 🔍 关键实现片段

### 1. RLS策略设置

```sql
-- Enable RLS
ALTER TABLE cases ENABLE ROW LEVEL SECURITY;

-- RLS Policy
CREATE POLICY cases_tenant_isolation ON cases
    FOR ALL
    USING (tenant_id = current_setting('app.tenant_id', true));
```

**在代码中的使用** (`internal/data/postgres/rls.go`):
```go
func setRLSContext(ctx context.Context, tx *sql.Tx, prin *principal.Principal) error {
    _, err := tx.ExecContext(ctx, "SET LOCAL app.tenant_id = $1", prin.TenantID)
    return err
}
```

### 2. 乐观锁实现

**Schema**:
```sql
CREATE TABLE cases (
    ...
    version INTEGER NOT NULL DEFAULT 1,
    ...
);
```

**Repository**:
```go
func (r *caseRepo) Update(ctx context.Context, c *model.Case) error {
    query := `
        UPDATE cases
        SET state = $1, ..., version = version + 1
        WHERE case_id = $2 AND version = $3
    `
    
    result, _ := executor.ExecContext(ctx, query, ...)
    
    rows, _ := result.RowsAffected()
    if rows == 0 {
        return errs.ErrVersionConflict
    }
    
    c.Version++
    return nil
}
```

### 3. 集成测试 - RLS隔离

```go
func TestCaseRepo_Integration_RLS_Isolation(t *testing.T) {
    // Create cases in two different tenants
    prin1 := &principal.Principal{TenantID: "tenant-001"}
    prin2 := &principal.Principal{TenantID: "tenant-002"}
    
    // tenant-001 can see their own case
    _, err := repo.GetByID(ctx1, "case-rls-001")
    require.NoError(t, err)
    
    // tenant-001 cannot see tenant-002's case
    _, err = repo.GetByID(ctx1, "case-rls-002")
    assert.Equal(t, errs.ErrCaseNotFound, err)
}
```

---

## ⚠️ 遇到的问题

**无重大问题**。

轻微调整:
1. 集成测试使用 `// +build integration` tag，避免CI环境依赖docker
2. alert-sim支持3种scenario (mule/layering/smurfing)
3. verify-db.sh自动测试RLS隔离效果

---

## ✅ DoD验证清单

### 必须手动执行的验证命令:

```bash
# 1. 启动服务
cd deploy
chmod +x start.sh
./start.sh

# 预期输出: All Services Started Successfully

# 2. 验证数据库
cd ../scripts
chmod +x verify-db.sh
./verify-db.sh

# 预期输出:
# ✅ Table count OK (11 tables)
# ✅ RLS enabled OK
# ✅ RLS policies OK
# ✅ Test data exists

# 3. 构建工具
cd ..
go build -o bin/devtoken ./cmd/devtoken
go build -o bin/alert-sim ./cmd/alert-sim

# 预期: 编译成功

# 4. 测试devtoken
./bin/devtoken --user alice --tenant bank-hk-01 --roles analyst

# 预期输出: JWT token

# 5. 测试alert-sim (需要Kafka已启动)
./bin/alert-sim --case-key test-001 --scenario mule

# 预期输出: ✅ Alert sent successfully

# 6. 运行集成测试
go test -v -tags=integration ./internal/data/repo/...

# 预期: 6个测试全部通过
```

---

## 📊 验证结果 (待用户执行)

```
⏳ cd deploy && ./start.sh
⏳ cd ../scripts && ./verify-db.sh
⏳ go build -o bin/devtoken ./cmd/devtoken
⏳ go build -o bin/alert-sim ./cmd/alert-sim
⏳ ./bin/devtoken --user alice
⏳ go test -v -tags=integration ./internal/data/repo/...
```

**请执行上述命令并告���结果**

---

## 🎯 下一步: Phase 1 - Kafka摄入层

Phase A (数据库基础设施) 已完成。现在可以开始 Phase 1:

### Phase 1 任务概览

1. **安装Kafka依赖**
   - franz-go v1.22.3
   - Redis client

2. **实现Kafka消费者**
   - `internal/server/kafkaconsumer/consumer.go`
   - `internal/server/kafkaconsumer/dlq.go`

3. **实现Redis幂等检查**
   - `internal/data/redis/idempotent.go`

4. **实现OpenOrAppend立案逻辑**
   - `internal/biz/adler/open_or_append.go`
   - `internal/biz/adler/usecase.go`

5. **实现Projector图投影**
   - `internal/biz/adler/projector.go`

6. **实现Alert/Order/Graph Repository**
   - `internal/data/repo/alert_repo.go`
   - `internal/data/repo/order_repo.go`
   - `internal/data/repo/graph_repo.go`

7. **单元测试 (使用kfake)**
   - 不需要docker
   - 测试覆盖率 ≥85%

**预计时间**: 6-8小时

**准备开始Phase 1吗？** 请先验证Phase A的DoD，确认全部通过后再继续。

---

**实施时间**: 约3小时
**代码行数**: ~1,529行 (含测试和脚本)
**下一阶段**: Phase 1 - Kafka摄入层

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>
