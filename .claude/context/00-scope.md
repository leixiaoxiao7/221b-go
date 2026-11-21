# 开发范围 (Scope)

> Claude Code 开发 221b-go 项目时的范围和约束

## 规范唯一来源

**真实来源**：仓库根目录 `opus-5.5-complete.md`
- 「文件一」开发方案
- 「文件二」测试方案  
- 冲突时以 §5 冻结契约为准

**过时文档（不使用）**：
- `opus-5.5.md` 仅作背景
- `开发计划.md` 已废弃（旧版、依赖上级 `techs/`/`examples/`）

## 禁止实现的功能

complete 已删除，不得实现：
- 守恒过滤
- request_human  
- 实体合并
- 特征打分
- playbook
- 9 个 MCP 工具

## 里程碑开发原则

**一次只做一个里程碑（M0–M5）**：
- 未指定时必须停下问用户
- 不自行开下一阶段

**M0–M5 禁用技术栈**：
- PostgreSQL、pgx、Neo4j
- Keycloak、mTLS、SPIFFE、Redis  
- 银行 HTTP、前端
- Python、LangGraph、wire、Ent、MySQL

## 依赖管理规则

**只用 complete §3 白名单依赖**：

1. 先 `go get 模块@版本`
2. 用 `go doc` 核对 API
3. 不确定的 API 写最小实现标记 `// VERIFY:`

## 代码生成

**protobuf**：
- 生成的 `*.pb.go` 不手改
- 改 proto 后运行 `make api`

## 完成标准 (DoD)

该里程碑视为完成：
1. DoD 命令全绿
2. 贴出 `go test -race` 完整输出
3. 所有测试通过
