# 221b Go 端设计 v2：Kratos 单体 + AI Agent 联动 + 白板预留

我先说结论：Grok 的初稿骨架没问题，可以留着用。它的"单工程、四扇门、biz 是圆心"都对。问题有两类：一类是会被面试官当场问住的业务漏洞，另一类是 2026 年框架和协议已经变了，初稿没跟上。下面先列要改的地方，再给完整设计、中间件选型、关键代码和二面 demo 剧本。

> 口径声明：下面是给面试 demo 用的方案，**不是 221b 的官方接口**。他们实际用哪家图库、怎么切服务，公开资料没写。面试时说"我的方案"，别说"你们是这样做的"。

---

## 0. 对初稿的 12 处修正

| # | 初稿的问题 | 为什么是问题 | 改成 |
|---|---|---|---|
| 1 | Kafka key = `case_id` | 银行发告警时案子还没立，**根本没有 case_id**。key 是生产者定的，它不可能知道我们的案号 | key = `tenant_id:case_key`（常是主账户）。同一主体的告警进同一 partition 保序，立案后再生成 case_id |
| 2 | 去重键只用 `alert_id` | 多家银行的 alert_id 会撞号 | 唯一键 `(tenant_id, source, alert_id)`，用 PG 唯一约束保证，不靠应用内的 map |
| 3 | 证据图严格按 `case_id` 隔离 | 钱骡网络本来就是**跨案**的：A 案的收款户可能是 B 案的出款户。完全隔开就发现不了团伙，而这正是 Observation 的卖点 | **硬隔离是 tenant**，同租户内一张实体图，"案件"是图上的一个视图（`case_member` 边）。遍历以案件为锚点，并且封顶。碰到别的案件时发 `link_suggested` 事件，由分析师决定是否并案，不自动合并 |
| 4 | 自己手写 `/mcp` JSON-RPC、`tools/list` | MCP 官方 Go SDK 已经成熟。v1.7.0（2026-07-28）支持新协议 `2026-07-28`：无状态、用 `server/discover` 取代 `initialize` 握手。手写会落后于规范 | 用 `github.com/modelcontextprotocol/go-sdk`，设 `Stateless: true`。Go 多副本可以直接水平扩，`mcp.AddTool` 泛型自动生成并校验 JSON Schema |
| 5 | 白板 SSE 只转发 agent 的文本片段，而且要手写 | Kratos v3 的 HTTP 生成器已经把 **server-streaming RPC 映射成 SSE**。另外，白板要的不只是 agent 文字，还有立案、图变化、状态迁移、签核 | 一条 proto RPC `WatchCase(stream CaseEvent)`：浏览器走 SSE，别的 Go 服务走 gRPC 流，契约只写一份。断线续传用 `after_seq` |
| 6 | 审计、outbox、白板推送各做各的 | 三份数据会对不上，也会被追问"哪份才是真相" | **一张 `case_events` 表三用**：它就是审计日志（只追加，带哈希链），也是 outbox（有 `published_at` 列），也是白板回放源（`seq`）。`cases` 表只是当前状态，和事件在同一事务里更新 |
| 7 | agent 写回 `risk_suggestion` 字符串 | 合规上最致命的一点：Go 没法验证 LLM 有没有编造 | 新增 `ProposeFinding`：每条结论（claim）必须挂 `EvidenceRef`。Go 逐条核对引用是否存在于本案，文中的金额是否和被引用的交易一致，不过就拒收并返回稳定 reason。**防幻觉的闸门放在 Go，不放在 prompt** |
| 8 | `SubmitReview` 一个人就能结案 | AML 要求四眼原则（maker-checker） | 状态机分成分析师提交和 MLRO 批准两步。提交人和批准人不能是同一个人，在 `biz` 里校验，失败返回 403 |
| 9 | `Amount string` | 金额必须精确，字符串又没法比较大小 | `amount_minor int64` 加 `currency`（ISO 4217），绝不用 float |
| 10 | `kafka-go` | 它对 rebalance 和按 partition 手动提交的控制弱 | 用 `franz-go`：`BlockRebalanceOnPoll` 加按 partition 并发、处理完再提交，语义清楚 |
| 11 | RabbitMQ 作为可选回执队列 | 11–50 人的初创团队，每多一个中间件就多一份运维 | 去掉。回执和下游通知走 outbox → Kafka `case.events` |
| 12 | Adler 同步调 Observation，图写失败就整体失败 | 告警可能被反复重投（毒消息）；而且图库不在 PG 事务里 | demo 里同步写内存。生产版改成"案件和事件同一事务提交 → relay 异步投影到图"，图投影按 txn_id 幂等。`EventBus` 接口第一天就定好，以后不改 biz |

---

## 1. 业务到系统的映射（对齐 AICI 五步）

初稿缺的是一句能把公司业务和代码模块串起来的话：

| AICI 管道（调研） | 本工程的模块 | Go 做什么 | LLM 能做什么 |
|---|---|---|---|
| ① 接入归一化 | `server/ingest` + `biz/adler` | Kafka 消费、去重、立案或并案、按 schema 归一 | 不参与 |
| ② 图数据库 | `biz/observation` | 建点建边、实体归并候选、三种封顶遍历 | 不参与 |
| ③ 人话变确定查询 | MCP 门 + `biz/copilot` | 只提供**模板化工具**（`trace_funds` 等），参数由 Go 校验并封顶 | 选工具、填参数 |
| ④ 检测打分 | `biz/observation/features` | 入出度、过手率、到制裁点的跳数、扇入扇出，全部确定性计算 | 不改分数 |
| ⑤ 结构化输出 | `biz/copilot` 证据闸门 + `biz/adler` 签核 | 校验每条 claim 的引用，四眼签核 | 写叙事，但每句都要挂证据 |
| （km_demo） | `biz/playbook`（可选） | 已发布的"问题 → 动作"权重图，MLRO 批准后才更新权重 | 只在已有问题 id 里选 |

面试时的一句话：**LLM 只出现在第 ③⑤ 步，而且两头都被 Go 卡住：进去的是模板参数，出来的是要过引用校验的 claim。**

---

## 2. 总体架构

```mermaid
flowchart TB
  subgraph ext[外部]
    bank[银行核心/筛查/KYC/报文]
    radixsrc[Radix 外源]
    fe[白板前端 React]
    py[Python Agent<br/>LangGraph + MCP Client]
  end

  subgraph go[一个 Kratos v3 进程: 221b]
    direction TB
    d1[HTTP 门 :8000<br/>OIDC JWT]
    d2[gRPC 门 :9000<br/>服务身份]
    d3[MCP 门 :8443<br/>mTLS + 委托 token]
    d4[Ingest 门<br/>Kafka 消费 Server]
    d5[Relay Server<br/>outbox 投递]
    svc[service: InvestigationService]
    mcph[mcp handler: 工具映射]
    subgraph biz[biz]
      adler[adler<br/>案件/证据/状态机/签核]
      obs[observation<br/>图/归并/遍历/特征]
      radix[radix<br/>外查]
      copilot[copilot<br/>agent run + 证据闸门]
      feed[casefeed<br/>事件流]
      playbook[playbook 可选]
    end
    data[data: PG / Graph / Kafka / Redis / Bank adapters / Agent client]
  end

  bank -->|key=tenant:case_key| kafka[(Kafka/Redpanda<br/>alerts.v1)]
  kafka --> d4
  fe -->|REST + SSE WatchCase| d1
  py -->|MCP tools| d3
  d1 --> svc
  d2 --> svc
  d3 --> mcph
  d4 --> adler
  svc --> adler & obs & radix & copilot & feed
  mcph --> copilot
  copilot --> adler & obs & radix
  d5 --> data
  data --> pg[(PostgreSQL<br/>cases + case_events)]
  data --> gdb[(Graph Store)]
  data -->|REST thread_id=case_id| py
  data --> radixsrc
  data --> bank
```

**一个进程、五个 server、一个 `kratos.App`**：HTTP、gRPC、MCP（独立监听端口，独立 TLS）、Ingest（Kafka 消费）、Relay（outbox 投递）。五者共享优雅退出。MCP 单独开端口是关键：**一扇门 = 一个 listener = 一条鉴权链**，物理上就不会把用户 JWT 那条链误挂到 agent 门上。

### 模块依赖规则

```text
server → service / mcphandler → biz ← data

biz 内部：
  copilot  → adler(写)、observation(读)、radix(读)      # agent 的用例层
  adler    → observation(UpsertFromAlert)、radix(读)、casefeed(Append)
  observation、radix、casefeed、playbook → 不依赖其他 biz 模块
唯一能改 Case 状态的是 adler。copilot 想写回，也只能调 adler.AttachFinding
```

---

## 3. 数据模型

<details>
<summary><b>3.1 PostgreSQL schema（点开）</b>：案件、事件（审计 + outbox + 回放）、去重</summary>

```sql
-- 当前状态投影；乐观锁 version
CREATE TABLE cases (
  tenant_id     text NOT NULL,
  case_id       text NOT NULL,
  case_key      text NOT NULL,              -- 并案键：主账户/主体
  state         text NOT NULL,              -- 见状态机
  version       bigint NOT NULL DEFAULT 1,
  risk_score    int,                        -- 规则/特征算出，LLM 不写
  assignee      text,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, case_id)
);
CREATE UNIQUE INDEX ux_cases_open_key ON cases(tenant_id, case_key)
  WHERE state NOT IN ('CLOSED_FP','CLOSED_STR');      -- 一个 key 同时只有一个未结案件

-- 幂等：至少一次投递的唯一保证
CREATE TABLE alerts_seen (
  tenant_id text, source text, alert_id text,
  case_id text NOT NULL, outcome text NOT NULL,       -- created / appended
  seen_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, source, alert_id)
);

-- 证据登记表：每条可引用对象都有稳定 id，闸门据此校验
CREATE TABLE evidence (
  tenant_id text, case_id text, evidence_id text,
  kind text NOT NULL,          -- alert / txn / hit / doc / screening / graph_path / feature
  ref_id text NOT NULL,        -- txn_id / hit source_id / doc sha256 ...
  summary jsonb NOT NULL,      -- 已脱敏摘要；不含银行原始报错
  status text NOT NULL,        -- ok / failed(reason) / adopted
  created_by text NOT NULL,    -- system / user:xx / agent:xx(on behalf of user:yy)
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, case_id, evidence_id)
);

-- ★ 一张表三用：审计 + outbox + 白板回放
CREATE TABLE case_events (
  seq           bigserial PRIMARY KEY,         -- 全局单调；SSE after_seq
  tenant_id     text NOT NULL,
  case_id       text NOT NULL,
  type          text NOT NULL,                 -- case.created, evidence.added, state.changed,
                                               -- graph.patched, finding.proposed, finding.rejected,
                                               -- review.submitted, review.approved, link.suggested ...
  actor_sub     text NOT NULL,                 -- 用户
  actor_act     text,                          -- 代理主体(agent)，双主体审计
  payload       jsonb NOT NULL,
  prev_hash     bytea,                         -- 每案哈希链，防篡改
  hash          bytea NOT NULL,
  published_at  timestamptz,                   -- outbox：relay 投递后回填
  created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ix_events_case ON case_events(tenant_id, case_id, seq);
CREATE INDEX ix_events_unpub ON case_events(seq) WHERE published_at IS NULL;

-- 只追加：应用角色没有 UPDATE/DELETE 权限（published_at 由 relay 角色单独授权）
REVOKE UPDATE, DELETE ON case_events FROM app_rw;

-- 租户硬隔离：行级安全，SET app.tenant_id 后生效
ALTER TABLE cases ENABLE ROW LEVEL SECURITY;
CREATE POLICY p_tenant ON cases USING (tenant_id = current_setting('app.tenant_id'));
```

`hash = sha256(prev_hash || type || payload || actor || created_at)`。再加一个 `GET /cases/{id}/audit:verify` 端点，现场演示篡改能被检出。面试官看到会很有感觉。

</details>

### 3.2 证据图（Observation）

| 点 `kind` | 业务含义 | 关键属性 |
|---|---|---|
| `subject` | 人、公司 | 规范名、各语言名变体、证件哈希（不存明文） |
| `account` | 银行账户、钱包 | 机构、币种、开户日 |
| `device` / `address` | 设备、地址 | 首次和末次出现时间 |
| `case` | 案件锚点 | case_id |

| 边 `kind` | 方向 | 必带属性 |
|---|---|---|
| `owns` | subject → account | 来源证据 id |
| `transacted` | account → account | `txn_id`（幂等键）、`amount_minor`、`currency`、`booked_at` |
| `same_device` | subject ↔ subject | device_id、时间 |
| `same_name_candidate` | subject ↔ subject | 相似度、语言对、规则名。**是候选，不自动合并** |
| `case_member` | case → 点 | 加入时间、来源告警 |

**实体归并放在 Go 里，而且是确定性的**：证件号、账号精确匹配就合并；中英音译（张伟 / ZHANG Wei / CHEUNG Wai）只建 `same_name_candidate` 边并附上依据，由分析师在白板上确认合并，合并本身也记一条事件。这正好对上 BOCHK 赛题里的"中英混合、简称、多语言实体"。

### 3.3 状态机（带四眼原则）

```mermaid
stateDiagram-v2
  [*] --> NEW: 立案
  NEW --> INVESTIGATING: StartInvestigation
  INVESTIGATING --> PENDING_REVIEW: agent 完成 / 分析师手动
  INVESTIGATING --> WAITING_HUMAN: agent interrupt(低置信/高危工具)
  WAITING_HUMAN --> INVESTIGATING: 分析师回应
  PENDING_REVIEW --> PENDING_APPROVAL: 分析师 SubmitReview(建议: STR/FP)
  PENDING_APPROVAL --> CLOSED_STR: MLRO 批准 (approver ≠ submitter)
  PENDING_APPROVAL --> CLOSED_FP: MLRO 批准
  PENDING_APPROVAL --> INVESTIGATING: MLRO 退回
  CLOSED_STR --> [*]
  CLOSED_FP --> [*]
```

每次迁移都是：`UPDATE cases SET state=?, version=version+1 WHERE version=?`，同一事务里 `INSERT case_events`。冲突时返回 `409 CASE_VERSION_CONFLICT`，调用方重读后再判断。

---

## 4. 契约（proto）

```text
api/221b/v1/
├── investigation.proto   # service Investigation（全部 RPC）
├── adler.proto           # Alert, Case, Evidence, Review, CaseEvent
├── observation.proto     # Node, Edge, Path, Graph, TraceQuery, Features
├── radix.proto           # SearchRequest, Hit
├── copilot.proto         # Finding, Claim, EvidenceRef, AgentRun
└── errors.proto          # ErrorReason 枚举
```

<details>
<summary><b>investigation.proto 的核心片段（点开）</b></summary>

```protobuf
syntax = "proto3";
package b221.v1;   // 包名不能以数字开头，用 b221
import "google/api/annotations.proto";
import "b221/v1/adler.proto";
import "b221/v1/observation.proto";
import "b221/v1/radix.proto";
import "b221/v1/copilot.proto";

service Investigation {
  // ---- Adler ----
  rpc OpenOrAppend(OpenOrAppendRequest) returns (CaseAck) {           // Ingest 门与测试用；HTTP 只对内
    option (google.api.http) = { post: "/v1/cases:ingest" body: "*" };
  }
  rpc ListCases(ListCasesRequest) returns (ListCasesResponse) {       // AIP-132: filter/order_by/page_token
    option (google.api.http) = { get: "/v1/cases" };
  }
  rpc GetCase(GetCaseRequest) returns (Case) {
    option (google.api.http) = { get: "/v1/cases/{case_id}" };
  }
  rpc AdoptHit(AdoptHitRequest) returns (Evidence) {                  // Radix 命中采纳进卷宗
    option (google.api.http) = { post: "/v1/cases/{case_id}/evidence:adopt" body: "*" };
  }
  rpc SubmitReview(SubmitReviewRequest) returns (Case) {              // 分析师 maker
    option (google.api.http) = { post: "/v1/cases/{case_id}:submitReview" body: "*" };
  }
  rpc ApproveReview(ApproveReviewRequest) returns (Case) {            // MLRO checker
    option (google.api.http) = { post: "/v1/cases/{case_id}:approve" body: "*" };
  }

  // ---- Observation ----
  rpc GetGraph(GetGraphRequest) returns (Graph) {                     // 邻域，封顶
    option (google.api.http) = { get: "/v1/cases/{case_id}/graph" };
  }
  rpc TraceFunds(TraceFundsRequest) returns (TraceFundsResponse) {    // 时间单调资金路径
    option (google.api.http) = { post: "/v1/cases/{case_id}/graph:traceFunds" body: "*" };
  }
  rpc ResolveEntities(ResolveEntitiesRequest) returns (Case) {        // 分析师确认 same_name 合并
    option (google.api.http) = { post: "/v1/cases/{case_id}/entities:resolve" body: "*" };
  }

  // ---- Radix ----
  rpc Search(SearchRequest) returns (SearchResult) {
    option (google.api.http) = { post: "/v1/radix:search" body: "*" };
  }

  // ---- Copilot（AI Co-Investigator 的 Go 侧）----
  rpc StartInvestigation(StartInvestigationRequest) returns (AgentRun) {
    option (google.api.http) = { post: "/v1/cases/{case_id}:investigate" body: "*" };
  }
  rpc ProposeFinding(ProposeFindingRequest) returns (FindingVerdict);  // 不挂 HTTP：只走 MCP 门 / gRPC

  // ---- 白板实时流：v3 生成器 HTTP 侧自动为 SSE，gRPC 侧为原生流 ----
  rpc WatchCase(WatchCaseRequest) returns (stream CaseEvent) {
    option (google.api.http) = { get: "/v1/cases/{case_id}:watch" };   // ?after_seq=123
  }
}
```

```protobuf
// copilot.proto —— 防幻觉契约
message EvidenceRef {
  enum Kind { KIND_UNSPECIFIED = 0; TXN = 1; NODE = 2; PATH = 3; HIT = 4; DOC = 5; EVIDENCE = 6; FEATURE = 7; }
  Kind kind = 1;
  string id  = 2;
}
message Claim {
  string text = 1;                       // 一句结论
  repeated EvidenceRef refs = 2;         // 至少 1 个
  string problem_id = 3;                 // 可选：playbook 问题节点
}
message Finding {
  string run_id = 1;
  string typology = 2;                   // LAYERING / MULE / STRUCTURING / SANCTION_PROXIMITY ...
  repeated Claim claims = 3;
  string report_draft_md = 4;            // STR 草稿；其中引用写成 [[TXN:t-123]] 等形式
}
message FindingVerdict {
  bool accepted = 1;
  repeated ClaimIssue issues = 2;        // 每条被拒 claim 的稳定原因，agent 据此自我修正
}
message ClaimIssue { int32 claim_index = 1; string reason = 2; string detail = 3; }
```

```protobuf
// errors.proto —— 稳定 reason，白板和 agent 都按 reason 分支
enum ErrorReason {
  ERROR_REASON_UNSPECIFIED = 0;
  CASE_NOT_FOUND = 1;            // 404
  CASE_VERSION_CONFLICT = 2;     // 409
  ILLEGAL_STATE_TRANSITION = 3;  // 409
  FOUR_EYES_VIOLATION = 4;       // 403
  FORBIDDEN_CASE = 5;            // 403
  QUERY_BUDGET_EXCEEDED = 6;     // 400：跳数/路径/时间窗超上限
  SCREENING_UNAVAILABLE = 7;     // 503：绝不降级成"未命中"
  RADIX_UNAVAILABLE = 8;         // 503
  CLAIM_UNCITED = 9;             // 422
  CLAIM_REF_NOT_IN_CASE = 10;    // 422
  CLAIM_AMOUNT_MISMATCH = 11;    // 422
}
```

</details>

---

## 5. 四条关键数据流

### 5.1 告警摄入（Ingest 门）

```mermaid
sequenceDiagram
  participant P as 银行/模拟器
  participant K as Kafka alerts.v1
  participant I as Ingest Server(franz-go)
  participant A as biz/adler
  participant PG as PostgreSQL
  P->>K: key=tenant:case_key, value=Alert(JSON)
  K->>I: Poll (BlockRebalanceOnPoll)
  par 每个 partition 一个 goroutine，partition 内串行
    I->>A: OpenOrAppend(alert)
    A->>PG: BEGIN; INSERT alerts_seen ON CONFLICT DO NOTHING
    alt 已见过
      A-->>I: 原 CaseAck（幂等）
    else 新告警
      A->>PG: 找未结案件 by case_key / 新建；INSERT evidence；UPDATE cases；INSERT case_events；COMMIT
      A-->>I: CaseAck{created|appended}
    end
  end
  I->>K: CommitRecords（处理成功的才提交）
  Note over I: 失败重试 3 次，写入 alerts.dlq.v1（带 reason）后提交原 offset
```

保序来自 Kafka："同 key → 同 partition → partition 内串行处理"。并发度等于 partition 数。如果单 partition 成了热点，再在 partition 内按 `hash(case_key)%N` 分子队列，提交时只提交连续完成的最大 offset（水位线）。这一点留着面试时讲，demo 里不做。

### 5.2 AI 调查回合（Go ↔ Agent 三通道）

```mermaid
sequenceDiagram
  participant FE as 白板
  participant G as Go(HTTP/MCP)
  participant AG as Python Agent
  FE->>G: POST :investigate (JWT, question?)
  G->>G: adler: NEW→INVESTIGATING；copilot 建 AgentRun；token exchange 签委托 token
  G->>AG: ① REST POST /runs {thread_id=case_id, run_id, delegated_token, playbook_version}
  AG-->>G: 202 Accepted
  loop LangGraph 节点
    AG->>G: ② MCP tools/call get_case_brief / trace_funds / radix_search (mTLS+委托token)
    G-->>AG: 已按用户权限裁剪 + 出参白名单的 JSON
    AG->>G: ③ POST /internal/v1/runs/{run_id}/events (AG-UI 风格: TEXT_DELTA, TOOL_CALL...)
    G-->>FE: WatchCase SSE（临时事件，不落审计）
  end
  AG->>G: MCP propose_finding(claims + refs)
  alt 引用核对不过
    G-->>AG: accepted=false, issues=[CLAIM_AMOUNT_MISMATCH@2]
    AG->>AG: 依据 issues 修正后重提
  else 通过
    G->>G: adler.AttachFinding → INVESTIGATING→PENDING_REVIEW（落 case_events）
    G-->>FE: SSE finding.accepted
  end
```

三个通道的方向和用途各不相同：

| 通道 | 方向 | 协议 | 认证 | 是否持久化 |
|---|---|---|---|---|
| ① 开工 | Go → Agent | REST | Go 服务身份（mTLS） | AgentRun 状态落 PG |
| ② 工具 | Agent → Go | MCP Streamable HTTP（Stateless） | mTLS 认 agent，委托 token 认用户 | 每次 tool call 落一条审计（参数摘要） |
| ③ 进度 | Agent → Go → 白板 | Agent 推给 Go，Go 用 SSE 推给白板 | mTLS + run_id 绑定 | 文本增量不落库（Redis Pub/Sub 跨副本分发）；tool 调用和 finding 落库 |

**为什么是 agent 把进度推给 Go，而不是 Go 拉 agent 的流**：Go 重启或扩缩容时不会丢流；浏览器永远只连 Go，不直连 agent；而且所有出站给浏览器的数据都过 Go 的裁剪层。

### 5.3 MCP 工具白名单

工具都是**用例级、模板化**的，不是把 RPC 一比一导出：

| tool | 入参（模型可填） | Go 封顶与校验 | 出参白名单 |
|---|---|---|---|
| `get_case_brief` | `case_id` | 归属校验 | 状态、主体（脱敏）、证据摘要和 id；不含原文件 |
| `expand_neighborhood` | `case_id, node_id, max_hops≤3` | 点数≤300，tenant 内 | 点和边的 id、kind、金额、时间 |
| `trace_funds` | `case_id, from_account, to_account?, window≤30d, min_amount, max_hops≤6` | 时间单调，路径数≤20，扩展节点≤5000 | 路径：节点 id 序列和每跳 txn_id |
| `shortest_link` | `case_id, a, b, edge_kinds[]` | 跳数≤6 | 一条路径 |
| `graph_features` | `case_id, node_ids[]≤50` | 确定性计算 | 入出度、过手率、到制裁点跳数等 |
| `radix_search` | `name, name_lang, id_no?, kinds[]` | kinds 白名单，超时 3s | 命中及 `source_id` |
| `list_playbook_actions` | `problem_id` | 只读已发布版本 | 动作及权重 |
| `propose_finding` | `Finding` | **证据闸门** | `FindingVerdict` |
| `request_human` | `question` | 状态切到 WAITING_HUMAN | ok |

uid 和 tenant **永远从委托 token 的 `sub` 和 claim 取**。入参里根本没有 uid 字段，模型想伪造也无处可填。

### 5.4 白板实时流

`WatchCase(case_id, after_seq)` 的实现：先从 `case_events` 补发 `seq > after_seq` 的持久事件，再订阅实时 hub（单副本时进程内，多副本时用 Redis Pub/Sub 或 PG `LISTEN/NOTIFY`）。agent 的 `TEXT_DELTA` 只走实时通道，不回放。断线重连带上最后一个 seq，前端零丢失。

事件类型直接就是前端的渲染指令：

| 事件 | 白板动作 |
|---|---|
| `graph.patched{nodes_added, edges_added}` | 增量画点和边，不用整图重拉 |
| `link.suggested{other_case_id, via_node}` | 跨案高亮："该账户出现在 C-0917" |
| `agent.text_delta` / `agent.tool_call` | Co-Investigator 侧栏打字效果和工具调用卡片 |
| `finding.accepted{claims[refs]}` | **点哪句话就在图上高亮对应的 txn 和路径**（杀手级交互） |
| `finding.rejected{issues}` | 让分析师看到 AI 被 Go 拦下的过程（建立信任） |
| `state.changed` / `review.*` | 状态条和签核面板 |

---

## 6. 中间件选型（"最适合"，而不是"最多"）

原则：**初创团队人少，每个组件都要回答"去掉它会怎样"。**

| 用途 | 选择 | Demo 版 | 生产候选 | 不选的理由 |
|---|---|---|---|---|
| 框架 | **Kratos v3**（2026-06 发布，Go 1.25） | 同 | 同 | 一份 proto 同时出 HTTP、gRPC 和 SSE，正好满足白板需求；JWT 和 OTel 在 contrib |
| 告警流 | **Kafka 协议** + `franz-go` | **Redpanda** 单二进制（兼容 Kafka API，docker 一行启动） | Kafka / MSK / Redpanda | RabbitMQ 不适合持续流和 lag 回放；NATS JetStream 可以，但银行对接生态还是 Kafka |
| 卷宗/审计/outbox | **PostgreSQL 16** + `pgx/v5` + `sqlc` | 内存实现 → PG | PG（RLS 做租户隔离） | Ent 会把审计 SQL 藏起来；合规代码要能逐行审阅 |
| 证据图 | `GraphStore` 接口 | **内存邻接表**（第一刀） | Neo4j 5（参数化 Cypher 模板），或 Apache AGE（少一个组件） | NebulaGraph 适合十亿级规模，但对小团队运维太重。**不说成 221b 用的就是哪家** |
| 实时分发 | 进程内 hub | 同 | Redis Pub/Sub（附带限流计数和 token jti 防重放） | Kafka 做浏览器扇出太重 |
| 名字检索/名单 | `NameMatcher` 接口 | Go 内规范化（拼音/粤拼/大小写/去空格）+ Jaro-Winkler | OpenSearch（ICU 和拼音分词） | 外部 Radix 源不在我们手里，本地只缓存制裁名单 |
| 文档 | 对象存储 | 本地目录 | S3 / MinIO，`doc_id = sha256` | 哈希即完整性证据 |
| 身份 | OIDC | 本地 HS256 签发器（仅 demo） | **Keycloak**：OIDC 加 RFC 8693 token exchange | 委托 token 有现成实现 |
| 服务身份 | mTLS | 自签 CA（`step-ca`） | SPIFFE/SPIRE | 不用长期静态 token |
| 可观测 | OTel（contrib/otel/v3）+ slog | stdout + Jaeger | Tempo/Prom/Grafana | `traceparent` 从 Go 传到 agent 再经 MCP 回 Go，一次调查一条 trace |
| 长流程 | outbox + LangGraph checkpointer | 同 | 同 | 不引入 Temporal：Go 侧只是状态机加投递，durable execution 已经在 agent 侧 |
| Agent 协议 | MCP 官方 go-sdk ≥ v1.7（`Stateless: true`） | 同 | 同 | 手写 JSON-RPC 会落后于 2026-07-28 规范 |
| 前端（以后） | React + **Sigma.js/Cytoscape.js**（大图 WebGL）+ 侧栏 | curl / 极简 HTML | 白板标注表 + 乐观锁；多人协作再上 Yjs | 进度事件按 AG-UI 风格命名，以后可以直接接 CopilotKit 一类组件 |

---

## 7. 鉴权：三扇门三条链

| 门 | listener | 链（请求方向） | 身份来源 |
|---|---|---|---|
| HTTP（白板） | `:8000` | `http.Filter(CORS)` → recovery → otel → logging → **jwt(contrib)** → tenant 注入 → validate | OIDC 用户 JWT |
| gRPC（内部） | `:9000` | recovery → otel → logging → 服务身份（mTLS SAN）→ validate | SPIFFE ID |
| MCP（agent） | `:8443` `RequireAndVerifyClientCert` | `net/http` 包装：mTLS SAN 白名单 → 委托 token（验 `aud`、`act`、`exp≤5min`、jti 防重放）→ per-user×agent×tool 限流 → go-sdk handler | `sub` = 用户，`act` = agent |

三扇门都一样：**认证在 middleware（401），归属和四眼在 biz（403），tenant 过滤在 data（RLS 兜底），出参裁剪在 handler。**

---

## 8. 目录

```text
221b/
├── api/b221/v1/*.proto                 # 契约唯一事实源
├── cmd/
│   ├── 221b/main.go + wire.go          # 一个 App：5 个 server
│   ├── alert-sim/                       # 往 Redpanda 灌剧本告警（含重复/乱序）
│   └── agent-sim/                       # 用 go-sdk MCP Client 跑剧本 agent（无 LLM、可进 CI）
├── configs/config.yaml
├── deploy/docker-compose.yaml           # redpanda, postgres, jaeger（neo4j 可选 profile）
├── internal/
│   ├── conf/
│   ├── server/
│   │   ├── http.go  grpc.go
│   │   ├── mcp.go                       # :8443 + go-sdk StreamableHTTPHandler
│   │   ├── ingest.go                    # kratos transport.Server（franz-go）
│   │   └── relay.go                     # outbox → Kafka case.events / 图投影
│   ├── service/investigation.go         # proto ↔ 领域
│   ├── mcphandler/tools.go              # tool JSON ↔ biz（白名单就在这）
│   ├── authn/                           # principal ctx、委托 token 校验
│   ├── biz/
│   │   ├── adler/       (case.go statemachine.go review.go)
│   │   ├── observation/ (graph.go trace.go resolve.go features.go)
│   │   ├── radix/
│   │   ├── copilot/     (run.go gate.go)
│   │   ├── casefeed/    (feed.go hub.go)
│   │   └── playbook/    (可选：km_demo 机制)
│   └── data/
│       ├── memory/                      # 第一刀：全部 repo 的内存实现
│       ├── pg/  (sqlc 生成 + tx.go)
│       ├── graph_neo4j.go               # 以后
│       ├── bank/ (bank_a.go bank_b.go)  # 一家一个，独立池与限流
│       ├── radix_client.go  radix_fixture.go
│       └── agent_client.go              # AgentRunner 的 REST 实现
└── test/e2e/                            # 剧本端到端：alert-sim + agent-sim
```

---

## 9. 关键代码（demo 里最值钱的五段）

<details>
<summary><b>① 时间单调的资金追踪（Observation 核心）</b></summary>

```go
package observation

type TraceQuery struct {
	TenantID, CaseID string
	From, To         string    // To 可空：开放式追踪
	Since, Until     time.Time // 时间窗
	MinAmountMinor   int64
	Currency         string
	MaxHops          int
	MaxPaths         int
	// 分层特征：下一跳金额不超过上一跳 *(1+Tolerance)，钱"越分越少"
	ConservationTolerance float64
}

type Hop struct {
	From, To, TxnID string
	AmountMinor     int64
	BookedAt        time.Time
}
type Path struct{ Hops []Hop }

const (
	hardMaxHops   = 6
	hardMaxPaths  = 20
	hardMaxExpand = 5000 // 防爆：总扩展次数预算
	hardMaxWindow = 30 * 24 * time.Hour
)

// EdgeRepo 由 data 实现：内存邻接表 / Neo4j 参数化 Cypher，按 (account, booked_at) 有索引
type EdgeRepo interface {
	OutTransacted(ctx context.Context, tenantID, account string, after, until time.Time,
		minAmount int64, currency string, limit int) ([]Hop, error)
}

func (u *Usecase) TraceFunds(ctx context.Context, q TraceQuery) ([]Path, error) {
	if err := clamp(&q); err != nil {
		return nil, err // QUERY_BUDGET_EXCEEDED
	}
	if err := u.authz.CanReadCase(ctx, q.TenantID, q.CaseID); err != nil {
		return nil, err // FORBIDDEN_CASE
	}
	var (
		out    []Path
		budget = hardMaxExpand
		onPath = map[string]bool{q.From: true}
	)
	var dfs func(acct string, after time.Time, lastAmt int64, hops []Hop) error
	dfs = func(acct string, after time.Time, lastAmt int64, hops []Hop) error {
		if len(out) >= q.MaxPaths || budget <= 0 {
			return nil
		}
		if len(hops) > 0 && (q.To == "" || acct == q.To) {
			out = append(out, Path{Hops: slices.Clone(hops)})
			if q.To != "" {
				return nil
			}
		}
		if len(hops) >= q.MaxHops {
			return nil
		}
		next, err := u.edges.OutTransacted(ctx, q.TenantID, acct, after, q.Until,
			q.MinAmountMinor, q.Currency, 50)
		if err != nil {
			return err
		}
		for _, h := range next {
			budget--
			if onPath[h.To] { // 路径内不成环（环单独由 features 检测"对倒"）
				continue
			}
			if lastAmt > 0 && q.ConservationTolerance > 0 &&
				float64(h.AmountMinor) > float64(lastAmt)*(1+q.ConservationTolerance) {
				continue
			}
			onPath[h.To] = true
			err := dfs(h.To, h.BookedAt, h.AmountMinor, append(hops, h)) // 时间单调：after=本跳时间
			delete(onPath, h.To)
			if err != nil {
				return err
			}
		}
		return nil
	}
	if err := dfs(q.From, q.Since, 0, nil); err != nil {
		return nil, err
	}
	return out, nil
}
```

面试时要讲的三点：**最短路径不等于资金真实走向**（必须时间单调）；**封顶有三层**（跳数、路径数、扩展预算）；**查询下推到 repo**（时间和金额过滤在存储层完成，换成图库时变成参数化 Cypher 模板，模型永远碰不到查询语句）。

</details>

<details>
<summary><b>② 证据闸门（Copilot：防幻觉放在 Go）</b></summary>

```go
package copilot

var amountRe = regexp.MustCompile(`(?i)\b(HKD|USD|CNY|RMB|THB)\s?([\d,]+(?:\.\d{1,2})?)`)

type Registry interface { // 由 adler/observation 提供：本案所有可引用对象
	Lookup(ctx context.Context, tenantID, caseID string, ref EvidenceRef) (RefFacts, bool, error)
}
type RefFacts struct {
	AmountsMinor map[string][]int64 // currency -> 本对象涉及的金额（txn 一条，path 多条）
}

func (g *Gate) Check(ctx context.Context, tenantID, caseID string, f Finding) Verdict {
	var issues []ClaimIssue
	for i, c := range f.Claims {
		if len(c.Refs) == 0 {
			issues = append(issues, ClaimIssue{i, "CLAIM_UNCITED", ""})
			continue
		}
		cited := map[string][]int64{}
		for _, r := range c.Refs {
			facts, ok, err := g.reg.Lookup(ctx, tenantID, caseID, r)
			if err != nil || !ok {
				issues = append(issues, ClaimIssue{i, "CLAIM_REF_NOT_IN_CASE", r.Kind.String() + ":" + r.ID})
				continue
			}
			for cur, as := range facts.AmountsMinor {
				cited[cur] = append(cited[cur], as...)
			}
		}
		// 文中出现的每个金额，必须等于某个被引用对象的金额（或其合计）
		for _, m := range amountRe.FindAllStringSubmatch(c.Text, -1) {
			cur, amt := normCurrency(m[1]), parseMinor(m[2])
			if !matchesAnyOrSum(cited[cur], amt) {
				issues = append(issues, ClaimIssue{i, "CLAIM_AMOUNT_MISMATCH", m[0]})
			}
		}
	}
	return Verdict{Accepted: len(issues) == 0, Issues: issues}
}
```

演示时让 agent-sim 故意提交一句"A 向 B 转了 HKD 80,000"，实际交易是 50,000，现场被拒，然后 agent 修正后重提。**这一幕最能打动做合规 AI 的面试官。** 要说清这只是第一道确定性闸门，不能证明叙事整体为真，最终仍由分析师和 MLRO 签核。

</details>

<details>
<summary><b>③ MCP 门：独立端口 + 官方 go-sdk + 双主体</b></summary>

```go
package server

func NewMCPServer(c *conf.Server, tools *mcphandler.Tools, v *authn.DelegationVerifier) *khttp.Server {
	ms := mcp.NewServer(&mcp.Implementation{Name: "221b-investigation", Version: "v1"}, nil)
	tools.Register(ms) // 白名单只在这一处登记

	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return ms },
		&mcp.StreamableHTTPOptions{Stateless: true}) // 2026-07-28 协议要求；多副本无会话粘滞

	srv := khttp.NewServer(
		khttp.Address(c.Mcp.Addr),
		khttp.TLSConfig(mtlsConfig(c.Mcp)), // tls.RequireAndVerifyClientCert
	)
	srv.Handle("/mcp", v.Wrap(h)) // 这条门自己的链：SAN 白名单 → 委托 token → 限流
	return srv
}
```

```go
package mcphandler

type TraceIn struct {
	CaseID      string `json:"case_id" jsonschema:"case id from get_case_brief"`
	FromAccount string `json:"from_account"`
	ToAccount   string `json:"to_account,omitempty"`
	WindowDays  int    `json:"window_days" jsonschema:"1-30"`
	MinAmount   string `json:"min_amount" jsonschema:"decimal string, e.g. 10000"`
	MaxHops     int    `json:"max_hops" jsonschema:"1-6"`
	// 注意：没有 uid / tenant 字段 —— 模型无处伪造
}
type TraceOut struct {
	Paths []PathDTO `json:"paths"` // 出参白名单：节点 id + 每跳 txn_id/金额/时间
}

func (t *Tools) Register(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "trace_funds",
		Description: "Trace time-ordered fund flows from an account within a case. Bounded.",
	}, t.traceFunds)
	// get_case_brief, expand_neighborhood, radix_search, propose_finding, request_human ...
}

func (t *Tools) traceFunds(ctx context.Context, _ *mcp.CallToolRequest, in TraceIn) (*mcp.CallToolResult, TraceOut, error) {
	p := authn.MustPrincipal(ctx) // sub=用户, act=agent, tenant 来自委托 token
	paths, err := t.obs.TraceFunds(ctx, observation.TraceQuery{
		TenantID: p.Tenant, CaseID: in.CaseID, From: in.FromAccount, To: in.ToAccount,
		Since: time.Now().AddDate(0, 0, -in.WindowDays), Until: time.Now(),
		MinAmountMinor: mustMinor(in.MinAmount), MaxHops: in.MaxHops, MaxPaths: 20,
	})
	t.audit.ToolCalled(ctx, p, "trace_funds", digest(in), err) // 双主体审计
	if err != nil {
		return nil, TraceOut{}, toToolError(err) // 只返回稳定 reason
	}
	return nil, TraceOut{Paths: toDTO(paths)}, nil
}
```

</details>

<details>
<summary><b>④ Ingest：Kafka 消费实现为 Kratos transport.Server</b></summary>

```go
package server

type Ingest struct {
	cl    *kgo.Client
	adler *adler.Usecase
	dlq   string
	log   *slog.Logger
	done  chan struct{}
}

func NewIngest(c *conf.Kafka, uc *adler.Usecase, log *slog.Logger) (*Ingest, error) {
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(c.Brokers...),
		kgo.ConsumerGroup(c.Group),
		kgo.ConsumeTopics(c.AlertTopic),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(), // 处理完一轮再允许 rebalance，避免重复与乱序
	)
	return &Ingest{cl: cl, adler: uc, dlq: c.DLQTopic, log: log, done: make(chan struct{})}, err
}

func (s *Ingest) Start(ctx context.Context) error {
	defer close(s.done)
	for {
		fs := s.cl.PollFetches(ctx)
		if fs.IsClientClosed() || ctx.Err() != nil {
			return nil
		}
		var wg sync.WaitGroup
		fs.EachPartition(func(p kgo.FetchTopicPartition) { // partition 间并发
			wg.Add(1)
			go func() {
				defer wg.Done()
				for _, r := range p.Records { // partition 内串行 = 同 case_key 有序
					s.handle(ctx, r)
				}
			}()
		})
		wg.Wait()
		if err := s.cl.CommitUncommittedOffsets(ctx); err != nil {
			s.log.ErrorContext(ctx, "commit failed", "err", err)
		}
		s.cl.AllowRebalance()
	}
}

func (s *Ingest) handle(ctx context.Context, r *kgo.Record) {
	alert, err := decodeAlert(r.Value)
	for attempt := 0; err == nil && attempt < 3; attempt++ {
		if _, err = s.adler.OpenOrAppend(ctx, alert); err == nil || !retryable(err) {
			break
		}
		time.Sleep(backoff(attempt))
	}
	if err != nil { // 毒消息：进 DLQ，主流程继续；成功写入 DLQ 后，原 offset 随本轮提交
		s.cl.ProduceSync(ctx, &kgo.Record{Topic: s.dlq, Key: r.Key, Value: r.Value,
			Headers: []kgo.RecordHeader{{Key: "reason", Value: []byte(reasonOf(err))}}})
	}
}

func (s *Ingest) Stop(ctx context.Context) error { s.cl.Close(); <-s.done; return nil }
```

</details>

<details>
<summary><b>⑤ OpenOrAppend：一个事务里完成去重、立案或并案、证据、事件</b></summary>

```go
func (u *Usecase) OpenOrAppend(ctx context.Context, a Alert) (CaseAck, error) {
	var ack CaseAck
	err := u.tx.InTx(ctx, a.TenantID, func(ctx context.Context) error { // SET app.tenant_id → RLS
		if prev, seen, err := u.seen.Claim(ctx, a.TenantID, a.Source, a.AlertID); err != nil || seen {
			ack = prev
			return err // 幂等：返回第一次的结果
		}
		c, created, err := u.cases.FindOpenByKeyForUpdate(ctx, a.TenantID, a.CaseKey)
		if err != nil {
			return err
		}
		if c == nil {
			c, created = NewCase(a), true
		}
		ev := EvidenceFromAlert(a) // 脱敏摘要，不含原始报文
		evt := []Event{{Type: "evidence.added", Payload: ev}}
		if created {
			evt = append([]Event{{Type: "case.created", Payload: c.Brief()}}, evt...)
		}
		if err := u.cases.Save(ctx, c, ev); err != nil { // 乐观锁
			return err
		}
		if err := u.feed.Append(ctx, c.ID, actorSystem, evt...); err != nil { // 同事务：审计 + outbox
			return err
		}
		ack = CaseAck{CaseID: c.ID, Outcome: outcome(created)}
		return u.seen.Bind(ctx, a.TenantID, a.Source, a.AlertID, ack)
	})
	if err != nil {
		return CaseAck{}, err
	}
	// 图投影：demo 里同步（内存），生产由 relay 消费 evidence.added 异步、按 txn_id 幂等写入
	u.projector.AfterCommit(ctx, a, ack.CaseID)
	return ack, nil
}
```

</details>

---

## 10. 二面 Demo 剧本（约 8 分钟）

**场景**（贴合 BOCHK 赛题和钱骡业务）：一条中英混合的跨境付款报文，触发"张伟 / ZHANG Wei"的告警。资金在 40 分钟内经 A→B→C→D 分层拆分，其中 C 的户主在 Radix fixture 里和一家受制裁公司有股权关联；D 账户还出现在另一个旧案 C-0917 里。

| 步 | 操作 | 观众看到什么 | 证明了什么 |
|---|---|---|---|
| 1 | `alert-sim` 灌入 4 条告警，其中 1 条重复、2 条同 case_key | 1 个 created、1 个 appended，重复那条被忽略；SSE 流同步刷出事件 | 幂等、保序、并案 |
| 2 | `GET /graph`，`same_name_candidate` 边 | 张伟和 ZHANG Wei 是候选边，附相似度，**没有被自动合并** | 多语言实体归并，可解释 |
| 3 | SSE 出现 `link.suggested` | D 账户关联到 C-0917 | 跨案团伙发现 |
| 4 | `POST :investigate`，agent-sim（或真 LangGraph）开跑 | SSE 显示 tool_call 卡片：trace_funds 返回时间单调的路径和 txn_id | MCP、模板化查询、封顶 |
| 5 | agent 提交含错误金额的 finding | `finding.rejected: CLAIM_AMOUNT_MISMATCH`；agent 修正后 `accepted` | **防幻觉在 Go** |
| 6 | 改 agent 的 MCP 调用参数，试图塞入 `uid=admin` / 换一个 `aud` | schema 拒绝 / 401 | 双主体、confused deputy 防护 |
| 7 | 分析师 Alice 提交，Alice 自己再批准 | `403 FOUR_EYES_VIOLATION`；换 MLRO Bob 批准后 CLOSED_STR | 合规四眼 |
| 8 | 手动 `UPDATE` 改一条事件后调 `audit:verify` | 哈希链断裂位置被指出 | 审计不可篡改 |
| 9 | Jaeger 打开一条 trace | Go → agent → MCP → Go，一条链路串起来 | 可观测 |

`agent-sim` 是 Go 写的剧本化 MCP Client，**不依赖 LLM，保证现场 100% 可复现，也能进 CI**。有余力再用 Python LangGraph 和真模型跑同一剧本作为加分项（初稿说 Python 不在本仓库，这点保持不变）。

---

## 11. 开发顺序（每步可演示、可测试）

| 阶段 | 内容 | 验收（测试名即口径） |
|---|---|---|
| **S1**（1.5 天） | proto、内存 repo、adler、observation（TraceFunds）、HTTP/gRPC | `TestDuplicateAlertIdempotent`、`TestSameKeyAppended`、`TestTraceMonotonicTime`、`TestTraceBudgetClamped` |
| **S2**（1 天） | Redpanda + Ingest + DLQ + alert-sim | `TestOrderingPerKeyUnderShuffle`、`TestPoisonToDLQ` |
| **S3**（1 天） | casefeed + WatchCase SSE（after_seq 续传） | `TestWatchResumeNoGap` |
| **S4**（1.5 天） | MCP 门（go-sdk）+ copilot 闸门 + agent-sim | `TestToolsListWhitelistOnly`、`TestClaimAmountMismatchRejected`、`TestUIDFromTokenNotArgs` |
| **S5**（1 天） | 状态机 + 四眼 + 审计哈希链 | `TestFourEyes`、`TestAuditChainTamperDetected` |
| S6（以后） | PG + outbox relay；银行 adapter 舱壁；Neo4j；Keycloak token exchange；前端 | `TestTxRollbackNoEvent`、`TestBankATimeoutDoesNotBlockB` |

时间紧的话，S1、S4、S5 是核心，Kafka 可以先用测试里的有序 channel 代替。

---

<details>
<summary><b>12. 面试官大概率会追问的 8 个问题和答法</b></summary>

1. **为什么不拆微服务？** 11–50 人的团队，案件、图、外查共享同一个事务边界和同一套授权，拆开就要做分布式事务和 N 份鉴权。模块边界已经由 `biz` 的依赖规则锁死，将来按模块拆进程，只需要把接口换成 gRPC client。
2. **图库挂了怎么办？** 卷宗和事件在 PG，图是投影。图库恢复后由 relay 从 `case_events` 重放重建，按 txn_id 幂等。
3. **agent 死循环狂调工具？** 三维限流（user×agent×tool）、每个 run 的工具调用预算、扩展节点预算；超出后切到 `WAITING_HUMAN`。
4. **为什么不让 LLM 直接写 Cypher？** 不可审计、不可封顶、有注入风险。模板加参数既能对上 AICI 第 3 步"受约束的翻译"，也满足监管的可复现要求。
5. **筛查超时算不算未命中？** 绝不算。返回 `SCREENING_UNAVAILABLE`，写一条 failed 证据，判断还给人。
6. **跨案关联会不会越权？** tenant 是硬隔离（RLS）；`link.suggested` 只透露"另一案存在且经由某节点"，看不看得到那个案子的内容，由 biz 按用户权限决定。
7. **SSE 在多副本之后怎么办？** 持久事件可以从 PG 回放，实时增量走 Redis Pub/Sub，所以浏览器连到哪个副本都行。
8. **km_demo 怎么接？** `biz/playbook` 只用来给下一步动作排序。权重只在 MLRO 批准时同事务更新并写审计；在途案件锁定开案时的 playbook 版本，避免审计对不上。权重绝不当风险分。

</details>

---

### 最后提醒

- 这几处已核实，可以放心讲：Kratos v3.0.0 于 2026-06-26 发布，HTTP server-streaming 会生成 SSE，JWT 在 contrib；MCP go-sdk v1.7.0 支持 `2026-07-28` 协议，并要求 `Stateless: true`。
- franz-go 的 API（`BlockRebalanceOnPoll`、`CommitUncommittedOffsets`）和 go-sdk 的 `AddTool` 签名，写代码前对一遍当前版本的 godoc。
- 再强调一次：这是"我的方案"，不说成 221b 的内部实现。

如果你愿意，下一步我可以直接把 S1 的可运行代码（proto、内存 repo、TraceFunds、测试）生成出来。