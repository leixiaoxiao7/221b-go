# b221-go（221b 调查工作台 — Go 端）

单 Kratos 进程：`cmd/b221`。真 Agent 用 `cmd/agent-sim`（Go 剧本），不是 Python。

**开始开发前读：** `AGENTS.md` → `opus-5.5-complete.md` → `.cursor/rules/`。

| 文件 | 用途 |
|---|---|
| `opus-5.5-complete.md` | Grok/Cursor 执行规范（必） |
| `opus-5.5.md` | 设计背景与 demo 剧本 |
| `gpt-6.1-sol.md` | 参考，不要与 complete 混用 |
| `开发计划.md` | 已过时，仅供对照 |

测试与剧本数据在 complete「文件二」；落地后放 `testdata/scenario_mule.json`。

## 立案和资金追踪

在仓库根目录启动。默认密钥是 `dev-only-change-me`，也可以先 `export B221_DEV_JWT_SECRET=...`。

```bash
go run ./cmd/b221 -conf ./configs
```

另开一个终端签发 token。用户 JWT 的 `aud` 是 `b221-api`，角色放在 `roles` 里。

```bash
ING=$(go run ./cmd/devtoken -sub ing -roles ingestor -tenant bank-hk-01)
ALICE=$(go run ./cmd/devtoken -sub alice -roles analyst -tenant bank-hk-01)
```

立案。Kratos 这版 JSON 编解码走 `encoding/json`，时间是 protobuf Timestamp 的 `seconds`。下面这笔是 2026-03-15 10:00 +08。

```bash
curl -sS -X POST http://127.0.0.1:8000/v1/cases/ingest \
  -H "Authorization: Bearer $ING" -H 'Content-Type: application/json' \
  -d '{"alert":{"alert_id":"AL-1","tenant_id":"bank-hk-01","source":"payment_message","case_key":"HK001","subjects":[{"names":[{"text":"张伟","lang":"zh"},{"text":"ZHANG Wei","lang":"en"}],"accounts":["HK001"]}],"txns":[{"txn_id":"t1","from_account":"HK001","to_account":"HK002","amount_minor":5000000,"currency":"HKD","booked_at":{"seconds":1773540000}}]}}'
```

响应里的 `case_id` 填到下面的路径。生产环境的 id 是 `case-` 加 UUID。

```bash
curl -sS -X POST http://127.0.0.1:8000/v1/cases/CASE_ID/trace \
  -H "Authorization: Bearer $ALICE" -H 'Content-Type: application/json' \
  -d '{"from_account":"HK001","to_account":"HK002","since":{"seconds":1773532800},"until":{"seconds":1773619200}}'
```

`/healthz` 不需要 token。没有 ingestor 角色调用立案会返回 403 `ROLE_REQUIRED`。

## Kafka 摄入

本地只起 Redpanda，Kafka 对外端口是 `19092`。`configs/config.yaml` 里 `kafka.enabled` 默认是 `false`。改成 `true` 后，`cmd/b221` 和 HTTP、gRPC 在同一个进程里消费 `alerts.v1`（消费组 `b221-ingest`）。解不开的消息和重试耗尽的消息写入 `alerts.dlq.v1`。

```bash
make demo-infra
go run ./cmd/alert-sim
# 另一个终端。先把 configs/config.yaml 的 kafka.enabled 改成 true
go run ./cmd/b221 -conf ./configs
```

`alert-sim` 读 `testdata/scenario_mule.json` 的 `alerts`，key 是 `tenant_id:case_key`，value 是 `b221.v1.Alert` 的 protojson。`-brokers` 默认 `127.0.0.1:19092`，`-topic` 默认 `alerts.v1`。
