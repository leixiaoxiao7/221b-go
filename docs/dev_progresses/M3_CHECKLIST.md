# M3 执行清单 - 待做项

## 1️⃣ 编译验证 (需要你执行)

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore/221b-go
go build ./...
```

**预期结果**: 无错误

---

## 2️⃣ 测试执行 (需要你执行)

### 全部测试（含竞态检测）
```bash
go test -race -count=1 ./...
```

**预期结果**: 所有测试通过

### 仅 M3 测试
```bash
go test -v -run 'TestFeed_|TestWatch_|TestVerifyAudit' ./...
```

**预期结果**: T3-01 到 T3-11 全部通过

---

## 3️⃣ 文件清单

### 新增文件（6个）
- [x] `internal/biz/casefeed/hash.go` - 哈希计算
- [x] `internal/biz/casefeed/verify.go` - 审计验证
- [x] `internal/biz/casefeed/watch.go` - 流式观察
- [x] `internal/data/memory/events_test.go` - T3-01 ~ T3-04
- [x] `internal/biz/casefeed/watch_test.go` - T3-05 ~ T3-07
- [x] `internal/server/watch_test.go` - T3-08 ~ T3-11

### 修改文件（5个）
- [x] `internal/data/memory/events.go` - 加入哈希链 + 测试钩子
- [x] `internal/data/memory/store.go` - (无需改，Hub() 已存在)
- [x] `internal/service/investigation.go` - VerifyAudit + WatchCase RPC
- [x] `cmd/b221/main.go` - 装配新组件
- [x] `docs/PROGRESS.md` - 更新进度

### 新增文档
- [x] `M3_COMPLETION_SUMMARY.md` - 本文档

---

## 4️⃣ 核心功能检查表

### 哈希链 (Hash Chain)
- [x] 公式按 §5.2 实现
- [x] determinism: json.Marshal + binary.BigEndian + UTC
- [x] prevHash 链接验证
- [x] 第一个事件 prevHash = nil

### VerifyAudit
- [x] 重算所有事件哈希
- [x] 比对存储值
- [x] 返回 (ok, eventCount, brokenAtSeq)
- [x] 检测篡改 (T3-03)

### WatchCase
- [x] Subscribe → Replay → Dedup → Heartbeat → Lifetime
- [x] 按 seq 去重 (skip Seq <= lastSeq)
- [x] 临时事件 (Seq=0) 直接发送
- [x] 心跳定时发送
- [x] 生命周期限制

### 服务层
- [x] VerifyAudit RPC 处理
- [x] WatchCase RPC 处理
- [x] eventToProto 转换
- [x] 授权检查

### SSE 支持
- [x] Kratos v3 生成器包含 SSE 支持（已验证）
- [x] Content-Type: text/event-stream
- [x] data 行为有效的 CaseEvent JSON

---

## 5️⃣ 测试用例完整性

| 编号 | 测试函数 | 文件 | 状态 |
|------|---------|------|------|
| T3-01 | TestFeed_MonotonicSeq | events_test.go | ✅ |
| T3-02 | TestFeed_HashChainValid | events_test.go | ✅ |
| T3-03 | TestFeed_TamperDetected | events_test.go | ✅ |
| T3-04 | TestFeed_RollbackNoEvent | events_test.go | ✅ |
| T3-05 | TestWatch_ReplayAfterSeq | watch_test.go | ✅ |
| T3-06 | TestWatch_NoGapNoDup | watch_test.go | ✅ |
| T3-07 | TestWatch_EphemeralLiveOnly | watch_test.go | ✅ |
| T3-08 | TestWatch_Unauthorized | server/watch_test.go | ✅ |
| T3-09 | TestWatch_HeartbeatAndLifetime | server/watch_test.go | ✅ |
| T3-10 | TestWatch_SSEWire | server/watch_test.go | ✅ |
| T3-11 | TestVerifyAudit_HTTP | server/watch_test.go | ✅ |

---

## 6️⃣ 代码质量检查

```bash
# 检查编译
go build ./...

# 检查竞态条件
go test -race ./...

# 检查 lint（可选）
golangci-lint run ./internal/...

# 检查覆盖率
go test -cover ./internal/biz/... ./internal/data/memory/...
```

---

## 7️⃣ 手动验证（可选）

启动服务器查看 SSE 流：

```bash
# Terminal 1: 启动服务
B221_DEV_JWT_SECRET=dev go run ./cmd/b221 -conf ./configs

# Terminal 2: 获取 token
ALICE=$(go run ./cmd/devtoken -sub alice -roles analyst -tenant bank-hk-01)

# Terminal 3: 订阅事件流（-N 实时模式）
curl -N -H "Authorization: Bearer $ALICE" \
  'http://localhost:8000/v1/cases/case-1/events?after_seq=0'
```

预期看到：SSE 格式的事件流，每 15 秒一个心跳

---

## 8️⃣ 常见问题排查

### 编译失败
- 检查 go.mod 版本（应为 1.26.0）
- 检查导入路径（应为 `github.com/yourname/b221`）
- 运行 `go mod tidy`

### 测试失败
- 检查 testkit 是否完整（FixedClock, SeqIDGen, MintUserToken）
- 检查测试数据 testdata/scenario_mule.json 是否存在
- 运行 `go test -v` 查看详细输出

### 哈希不匹配
- 确保 at.UTC() 在哈希前转换
- 确保 json.Marshal 在持久化后（encoding/json 自动排序）
- 确保 seq 使用 binary.BigEndian

---

## ✅ 完成标志

当以下全部通过时，M3 即为完成：

```
✅ go build ./... 成功
✅ go test -race ./... 全部通过
✅ T3-01 ~ T3-11 测试全部通过
✅ PROGRESS.md 已更新
```

然后可以进行下一步：**M4 - Agent 门**

---

**当前状态**: 代码实现 100% | 待编译验证 | 待测试执行
