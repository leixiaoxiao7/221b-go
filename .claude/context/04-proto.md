# Proto 定义规范

> 221b-go 只使用冻结的一份 proto

## Proto 文件

**唯一允许**：`api/b221/v1/investigation.proto`

**禁止**：
- 不要拆成 adler.proto
- 不要拆成 observation.proto  
- 不要拆成 radix.proto

## Package 配置

```protobuf
package b221.v1;

option go_package = "github.com/yourname/b221/api/b221/v1;v1";
```

## HTTP 路径规范

**路径风格**：
- 不用冒号动词
- 用 `/v1/cases/{case_id}/...`

**特殊RPC**：
- `WatchCase` 保持 server-streaming

## 冻结字段

**以 complete 文档 §5.1 为准**：
- 字段编号冻结
- 消息名冻结
- RPC 名冻结
- 不增删

**需要变更时**：
- 停止并说明
- 不直接改

## 代码生成

**修改后**：
1. 运行 `make api`
2. 不手改 `*.pb.go`
