# M4 快速启动

## 一键测试

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore/221b-go

# 运行测试
chmod +x scripts/test_m4.sh
./scripts/test_m4.sh
```

## 手动步骤

### 1. 安装依赖
```bash
go get github.com/modelcontextprotocol/go-sdk@v1.7.0
go mod tidy
```

### 2. 编译检查
```bash
go build ./...
```

### 3. 运行测试

#### 委托Token测试
```bash
go test -v ./internal/authn/
```
应该看到：
- ✓ TestDelegation_ClaimsShape
- ✓ TestAgentDoor_NoToken
- ✓ TestAgentDoor_WrongAudience
- ✓ TestAgentDoor_Expired
- ✓ TestAgentDoor_UnknownActor

#### 证据闸门测试
```bash
go test -v ./internal/biz/copilot/
```
应该看到：
- ✓ TestGate_Uncited
- ✓ TestGate_AmountMismatch
- ✓ TestGate_AmountSumMatch
- ✓ TestGate_AcceptedTransitions
- ✓ TestGate_RejectedKeepsState
- ✓ TestGate_WrongState
- ✓ TestStart_ThreadIDIsCaseID
- ✓ TestStart_IdempotentActiveRun
- ✓ TestStart_AgentUnavailableCompensates

### 4. 全面测试
```bash
go test -race -count=1 ./...
```

## 常见问题

### Q: 编译失败 "undefined: memory.NewCaseRepo"
A: 检查`internal/data/memory/`目录是否有case.go文件，应该已经存在（M1完成）

### Q: 测试失败 "cannot find package copilot"
A: 运行 `go mod tidy` 更新依赖

### Q: MCP SDK安装失败
A: 不影响测试，当前使用的是简化实现

## 成功标志

所有测试通过后，你会看到：
```
ok      github.com/yourname/b221/internal/authn         0.XXXs
ok      github.com/yourname/b221/internal/biz/copilot   0.XXXs
```

## 下一步

测试通过后，可以：
1. 查看 M4_COMPLETION_REPORT.md 了解详细信息
2. 运行 `go run ./cmd/agent-sim` 测试agent模拟器
3. 继续 M5 状态机和四眼原则实现

## 快速验证脚本

```bash
#!/bin/bash
# 快速验证M4是否正常

echo "检查编译..."
go build ./internal/biz/copilot/... && echo "✓ Copilot编译通过" || exit 1
go build ./internal/mcphandler/... && echo "✓ MCPHandler编译通过" || exit 1
go build ./internal/authn/... && echo "✓ Authn编译通过" || exit 1
go build ./cmd/agent-sim && echo "✓ Agent-sim编译通过" || exit 1

echo ""
echo "运行核心测试..."
go test -run "TestDelegation_ClaimsShape" ./internal/authn/ && echo "✓ Token测试通过" || exit 1
go test -run "TestGate_AmountMismatch" ./internal/biz/copilot/ && echo "✓ Gate测试通过" || exit 1
go test -run "TestStart_ThreadIDIsCaseID" ./internal/biz/copilot/ && echo "✓ Copilot测试通过" || exit 1

echo ""
echo "✅ M4 核心功能验证通过！"
```
