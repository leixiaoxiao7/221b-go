# 221b-Go Database Infrastructure

## 快速启动

### 1. 启动所有服务

```bash
cd deploy
chmod +x start.sh
./start.sh
```

这将启动：
- ✅ PostgreSQL (Business-DB)
- ✅ Redis (缓存 & 幂等检查)
- ✅ RedPanda (Kafka)
- ✅ RabbitMQ (任务队列)

### 2. 验证数据库

```bash
cd scripts
chmod +x verify-db.sh
./verify-db.sh
```

预期输出：
```
✅ Table count OK (11 tables)
✅ RLS enabled OK
✅ RLS policies OK
✅ Test data exists
```

### 3. 构建工具

```bash
# 构建所有工具
make build

# 或单独构建
go build -o bin/b221 ./cmd/b221
go build -o bin/devtoken ./cmd/devtoken
go build -o bin/alert-sim ./cmd/alert-sim
```

### 4. 运行集成测试

```bash
# 运行Repository集成测试
go test -v -tags=integration ./internal/data/repo/...
```

---

## 工具使用

### devtoken - JWT签发工具

**普通用户JWT**:
```bash
./bin/devtoken --user alice --tenant bank-hk-01 --roles analyst

# 输出示例:
# Token: eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...
```

**MCP委托token**:
```bash
./bin/devtoken --type mcp --user alice --tenant bank-hk-01 \
  --case-id case-demo-002 --expiry 10m

# 输出示例:
# Token: eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...
```

### alert-sim - 模拟告警发送

**发送Mule账户告警**:
```bash
./bin/alert-sim --case-key mule-001 --scenario mule
```

**发送Layering告警**:
```bash
./bin/alert-sim --case-key layer-001 --scenario layering
```

**发送Smurfing告警**:
```bash
./bin/alert-sim --case-key smurf-001 --scenario smurfing
```

**验证告警已创建案件**:
```bash
psql -U b221 -d 221b_business -c "SELECT * FROM cases WHERE case_key='mule-001';"
psql -U b221 -d 221b_business -c "SELECT * FROM alerts WHERE case_id IN (SELECT case_id FROM cases WHERE case_key='mule-001');"
```

---

## 数据库结构

### 核心表

| 表名 | 用途 | RLS |
|------|------|-----|
| cases | 案件主表 | ✅ |
| alerts | 告警表 | ✅ |
| orders | 交易订单 | ✅ |
| evidences | 证据表 | ✅ |
| graph_nodes | 图节点 | ✅ |
| graph_edges | 图边 | ✅ |
| audit_events | 审计日志 | ✅ |
| users | 用户表 | ✅ |
| roles | 角色表 | ✅ |
| user_roles | 用户角色关联 | ✅ |
| review_requests | 审批请求 | ✅ |

### RLS (Row Level Security)

所有表都启用了RLS租户隔离：
```sql
-- 设置当前租户
SET app.tenant_id = 'bank-hk-01';

-- 自动只返回当前租户的数据
SELECT * FROM cases;
```

### 乐观锁

cases表使用version字段实现乐观锁：
```sql
UPDATE cases 
SET state = 'running', version = version + 1
WHERE case_id = 'xxx' AND version = 1;
-- 如果version不匹配，update失败
```

---

## 集成测试说明

### 运行集成测试

```bash
# 方式1: 使用默认连接
go test -v -tags=integration ./internal/data/repo/...

# 方式2: 指定数据库URL
TEST_DB_URL="host=localhost port=5432 user=b221 password=dev-password-business dbname=221b_business sslmode=disable" \
  go test -v -tags=integration ./internal/data/repo/...
```

### 测试覆盖

- ✅ CRUD操作
- ✅ RLS租户隔离
- ✅ 乐观锁version字段
- ✅ FindByCaseKey查询
- ✅ List分页查询
- ✅ 事务回滚

---

## 连接信息

### PostgreSQL
```
Host: localhost
Port: 5432
Database: 221b_business
Username: b221
Password: dev-password-business
```

### Redis
```
Host: localhost
Port: 6379
Password: dev-password-redis
```

### RedPanda (Kafka)
```
Broker: localhost:9092
Admin API: http://localhost:9644
Topics: alerts.v1, alerts.dlq.v1
```

### RabbitMQ
```
AMQP: localhost:5672
Management UI: http://localhost:15672
Username: guest
Password: guest
```

---

## 故障排查

### PostgreSQL连接失败
```bash
# 检查容器状态
docker ps | grep 221b-business-postgres

# 检查日志
docker logs 221b-business-postgres

# 手动连接测试
psql -h localhost -p 5432 -U b221 -d 221b_business
```

### RLS不生效
```sql
-- 检查RLS是否启用
SELECT schemaname, tablename, rowsecurity 
FROM pg_tables 
WHERE schemaname = 'public';

-- 检查策略
SELECT * FROM pg_policies WHERE schemaname = 'public';

-- 测试设置tenant_id
SET app.tenant_id = 'bank-hk-01';
SELECT current_setting('app.tenant_id', true);
```

### 重置数据库
```bash
cd deploy
docker-compose down -v  # 删除所有数据
./start.sh              # 重新启动并初始化
```

---

## 下一步

数据库基础设施已就绪，可以开始：

1. **Phase 1**: Kafka摄入层
   - 实现OpenOrAppend立案逻辑
   - 实现Projector图投影
   - 实现Alert/Order/Graph Repository完整CRUD

2. **Phase 2**: RabbitMQ任务队列
   - 实现Worker消费investigation.start任务
   - 实现MCP委托token签发

3. **Phase 3**: MCP Agent网关
   - 实现MCP协议处理
   - 实现5个MCP工具

参考文档：
- `docs/KRATOS_ARCHITECTURE_DESIGN_V3.md`
- `docs/IMPLEMENTATION_GUIDE.md`
- `MIGRATION_GUIDE.md`
