# 测试规范 (Testing)

> 221b-go 测试名和剧本数据不得改

## 测试方案来源

**唯一来源**：仓库根 `opus-5.5-complete.md` 的「文件二」

## 测试函数命名

**严格规则**：
- 测试函数名与方案编号一字不差
- 不得改名
- 不得合并

## 测试数据

**业务数据**：
- 只用 `testdata/scenario_mule.json`

**确定性测试**：
- 时间用 `FixedClock`
- ID 用 `SeqIDGen`（`case-1`、`run-1`）

## 测试隔离

**不依赖外部服务**：
- **Kafka**：用 franz-go `kfake`
- **MCP**：用 `httptest`
- **Agent**：用 agent-sim 或 fake runner

## 门禁标准

**必须通过**：
```bash
go test -race -count=1 ./...
```

**覆盖率要求**：
- `internal/biz/...` 覆盖率不低于 80%

## TDD 流程

**开发顺序**：
1. 先写该里程碑的测试
2. 再写实现
