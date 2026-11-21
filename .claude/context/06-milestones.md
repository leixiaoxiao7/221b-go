# 里程碑清单 (Milestones)

> 一次只做一个里程碑 M0–M5

## 开发原则

从 `opus-5.5-complete.md` §6 复制 prompt

**不要一次跨多个 M**

## 里程碑交付

| M | 交付要点 |
|---|----------|
| **M0** | kratos-layout 改造、§5.1 proto、无业务、T0-* |
| **M1** | 内存 store、adler/observation/radix、TraceFunds、T1-* |
| **M2** | ingest、kfake/Redpanda、alert-sim、T2-* |
| **M3** | casefeed 哈希链、WatchCase SSE、T3-* |
| **M4** | MCP go-sdk Stateless、agent 门、闸门、agent-sim、T4-* |
| **M5** | 四眼、make demo、T5-* |

## Later 清单

**M6/M7** 在 complete 标为 Later

**禁止提前实现**

## Definition of Done

**每个里程碑 DoD**：

```bash
go test -race -count=1 ./...
```

- 全绿
- 该段测试名全部存在
