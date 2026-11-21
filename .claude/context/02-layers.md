# 分层架构 (Layering)

> 221b-go 的分层、事务和查询边界

## 依赖方向

**唯一允许的依赖**：`server → service 或 mcphandler → biz ← data`

**禁止**：
- `biz` 不得 import `api/b221`
- `biz` 不得 import `internal/server`  
- `biz` 不得 import `internal/data`
- `biz` 不得 import Kratos transport

## 业务逻辑隔离

**唯一能改案件状态**：`biz/adler`

**copilot 写回**：必须调用 adler

**无依赖包**：observation 和 radix 不依赖其他 biz 包

## 内存事务

**Store 事务模型**：
- 一把 `sync.RWMutex`
- `InTx` 加写锁并把 tx 放进 ctx
- ctx 里已有 tx 时 repo 不再加锁

**事务失败**：
- 按撤销日志逆序回滚
- 丢弃事件

**事务成功**：
- 在释放锁之后再发布事件

## OpenOrAppend 流程

**校验阶段**：
- 先校验
- 失败返回 `INVALID_ALERT` 且无写入

**事务内**：
- seen 已存在则只记 ack
- 否则按 case_key 找未结案件或新建
- 写证据和事件
- 再 `seen.Put`

**事务提交后**：
- 重复与否都调用幂等 `Project`

## TraceFunds 规则

**约束条件**：
- 时间单调：下一跳 `BookedAt >=` 上一跳
- 路径内不成环
- 跳数、路径数、扩展次数有上限

**行为**：
- 去掉金额守恒过滤
- `to_account` 为空时每到一个节点输出一条路径
- **这不是资金归因证明**

## 错误处理

**筛查失败**：
- 返回稳定 reason
- 不当成未命中
- 对外 message 不带内部错误原文

## Kratos 配置

**HTTP 超时**：
- 从配置设为 10 秒
- 不用默认 1 秒

**原生路由**：
- `srv.Handle` 挂上的原生路由不经过 middleware
- 鉴权放在 Filter 或 Wrap
