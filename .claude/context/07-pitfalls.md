# 常见坑点 (Pitfalls)

> complete 文档 §8 坑点

## 1. Kratos HTTP 超时

**正确**：配置 10 秒  
**错误**：默认 1 秒

## 2. 原生路由鉴权

**问题**：`Handle` 原生路由不经 middleware  
**方案**：鉴权用 Filter/Wrap

## 3. MCP Stateless

**要求**：`Stateless: true`（go-sdk ≥ v1.7）

## 4. Kafka 提交

**成功**：处理成功再提交  
**失败**：DLQ 失败则不提交

## 5. Memory TX 锁

**事务内**：repo 不再加锁  
**事件发布**：在提交并解锁后发布

## 6. 重复告警

**必须**：重复告警也要调用幂等 `Projector.Project`

## 7. 哈希链序列化

**payload**：用 json  
**时间**：`time.Time` 统一 UTC

## 8. Proto 生成

**禁止**：手改 `*.pb.go`  
**流程**：proto 改后 `make api`

## 9. Later 清单

**不实现** Later 清单内容
