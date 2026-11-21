# 221b 调查白板（P0）

Vite + Vue 3 薄客户端，对接 `221b-go` HTTP API。规范见 `techs/221b调查白板前端.md`。

## 本地运行

```bash
# 终端 1 — API
cd 221b-go
export B221_DEV_JWT_SECRET=dev B221_DEV_LOGIN=1
go run ./cmd/b221 -conf ./configs

# 终端 2 — 前端
cd 221b-web
npm install
npm run dev
# 打开 http://127.0.0.1:5173
```

可选环境变量：`VITE_API_BASE`（默认 `http://127.0.0.1:8000`）。

未设置 `B221_DEV_LOGIN=1` 时，登录页使用「粘贴 JWT」：

```bash
cd 221b-go
export B221_DEV_JWT_SECRET=dev
go run ./cmd/devtoken -sub alice -roles analyst,mlro -tenant bank-hk-01
```

## 灌演示数据

1. 以 **Ingest** 身份登录 → 点击「灌一条演示告警」。
2. 切换 **Alice** → 左侧应出现案件列表（需 ingestor 先灌入）。

也可在终端用 curl（与 `testdata/scenario_mule.json` AL-1 一致）：

```bash
ING=$(go run ./cmd/devtoken -sub ingest -roles ingestor -tenant bank-hk-01)
curl -sS -X POST http://127.0.0.1:8000/v1/cases/ingest \
  -H "Authorization: Bearer $ING" -H 'Content-Type: application/json' \
  -d '{"alert":{"alert_id":"AL-1","tenant_id":"bank-hk-01","source":"payment_message","case_key":"HK001","subjects":[{"names":[{"text":"张伟","lang":"zh"}],"accounts":["HK001"]}],"txns":[{"txn_id":"t1","from_account":"HK001","to_account":"HK002","amount_minor":5000000,"currency":"HKD","booked_at":{"seconds":1773540000}}]}}'
```

## 四用户验收（§12 A1–A7）

| # | 操作 | 预期 |
|---|---|---|
| A1 | Alice 登录 | 顶栏 `alice @ bank-hk-01`，roles 含 analyst、mlro |
| A2 | Alice 打开列表第一案 | 中栏有证据；节点/边表格有数据或明确空状态 |
| A3 | 切换 Carol | 列表与 Alice 不同或为空；中/右栏已清空 |
| A4 | Carol 在「打开 case_id」填 Alice 的 case id | `403` / 无权查看；图区空白 |
| A5 | Ingest 登录 | 无 Search、无追踪资金按钮；可灌告警 |
| A6 | 再登 Alice | 无 Carol 残留错误与空图污染 |
| A7 | 登录页 | 显示「API 可达」（`/healthz` 无 token） |

### 待后续里程碑

- **A8**（Go M3）：`WatchCase` SSE，`text/event-stream` 续传 — 当前右栏显示「事件流尚未就绪」。
- **A9**（Go M5）：四眼批准 — 待后端 M5。

## Trace 时间字段

表单使用 RFC3339，请求体转为 protobuf `seconds`/`nanos`（与 `221b-go/README.md` curl 一致）。

## 不做

不连 LLM、不访问 `:8100` / `:7000`、不用 Pinia / UI 库 / Cytoscape（P2）。