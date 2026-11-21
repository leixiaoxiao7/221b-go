# 冻结决定 (Frozen Decisions)

> 221b-go 已冻结的命名、身份和存储决定

## 命名规范

- **仓库目录**：`221b-go`
- **Go module**：`github.com/yourname/b221`
- **Proto package**：`b221.v1`（只在 `api/b221/v1/investigation.proto`）
- **入口**：`cmd/b221`
- **注意**：`b221` 不是笔误

## 框架基础

- 从官方 `kratos-layout` v3 起步
- 保留 buf 配置
- **不用 wire**，在 `cmd/b221/main.go` 手写 `newApp`

## 存储方案

**M0–M5**：
- 只用内存仓库
- 不引入 pgx

## 消息队列

**Kafka**：
- **Key**：`tenant_id + ":" + case_key`
- **Value**：Alert 的 protojson
- 立案前没有 `case_id`

## 幂等设计

**幂等键**：`(tenant_id, source, alert_id)`

重复告警在事务提交后仍要调用幂等的 `Projector.Project`

## 数据类型

**金额表示**：
- `amount_minor int64` + `currency`
- 不用 float
- 不用 string 金额

## 身份标识

**会话与运行**：
- `thread_id` = `case_id`（一案一条会话）
- `run_id` 每次 `StartInvestigation` 新生成，绑定进度和审计

## 认证授权

**用户认证**：
- 用户 JWT 挂在 HTTP `http.Filter`

**委托 token**（Go 自己签发）：
- `sub`：用户
- `act=agent-sim`
- `aud=b221-agent`
- 带 `case_id` 和 `run_id`
- 有效期不超过 10 分钟

**Agent 门**：
- 独立 listener `:8100`

**重要约束**：
- uid 和 tenant 只从 token 取
- 工具入参里没有 uid 字段

## Agent 实现

**真 Python agent**：
- 不在本仓库

**本仓库代理**：
- `cmd/agent-sim`
