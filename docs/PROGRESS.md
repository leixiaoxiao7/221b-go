# PROGRESS

| 里程碑 | 状态 | 备注 |
|--------|------|------|
| M0 | 完成 | 骨架：冻结 proto、手写 `newApp(http, grpc)`、`/healthz`、RPC 全部 Unimplemented |
| M1 | 完成 | 内存案件、投影、TraceFunds、radix、JWT；T1-01…T1-44（无 T1-27–29） |
| M2 | 完成 | kfake 摄入、alert-sim、Redpanda compose；T2-01…T2-10 |
| M3 | 未开始 | |
| M4 | 未开始 | |
| M5 | 未开始 | |

## M0 做了什么

- 模块改为 `github.com/yourname/b221`。删除 Todo、wire、MySQL/Redis 配置，以及 `internal/biz`、`internal/data`。
- `api/b221/v1/investigation.proto` 按 §5.1 写入。`make api` / `make config` 生成 stub，未手改 `*.pb.go`。
- `configs/config.yaml` 与 `internal/conf` 按 §5.5。`cmd/b221` 手写装配 HTTP `:8000` 与 gRPC `:9000`。超时来自配置（10s）。
- `srv.Route("/").GET("/healthz")` 返回 200。`InvestigationService` 嵌入 `UnimplementedInvestigationServer`。
- 测试 `TestHealthz`、`TestConfigEnvOverride`，以及 `scripts/check_gen.sh`。`Makefile` 去掉 wire，增加 `test`。

## 偏离

- `watch.max_lifetime` 写成 `1800s`，不是 §5.5 字面量 `30m`。protojson 的 Duration 只接受以 `s` 结尾的秒数字符串，`30m` 会让整份配置 `Scan` 失败。数值仍是 30 分钟。
- Go 保持 `1.25.7`（本机工具链，Kratos v3.0.0 声明 go 1.25）。§3 的 Go 1.26 是为 M2 的 franz-go，M0 未引入。
- `scripts/check_gen.sh` 使用 `git diff --exit-code -- .`。当前 git 根目录是上级 `llm_demo`，里面有与本仓库无关的已跟踪改动；221b-go 自身还没有任何已跟踪文件。限定到当前目录后，生成物二次 `make api` / `make config` 的内容哈希不变。
- `.github/workflows/go.yml` 仍是 Go `^1.20`，M0 未改。
- Dockerfile 入口改为 `./b221`，基础镜像仍是 `golang:1.25`。
- 不启动 `:8100` agent 门和 ingest。这两项目是 M2 / M4。配置里的 `server.agent`、`kafka`、`agent` 只被加载。

## VERIFY

无。`RegisterInvestigationHTTPServer` 没有 `ProposeFinding` 路由。`WatchCase` 的 HTTP 流类型是 gRPC `Investigation_WatchCaseServer` 的别名，嵌入 `UnimplementedInvestigationServer` 同时满足 HTTP 和 gRPC 接口。

## M1 做了什么

- `principal`、`model`、`errs`、`authz`、`casefeed` 接口、内存 `Store`（一把锁、撤销日志、提交解锁后再 `Hub.Publish`）。
- `adler.OpenOrAppend` / `Get` / `List`。校验失败不写库；重复告警提交后仍调用幂等 `Project`。
- 证据 summary 只有 source、主体数、交易数、doc id、`lang:text` 名字。
- observation 投影、同名候选、`link.suggested`、`GetGraph`、无金额守恒的 `TraceFunds`。
- radix fixture：`Search`、`AdoptHit`。`UNAVAILABLE_TRIGGER` 返回 `RADIX_UNAVAILABLE`。
- HTTP `Filter` 和 gRPC metadata 共用 HS256 用户 JWT。`/healthz` 不鉴权。
- `cmd/devtoken`：`-sub`、`-roles`、`-tenant`，只打印 token。

## M1 偏离

- casefeed 的 `Append` 只分配每个案件的 `Seq`。`PrevHash` / `Hash` 留空，§5.2 哈希公式留到 M3。
- 用户 JWT claims：`sub`、`tenant`、`roles`（字符串数组）、`aud=b221-api`、`exp`、HS256。`act` 和 `case_id` 对用户 token 为空。密钥是 `auth.dev_secret`。
- `AlertSeenRepo` 和 `CaseRepo` 都有 `Get`，所以 seen 日志是 `memory.Seen`，不是 `*Store` 上的方法。
- `NewInProcApp` 只监听 HTTP 和 gRPC。`:8100` agent 门仍不启动。
- Kratos v3 的 JSON codec 使用 `encoding/json`，README 里的时间因此写成 Timestamp 的 `seconds`。
- 未实现 copilot、WatchCase、SubmitReview、ApproveReview、VerifyAudit、StartInvestigation、ProposeFinding。它们继续返回 Unimplemented。
- M1 当时 Go 仍是 1.25.7。M2 为 franz-go 升到 1.26.0。没有新的 `// VERIFY:`。

最后验证命令：`go test -race -count=1 ./...`

## M2 做了什么

- `internal/server/ingest.go` 实现 Kratos `transport.Server`。`DisableAutoCommit` + `BlockRebalanceOnPoll`。每次 poll 后各 partition 并发、partition 内串行，整批结束后 `CommitUncommittedOffsets`，再 `AllowRebalance`。
- `AlertHandler.OpenOrAppend` 由 `*adler.Usecase` 实现。`kafka.enabled` 时 `cmd/b221` 把 ingest 和 HTTP、gRPC 挂进同一个 `kratos.App`。
- 解码失败或 `INVALID_ALERT` 不重试，原 key/value 写入 DLQ，header 为 `reason`、`orig_topic`、`orig_partition`、`orig_offset`。其它错误按 `100ms * 2^n` 再试 `max_retries` 次（首次之外）。
- `cmd/alert-sim` 只写 fixture 的 `alerts`。key 是 `tenant_id:case_key`，value 是 Alert 的 protojson。
- `deploy/docker-compose.yaml` 只有 Redpanda `v25.3.18`，对外端口 `19092`。`make demo-infra` 拉起它。
- 测试 T2-01…T2-10，全部走 kfake，不依赖 Docker。

## M2 偏离

- `go.mod` 升到 `go 1.26.0`。franz-go v1.22.3 要求 Go 1.26。Dockerfile 和 CI 的 Go 版本改成 1.26。
- `pkg/kfake` 是独立 module，不在主模块 zip 里。版本钉在 tag `v1.22.3` 的提交 `78bf4a9044b7`，即 `v0.0.0-20261109062130-78bf4a9044b7`。
- 未设置 `RecordDeliveryTimeout` 时用 10 秒。kgo 默认无限重试，DLQ 写失败就不会返回。
- 重试耗尽的 DLQ header `reason` 是 `HANDLER_FAILED`。这个字符串没有冻结；T2-06 只要求 DLQ 有一条。
- `WithSkipCommit` 只给 T2-07 用，模拟处理完但不提交就 Close。
- `Stop` 用 `CloseAllowingRebalance`。只 `Close` 时，poll 之后还没 `AllowRebalance` 会卡住。失败路径先 `AllowRebalance`，不提交。
- ingest 还 import 了 `biz/errs`，用来识别 `INVALID_ALERT`。

## VERIFY

- `go doc` 核对过 `BlockRebalanceOnPoll`、`CommitUncommittedOffsets`、`AllowRebalance`、`kfake.NewCluster`、`SeedTopics`、`ListenAddrs`。
- T2-09：kfake 默认不自动建 topic。只 seed `alerts.v1` 时，DLQ `ProduceSync` 失败，`Start` 返回错误，原 offset 未提交。没有使用 `ControlKey`，代码里没有 `// VERIFY:`。
- 本机没有跑 `make demo-infra`。

最后验证命令：`go test -race -count=1 ./...`
