我把方案改成了两份可以直接交给 Grok 4.7 的文档：

- **《开发方案》**：先锁死所有需要拍板的决定，再把工作拆成 6 个里程碑，每个都配一段可以直接复制的 prompt。
- **《测试方案》**：一份共用的剧本数据，加上每个里程碑的测试用例（测试名、前置条件、操作、期望结果），以及从需求到测试的对照表。

Grok 指出的五个缺口都补上了：工程锚点、要拍板的细节、版本锁定、按阶段喂、Python 的边界。另外我对照最新资料核了一遍版本（日期是 2026-11）。

> **独立工作区（只打开本仓库）**：下文「文件一 / 文件二」暂未拆成 `docs/开发方案.md` 与 `docs/测试方案.md` 时，以**本单文件**为规范；`.cursor/rules/` 与 `AGENTS.md` 优先。§0.1 里的规范路径在拆分前应读作「本文件对应章节」。`testdata/scenario_mule.json` 已在仓库根。

---

# 文件一：`docs/开发方案.md`（Grok 执行版 v3）

## 0. 怎么用

1. 把下面两份文档放进仓库的 `docs/`。
2. 每次对话先贴 **§0.1 总规则**，再贴**一个**里程碑的 prompt（§6）。
3. Grok 交付后，你本地跑 DoD 命令，全部通过再进下一个里程碑。
4. 全程大约 5 个工作日：M0 0.5 天，M1 1.5 天，M2 0.5 天，M3 0.5 天，M4 1.5 天，M5 0.5 天。

### 0.1 总规则（每次都贴给 Grok）

```text
你是 221b-go 仓库的唯一开发者。规范 = docs/开发方案.md + docs/测试方案.md，两者冲突时以开发方案的「冻结契约」为准。
1. 一次只做我指定的里程碑。不实现「Later」清单里的任何东西（PG、Neo4j、Keycloak、mTLS、Python、前端）。
2. 冻结契约（§5）的名字、字段、函数签名不得改。确实需要改时，先停下来说明原因，不要自行改。
3. 只用 §3 白名单里的依赖。先 `go get 模块@版本`，再用 `go doc` 核对 API，然后才写代码。拿不准的 API 先写最小可编译实现，并标注 `// VERIFY:`。
4. 该里程碑在测试方案里的全部用例都要实现，测试函数名一字不差。
5. 完成标准：DoD 命令全绿。把 `go test -race` 的输出贴出来。
6. 生成代码（*.pb.go）不手改。改 proto 后运行 `make api`。
7. 更新 docs/PROGRESS.md：做了什么、偏离了什么、留下哪些 VERIFY。
```

---

## 1. 冻结决策（不再讨论）

| # | 问题 | 决定 | 理由 |
|---|---|---|---|
| D1 | 目录叫 `221b` 还是 `b221` | 仓库目录 `221b-go`；Go module `github.com/yourname/b221`；proto 放 `api/b221/v1`；proto package `b221.v1`；cmd 放 `cmd/b221` | proto package 不能以数字开头，buf lint 又要求目录和 package 一致。**`b221` 不是笔误** |
| D2 | 先用内存还是直接上 PG | **M0–M5 全部内存实现**，不引入 pgx。PG schema 只放 §9 作为 M6 参考 | 快，测试零依赖；接口已经按以后能接 PG 的方式设计好 |
| D3 | `thread_id` 和 `run_id` 的分工 | `thread_id = case_id`：LangGraph checkpointer 的会话，一案一个，跨多次调查延续。`run_id = uuid`：每次 `StartInvestigation` 生成一个，负责幂等、绑定进度事件、审计 | 两个都发给 agent，各管各的 |
| D4 | 依赖注入 | **不用 wire**，在 `cmd/b221/main.go` 里手写 `newApp()` | 少一步代码生成，Grok 少猜一处；面试时说"生产可换 wire" |
| D5 | 起步模板 | **克隆官方 `kratos-layout`（v3）**，保留 `buf.yaml`、`buf.gen*.yaml`、`Makefile`；删掉 Ent、MySQL、Todo、wire | buf 生成配置用官方验证过的，不让模型自己编 |
| D6 | proto 拆几个文件 | **只有一个** `investigation.proto`（service、全部 message、ErrorReason） | 避免跨文件 import 出错；文件内按模块分段注释 |
| D7 | HTTP 路径 | **不用 `:verb` 冒号路径**，全部用 `/v1/cases/{case_id}/xxx` | gorilla/mux 加冒号是常见坑 |
| D8 | 白板实时流 | proto 里写 server-streaming 的 `WatchCase`。v3 生成器在 HTTP 侧会把它变成 SSE，gRPC 侧是原生流 | layout 自带 streaming 示例可以照抄；生成结果不合用时，退回手写 SSE 路由（M3 有说明） |
| D9 | 用户鉴权实现 | 自己写 `internal/authn`（基于 golang-jwt/v5，HS256 开发签发器），**挂在 HTTP 的 `http.Filter` 上**，SSE 也被覆盖 | 一份校验逻辑同时服务两扇门；Filter 是 net/http 层，流式请求也必经 |
| D10 | 委托 token | Go 在 `StartInvestigation` 时**自己签发**：`sub` 是用户，`act=agent-sim`，`aud=b221-agent`，`case_id` 是本案，有效期 10 分钟 | 不用 Keycloak 也能演示双主体；token 绑定单个案件，又多一道限制 |
| D11 | Agent 门 | 单独的 listener `:8100`（明文 HTTP，M6 再加 mTLS），上面挂 `/mcp` 和 `/internal/v1/runs/{run_id}/events` | 一扇门就是一个 listener、一条鉴权链 |
| D12 | Kafka 测试 | 单元和集成测试用 franz-go 自带的 **`kfake`**，不起 docker；只有 `make demo` 才用 Redpanda | CI 快、稳定 |
| D13 | Kafka 消息 | value 是 `b221.v1.Alert` 的 protojson；key 是 `tenant_id + ":" + case_key` | 立案前还没有 case_id |
| D14 | 金额 | `amount_minor int64` 加 `currency`，不用 float，也不用 string | 精确、可比较 |
| D15 | 时间与 ID | 注入 `Clock` 和 `IDGen` 接口；测试用固定时钟，ID 依次为 `case-1`、`case-2` | 测试结果确定 |
| D16 | Python agent | **不在本仓库**。用 `cmd/agent-sim`（Go 写的剧本化 MCP 客户端）代替；真 LangGraph 放在 M7、另一个仓库 | 现场 100% 能复现 |

---

## 2. 范围

| 必做（M0–M5） | Later（禁止提前做） |
|---|---|
| HTTP、gRPC、Agent 门（MCP + 进度事件）、Ingest 门 | PostgreSQL、outbox relay、Neo4j |
| adler：立案/并案、证据、状态机、四眼原则 | Keycloak、token exchange、mTLS、SPIFFE |
| observation：建图、同名候选边、跨案关联提示、邻域、TraceFunds | 实体合并 RPC、特征打分、最短路径 |
| radix：fixture、AdoptHit | 真外源 HTTP、OpenSearch |
| copilot：StartInvestigation、证据闸门、5 个 MCP 工具 | request_human、playbook（km_demo） |
| casefeed：事件表（审计和回放）、哈希链、WatchCase | Redis 跨副本分发 |
| alert-sim、agent-sim、`make demo` | 银行 adapter、前端白板、Python agent |

---

## 3. 版本锁定与依赖白名单

| 项 | 版本 | 备注 |
|---|---|---|
| Go | **1.26.x** | franz-go v1.22.3 要求 Go 1.26 |
| `github.com/go-kratos/kratos/v3` | v3.0.x | 2026-06-26 发布 |
| Kratos 生成器 | 以 `kratos-layout` 的 `buf.gen.yaml` 为准 | 不自己写插件版本 |
| `github.com/twmb/franz-go` | **v1.22.3**，加上 `pkg/kfake` | |
| `github.com/modelcontextprotocol/go-sdk` | **≥ v1.7.0** | 必须设 `Stateless: true` |
| `github.com/golang-jwt/jwt/v5` | v5.3.x | |
| `github.com/google/uuid` | latest | |
| `github.com/stretchr/testify` | latest | 只在测试里用 |
| Redpanda 镜像 | 锁一个具体 tag（运行前到 Docker Hub 确认），不用 `latest` | 只给 demo 用 |

白名单之外的依赖一律不加。

---

## 4. 仓库骨架（每个文件标了在哪个里程碑出现）

```text
221b-go/
├── api/b221/v1/investigation.proto          M0（M1 补全 message）
├── cmd/
│   ├── b221/main.go                          M0  手写 newApp：http, grpc, agentdoor, ingest
│   ├── devtoken/main.go                      M1  签发开发用的用户 JWT
│   ├── alert-sim/main.go                     M2  读 fixture 写入 Kafka
│   └── agent-sim/main.go                     M4  :7000 POST /runs → 跑剧本 MCP 客户端
├── configs/config.yaml                       M0
├── deploy/docker-compose.yaml                M2  只放 redpanda
├── docs/{开发方案.md, 测试方案.md, PROGRESS.md}
├── testdata/scenario_mule.json               M1  ★ 全项目共用剧本
├── internal/
│   ├── conf/conf.proto                       M0
│   ├── pkg/principal/principal.go            M1
│   ├── authn/{jwt.go, filter.go, delegation.go}   M1 / M4
│   ├── server/
│   │   ├── http.go grpc.go                   M0
│   │   ├── ingest.go                         M2
│   │   └── agentdoor.go                      M4  /mcp + /internal/v1/runs/{id}/events
│   ├── service/investigation.go              M0 stub → M1+
│   ├── mcphandler/tools.go                   M4
│   ├── biz/
│   │   ├── model/model.go                    M1  共享值类型（冻结）
│   │   ├── errs/errs.go                      M1  稳定 reason 和 HTTP 码
│   │   ├── authz.go                          M1
│   │   ├── adler/{usecase.go, statemachine.go, review.go}   M1 / M5
│   │   ├── observation/{usecase.go, project.go, trace.go, limits.go}  M1
│   │   ├── radix/usecase.go                  M1
│   │   ├── casefeed/{feed.go, hash.go}       M3（M1 先用最简 Append）
│   │   └── copilot/{run.go, gate.go}         M4
│   ├── data/
│   │   ├── memory/{store.go, tx.go, case.go, graph.go, events.go, hub.go}  M1 / M3
│   │   ├── radix_fixture.go                  M1
│   │   └── agent_client.go                   M4  AgentRunner 的 REST 实现
│   └── testkit/{fixture.go, clock.go, app.go, tokens.go}  M1 起
└── Makefile                                  M0  init api config build test demo
```

依赖方向：`server → service / mcphandler → biz ← data`。`biz/*` 不 import `api/`、`server/`、`data/`、kratos transport（测试 TX-04 会自动检查）。

---

## 5. 冻结契约

### 5.1 `api/b221/v1/investigation.proto`（完整版）

<details>
<summary>点开：完整 proto</summary>

```protobuf
syntax = "proto3";

package b221.v1;

option go_package = "github.com/yourname/b221/api/b221/v1;v1";

import "google/api/annotations.proto";
import "google/protobuf/timestamp.proto";

// ============ service ============
service Investigation {
  // --- Adler ---
  rpc OpenOrAppend(OpenOrAppendRequest) returns (CaseAck) {
    option (google.api.http) = { post: "/v1/cases/ingest" body: "*" };   // 需要 ingestor 角色
  }
  rpc ListCases(ListCasesRequest) returns (ListCasesResponse) {
    option (google.api.http) = { get: "/v1/cases" };
  }
  rpc GetCase(GetCaseRequest) returns (Case) {
    option (google.api.http) = { get: "/v1/cases/{case_id}" };
  }
  rpc AdoptHit(AdoptHitRequest) returns (Evidence) {
    option (google.api.http) = { post: "/v1/cases/{case_id}/evidence/adopt" body: "*" };
  }
  rpc SubmitReview(SubmitReviewRequest) returns (Case) {
    option (google.api.http) = { post: "/v1/cases/{case_id}/review/submit" body: "*" };
  }
  rpc ApproveReview(ApproveReviewRequest) returns (Case) {
    option (google.api.http) = { post: "/v1/cases/{case_id}/review/approve" body: "*" };
  }
  rpc VerifyAudit(VerifyAuditRequest) returns (VerifyAuditResponse) {
    option (google.api.http) = { get: "/v1/cases/{case_id}/audit/verify" };
  }
  // --- Observation ---
  rpc GetGraph(GetGraphRequest) returns (Graph) {
    option (google.api.http) = { get: "/v1/cases/{case_id}/graph" };
  }
  rpc TraceFunds(TraceFundsRequest) returns (TraceFundsResponse) {
    option (google.api.http) = { post: "/v1/cases/{case_id}/trace" body: "*" };
  }
  // --- Radix ---
  rpc Search(SearchRequest) returns (SearchResult) {
    option (google.api.http) = { post: "/v1/radix/search" body: "*" };
  }
  // --- Copilot ---
  rpc StartInvestigation(StartInvestigationRequest) returns (AgentRun) {
    option (google.api.http) = { post: "/v1/cases/{case_id}/investigate" body: "*" };
  }
  rpc ProposeFinding(ProposeFindingRequest) returns (FindingVerdict);   // 不挂 HTTP：只走 gRPC 和 MCP
  // --- 白板实时流（HTTP 侧为 SSE）---
  rpc WatchCase(WatchCaseRequest) returns (stream CaseEvent) {
    option (google.api.http) = { get: "/v1/cases/{case_id}/events" };   // ?after_seq=N
  }
}

// ============ Adler ============
message Name { string text = 1; string lang = 2; }          // lang: zh / en / th
message Subject {
  repeated Name names = 1;
  string id_no_hash = 2;                                     // 证件号哈希；不传明文
  repeated string accounts = 3;
}
message Txn {
  string txn_id = 1;
  string from_account = 2;
  string to_account = 3;
  int64 amount_minor = 4;                                    // 50,000.00 HKD = 5000000
  string currency = 5;                                       // ISO 4217
  google.protobuf.Timestamp booked_at = 6;
}
message Document { string doc_id = 1; repeated string languages = 2; }
message Alert {
  string alert_id = 1;
  string tenant_id = 2;
  string source = 3;          // core | screening | kyc | case_system | payment_message
  string case_key = 4;        // 并案键，通常是主账户
  google.protobuf.Timestamp occurred_at = 5;
  repeated Subject subjects = 6;
  repeated Txn txns = 7;
  repeated Document documents = 8;
}
message OpenOrAppendRequest { Alert alert = 1; }
message CaseAck { string case_id = 1; string outcome = 2; }  // created | appended

enum CaseState {
  CASE_STATE_UNSPECIFIED = 0;
  CASE_STATE_NEW = 1;
  CASE_STATE_INVESTIGATING = 2;
  CASE_STATE_WAITING_HUMAN = 3;      // Later 才用，先占位
  CASE_STATE_PENDING_REVIEW = 4;
  CASE_STATE_PENDING_APPROVAL = 5;
  CASE_STATE_CLOSED_STR = 6;
  CASE_STATE_CLOSED_FP = 7;
}
message Evidence {
  string evidence_id = 1;
  string kind = 2;             // alert | hit | screening
  string ref_id = 3;           // alert_id / radix source_id
  map<string, string> summary = 4;   // 已脱敏
  string status = 5;           // ok | retrieved | adopted | failed
  string created_by = 6;       // system | user:alice | agent:agent-sim(for user:alice)
  google.protobuf.Timestamp created_at = 7;
}
message Case {
  string case_id = 1;
  string tenant_id = 2;
  string case_key = 3;
  CaseState state = 4;
  int64 version = 5;
  repeated Evidence evidence = 6;
  Finding finding = 7;
  string submitted_by = 8;
  string recommendation = 9;   // STR | FP
  google.protobuf.Timestamp created_at = 10;
  google.protobuf.Timestamp updated_at = 11;
}
message GetCaseRequest { string case_id = 1; }
message ListCasesRequest { CaseState state = 1; int32 page_size = 2; string page_token = 3; }
message ListCasesResponse { repeated Case cases = 1; string next_page_token = 2; }
message AdoptHitRequest { string case_id = 1; string hit_id = 2; }
message SubmitReviewRequest { string case_id = 1; string recommendation = 2; string note = 3; int64 expected_version = 4; }
message ApproveReviewRequest { string case_id = 1; string decision = 2; string note = 3; int64 expected_version = 4; } // APPROVE | RETURN
message VerifyAuditRequest { string case_id = 1; }
message VerifyAuditResponse { bool ok = 1; int64 events = 2; int64 broken_at_seq = 3; }

// ============ Observation ============
message Node { string id = 1; string kind = 2; string label = 3; map<string, string> attrs = 4; } // subject | account
message Edge {
  string id = 1;
  string kind = 2;             // owns | transacted | same_name_candidate
  string from = 3;
  string to = 4;
  string txn_id = 5;
  int64 amount_minor = 6;
  string currency = 7;
  google.protobuf.Timestamp booked_at = 8;
  map<string, string> attrs = 9;
}
message Path { repeated string node_ids = 1; repeated string edge_ids = 2; repeated string txn_ids = 3; }
message Graph { string case_id = 1; repeated Node nodes = 2; repeated Edge edges = 3; bool truncated = 4; }
message GetGraphRequest { string case_id = 1; string center_node_id = 2; int32 max_hops = 3; }
message TraceFundsRequest {
  string case_id = 1;
  string from_account = 2;
  string to_account = 3;       // 为空表示开放式追踪
  google.protobuf.Timestamp since = 4;
  google.protobuf.Timestamp until = 5;
  int64 min_amount_minor = 6;
  string currency = 7;
  int32 max_hops = 8;
  int32 max_paths = 9;
}
message TraceFundsResponse { repeated Path paths = 1; bool truncated = 2; }

// ============ Radix ============
message SearchRequest { string case_id = 1; string name = 2; string name_lang = 3; string id_no_hash = 4; string company_no = 5; repeated string kinds = 6; }
message Hit {
  string hit_id = 1;
  string kind = 2;             // litigation | asset | company | pep | sanction | kyc
  string title = 3;
  string date = 4;
  string counterparty = 5;
  string relation = 6;
  string source = 7;
  string source_id = 8;
}
message SearchResult { repeated Hit hits = 1; }

// ============ Copilot ============
message StartInvestigationRequest { string case_id = 1; string question = 2; }
message AgentRun {
  string run_id = 1;
  string case_id = 2;
  string thread_id = 3;        // == case_id
  string status = 4;           // accepted | completed | failed
  google.protobuf.Timestamp started_at = 5;
}
message EvidenceRef {
  enum Kind { KIND_UNSPECIFIED = 0; KIND_TXN = 1; KIND_NODE = 2; KIND_EVIDENCE = 3; }
  Kind kind = 1;
  string id = 2;
}
message Claim { string text = 1; repeated EvidenceRef refs = 2; string problem_id = 3; }
message Finding { string run_id = 1; string typology = 2; repeated Claim claims = 3; string report_draft_md = 4; }
message ProposeFindingRequest { string case_id = 1; Finding finding = 2; }
message ClaimIssue { int32 claim_index = 1; string reason = 2; string detail = 3; }
message FindingVerdict { bool accepted = 1; repeated ClaimIssue issues = 2; }

// ============ Feed ============
message WatchCaseRequest { string case_id = 1; int64 after_seq = 2; }
message CaseEvent {
  int64 seq = 1;               // 临时事件为 0
  string case_id = 2;
  string type = 3;
  string actor_sub = 4;
  string actor_act = 5;
  string payload_json = 6;
  bool ephemeral = 7;
  google.protobuf.Timestamp at = 8;
}

// ============ Errors（reason 字符串 = 枚举名）============
enum ErrorReason {
  ERROR_REASON_UNSPECIFIED = 0;
  INVALID_ARGUMENT = 1;          // 400
  INVALID_ALERT = 2;             // 400，Kafka 侧不重试
  QUERY_BUDGET_EXCEEDED = 3;     // 400
  UNAUTHENTICATED = 4;           // 401
  FORBIDDEN_CASE = 5;            // 403
  ROLE_REQUIRED = 6;             // 403
  FOUR_EYES_VIOLATION = 7;       // 403
  CASE_NOT_FOUND = 8;            // 404
  HIT_NOT_FOUND = 9;             // 404
  CASE_VERSION_CONFLICT = 10;    // 409
  ILLEGAL_STATE_TRANSITION = 11; // 409
  CLAIM_UNCITED = 12;            // 用在 FindingVerdict.issues
  CLAIM_REF_NOT_IN_CASE = 13;
  CLAIM_AMOUNT_MISMATCH = 14;
  RADIX_UNAVAILABLE = 15;        // 503
  AGENT_UNAVAILABLE = 16;        // 503
  INTERNAL = 17;                 // 500，message 固定为 "internal error"
}
```

</details>

> 如果 HTTP 生成器给没有注解的 `ProposeFinding` 生成了默认路由，就在 `buf.gen.yaml` 里打开 omitempty，或者在 HTTP 门显式拒绝这个 operation，并标注 `// VERIFY:`。

### 5.2 领域类型与接口（Go，冻结）

<details>
<summary>点开：model / principal / 各 repo 接口</summary>

```go
// internal/pkg/principal/principal.go —— 不依赖任何内部包
package principal

type Principal struct {
	Sub    string   // 用户（人）
	Act    string   // 代理主体（agent）；人直连时为空
	Tenant string
	Roles  []string // analyst | mlro | ingestor
	CaseID string   // 委托 token 绑定的案件；用户 token 时为空
}
func With(ctx context.Context, p Principal) context.Context
func From(ctx context.Context) (Principal, bool)
func (p Principal) Has(role string) bool
```

```go
// internal/biz/model/model.go
package model

type Name struct{ Text, Lang string }
type Subject struct {
	Names    []Name
	IDNoHash string
	Accounts []string
}
type Txn struct {
	TxnID, From, To string
	AmountMinor     int64
	Currency        string
	BookedAt        time.Time
}
type Document struct{ DocID string; Languages []string }
type Alert struct {
	AlertID, TenantID, Source, CaseKey string
	OccurredAt                         time.Time
	Subjects                           []Subject
	Txns                               []Txn
	Documents                          []Document
}

type CaseState string
const (
	StateNew             CaseState = "NEW"
	StateInvestigating   CaseState = "INVESTIGATING"
	StatePendingReview   CaseState = "PENDING_REVIEW"
	StatePendingApproval CaseState = "PENDING_APPROVAL"
	StateClosedSTR       CaseState = "CLOSED_STR"
	StateClosedFP        CaseState = "CLOSED_FP"
)

type Evidence struct {
	ID, Kind, RefID   string
	Summary           map[string]string
	Status, CreatedBy string
	CreatedAt         time.Time
}
type Ref struct{ Kind, ID string } // Kind: TXN | NODE | EVIDENCE
type Claim struct {
	Text      string
	Refs      []Ref
	ProblemID string
}
type Finding struct {
	RunID, Typology string
	Claims          []Claim
	ReportDraftMD   string
}
type Case struct {
	ID, TenantID, CaseKey       string
	State                       CaseState
	Version                     int64
	Evidence                    []Evidence
	Finding                     *Finding
	SubmittedBy, Recommendation string
	CreatedAt, UpdatedAt        time.Time
}
type CaseAck struct{ CaseID, Outcome string } // created | appended

type Event struct {
	Seq                                      int64
	TenantID, CaseID, Type, ActorSub, ActorAct string
	Payload                                  map[string]any
	PrevHash, Hash                           []byte
	Ephemeral                                bool
	At                                       time.Time
}

type Node struct {
	ID, Kind, Label string
	Attrs           map[string]string
}
type Edge struct {
	ID, Kind, From, To, TxnID string
	AmountMinor               int64
	Currency                  string
	BookedAt                  time.Time
	Attrs                     map[string]string
}
type Path struct{ NodeIDs, EdgeIDs, TxnIDs []string }

type AgentRun struct {
	RunID, CaseID, ThreadID, Status, StartedBy string
	StartedAt                                  time.Time
}

type Clock interface{ Now() time.Time }
type IDGen interface{ New(prefix string) string } // 生产用 uuid；测试依次返回 case-1, case-2 …
```

```go
// ID 规则（冻结）
// 账户点：       "acct:" + accountNo
// 有证件的主体： "subj:id:" + idNoHash
// 无证件的主体： "subj:name:" + normLatin(第一个 en 名)   // normLatin = 转小写，去掉空格和标点
// 交易边：       "txn:" + txnID                           // 幂等键
// 拥有边：       "owns:" + subjNodeID + "->" + acctNodeID
// 同名候选边：   "cand:" + 两个 nodeID 按字典序拼接
```

```go
// internal/biz/adler —— repo 接口
type TxManager interface {
	InTx(ctx context.Context, fn func(ctx context.Context) error) error
}
type CaseRepo interface {
	FindOpenByKey(ctx context.Context, tenant, caseKey string) (*model.Case, error)   // 找不到返回 nil, nil
	Get(ctx context.Context, tenant, caseID string) (*model.Case, error)             // CASE_NOT_FOUND
	Save(ctx context.Context, c *model.Case, expectedVersion int64) error            // 新建传 0；不匹配返回 CASE_VERSION_CONFLICT；成功后 c.Version++
	List(ctx context.Context, tenant string, state model.CaseState, pageSize int, token string) ([]model.Case, string, error)
}
type AlertSeenRepo interface {
	Get(ctx context.Context, tenant, source, alertID string) (model.CaseAck, bool, error)
	Put(ctx context.Context, tenant, source, alertID string, ack model.CaseAck) error
}
type Projector interface { // observation 实现；必须幂等
	Project(ctx context.Context, a model.Alert, caseID string) error
}
```

```go
// internal/biz/casefeed
type EventStore interface {
	Append(ctx context.Context, ev *model.Event) error   // 必须在 InTx 里调用；分配 Seq，计算哈希链；提交后才发布到 Hub
	ListAfter(ctx context.Context, tenant, caseID string, afterSeq int64, limit int) ([]model.Event, error)
	ListAll(ctx context.Context, tenant, caseID string) ([]model.Event, error)
}
type Hub interface {
	Subscribe(tenant, caseID string) (<-chan model.Event, func()) // 缓冲 256，满了就丢弃并计数（订阅方用 seq 补齐）
	Publish(ev model.Event)                                      // 临时事件直接走这里，Seq=0
}
// hash = sha256(prevHash || seq(8字节大端) || type || caseID || actorSub || actorAct ||
//              at.UTC().Format(time.RFC3339Nano) || json.Marshal(payload))   // encoding/json 会对 map key 排序
```

```go
// internal/biz/observation
type GraphRepo interface {
	UpsertNode(ctx context.Context, tenant string, n model.Node) error
	UpsertEdge(ctx context.Context, tenant string, e model.Edge) (created bool, err error)
	AddCaseMember(ctx context.Context, tenant, caseID, nodeID string) (added bool, err error)
	CasesOfNode(ctx context.Context, tenant, nodeID string) ([]string, error)
	CaseMembers(ctx context.Context, tenant, caseID string) ([]string, error)
	GetNode(ctx context.Context, tenant, id string) (model.Node, bool, error)
	EdgeByTxn(ctx context.Context, tenant, txnID string) (model.Edge, bool, error)
	Edges(ctx context.Context, tenant, nodeID string) ([]model.Edge, error) // 入边和出边，供邻域遍历
	OutTransacted(ctx context.Context, tenant, account string, after, until time.Time,
		minAmount int64, currency string, limit int) ([]model.Edge, error) // 按 BookedAt 升序，相同时按 ID；after 是包含边界
}

// limits.go（硬上限，写成常量）
const (
	DefaultHops = 1; HardMaxHopsGraph = 3; HardMaxNodes = 300
	DefaultTraceHops = 4; HardMaxTraceHops = 6
	DefaultPaths = 10; HardMaxPaths = 20
	HardMaxExpand = 5000; HardMaxWindow = 31 * 24 * time.Hour
)
// 超过硬上限 → QUERY_BUDGET_EXCEEDED（明确报错，不悄悄截断）；传 0 → 用默认值；结果太多 → truncated=true
```

```go
// internal/biz/radix
type Source interface {
	Search(ctx context.Context, req SearchQuery) ([]Hit, error) // 不可用时返回 RADIX_UNAVAILABLE，不能返回空
	Get(ctx context.Context, hitID string) (Hit, bool, error)
}

// internal/biz/copilot
type AgentRunner interface {
	Start(ctx context.Context, run model.AgentRun, delegatedToken, question string) error // 失败返回 AGENT_UNAVAILABLE
}
type RunRepo interface {
	ActiveByCase(ctx context.Context, tenant, caseID string) (*model.AgentRun, error)
	Get(ctx context.Context, runID string) (*model.AgentRun, error)
	Save(ctx context.Context, r *model.AgentRun) error
}
```

</details>

### 5.3 事件类型目录（冻结）

| type | 持久化 | 谁产生 | payload 关键字段 |
|---|---|---|---|
| `case.created` | ✔ | adler | case_key, alert_id |
| `evidence.added` | ✔ | adler / radix 采纳 / MCP radix_search | evidence_id, kind, status |
| `graph.patched` | ✔ | observation 投影（**只在有新增时**才产生） | nodes_added[], edges_added[] |
| `link.suggested` | ✔ | observation | other_case_id, via_node |
| `state.changed` | ✔ | adler | from, to |
| `agent.run_started` / `agent.run_finished` / `agent.run_failed` | ✔ | copilot | run_id |
| `agent.tool_called` | ✔ | mcphandler | tool, args_digest, ok, reason |
| `finding.rejected` / `finding.accepted` | ✔ | copilot 闸门 | run_id, issues[] / claims_count |
| `review.submitted` / `review.approved` / `review.returned` | ✔ | adler | recommendation / decision |
| `agent.text_delta` / `agent.tool_call` | ✘（临时） | agent 推送 | text / tool |
| `heartbeat` | ✘ | WatchCase，每 15 秒 | — |

### 5.4 状态机（冻结）

| 从 | 到 | 触发 | 谁 |
|---|---|---|---|
| NEW | INVESTIGATING | StartInvestigation 成功 | analyst |
| INVESTIGATING | NEW | agent 调用失败（补偿） | system |
| INVESTIGATING | PENDING_REVIEW | finding 被接受 | agent（代表 analyst） |
| PENDING_REVIEW | PENDING_APPROVAL | SubmitReview（STR 或 FP） | analyst |
| PENDING_APPROVAL | CLOSED_STR / CLOSED_FP | ApproveReview APPROVE，且审批人 ≠ 提交人 | mlro |
| PENDING_APPROVAL | INVESTIGATING | ApproveReview RETURN | mlro |
| 其余组合 | — | `ILLEGAL_STATE_TRANSITION` | — |

结案后 `case_key` 再来新告警，就开一个新案件（同一个 key 同时只有一个未结案件）。

### 5.5 `configs/config.yaml`（冻结）

```yaml
server:
  http:  { addr: 0.0.0.0:8000, timeout: 10s }   # 注意：Kratos 默认 1 秒，太短
  grpc:  { addr: 0.0.0.0:9000, timeout: 10s }
  agent: { addr: 0.0.0.0:8100, timeout: 30s }   # /mcp 和 /internal/v1/runs/*
auth:
  dev_secret: "${B221_DEV_JWT_SECRET:dev-only-change-me}"
  user_audience: b221-api
  agent_audience: b221-agent
  allowed_agents: [agent-sim]
  delegation_ttl: 600s
kafka:
  enabled: false
  brokers: [127.0.0.1:19092]
  group: b221-ingest
  alert_topic: alerts.v1
  dlq_topic: alerts.dlq.v1
  max_retries: 3
agent:
  endpoint: http://127.0.0.1:7000
  timeout: 3s
watch:
  heartbeat: 15s
  max_lifetime: 30m
demo:
  seed_fixture: ""            # 例如 testdata/scenario_mule.json，启动时把 seed_alerts 灌进去
```

### 5.6 共用剧本 `testdata/scenario_mule.json`

结构和数值都冻结，测试方案里的期望值全部以它为准。

<details>
<summary>点开：完整 fixture</summary>

```json
{
  "tenant": "bank-hk-01",
  "now": "2026-03-16T09:00:00+08:00",
  "seed_alerts": [
    { "alert_id": "AL-0", "tenant_id": "bank-hk-01", "source": "case_system", "case_key": "TH004",
      "occurred_at": "2026-03-01T12:00:00+08:00",
      "subjects": [ { "names": [ { "text": "SOMCHAI K.", "lang": "en" } ], "id_no_hash": "h-th-77", "accounts": ["TH004"] } ],
      "txns": [ { "txn_id": "t9", "from_account": "TH999", "to_account": "TH004", "amount_minor": 1200000, "currency": "HKD", "booked_at": "2026-03-01T11:00:00+08:00" } ] }
  ],
  "alerts": [
    { "alert_id": "AL-1", "tenant_id": "bank-hk-01", "source": "payment_message", "case_key": "HK001",
      "occurred_at": "2026-03-15T10:05:00+08:00",
      "subjects": [ { "names": [ { "text": "张伟", "lang": "zh" }, { "text": "ZHANG Wei", "lang": "en" } ], "id_no_hash": "h-hk-01", "accounts": ["HK001"] } ],
      "txns": [ { "txn_id": "t1", "from_account": "HK001", "to_account": "HK002", "amount_minor": 5000000, "currency": "HKD", "booked_at": "2026-03-15T10:00:00+08:00" } ],
      "documents": [ { "doc_id": "doc-88", "languages": ["zh", "en"] } ] },
    { "alert_id": "AL-2", "tenant_id": "bank-hk-01", "source": "core", "case_key": "HK001",
      "occurred_at": "2026-03-15T10:45:00+08:00",
      "subjects": [
        { "names": [ { "text": "陈美玲", "lang": "zh" }, { "text": "CHAN Mei Ling", "lang": "en" } ], "id_no_hash": "h-hk-02", "accounts": ["HK002"] },
        { "names": [ { "text": "Lucky Star Trading Ltd", "lang": "en" }, { "text": "吉星贸易有限公司", "lang": "zh" } ], "id_no_hash": "br-5566", "accounts": ["HK003"] } ],
      "txns": [
        { "txn_id": "t1", "from_account": "HK001", "to_account": "HK002", "amount_minor": 5000000, "currency": "HKD", "booked_at": "2026-03-15T10:00:00+08:00" },
        { "txn_id": "t2", "from_account": "HK002", "to_account": "HK003", "amount_minor": 2400000, "currency": "HKD", "booked_at": "2026-03-15T10:12:00+08:00" },
        { "txn_id": "t3", "from_account": "HK002", "to_account": "HK003", "amount_minor": 2500000, "currency": "HKD", "booked_at": "2026-03-15T10:15:00+08:00" },
        { "txn_id": "t4", "from_account": "HK003", "to_account": "TH004", "amount_minor": 4850000, "currency": "HKD", "booked_at": "2026-03-15T10:40:00+08:00" },
        { "txn_id": "t5", "from_account": "HK003", "to_account": "HK005", "amount_minor": 3000000, "currency": "HKD", "booked_at": "2026-03-15T09:50:00+08:00" } ] },
    { "alert_id": "AL-1", "_comment": "完全重复投递", "tenant_id": "bank-hk-01", "source": "payment_message", "case_key": "HK001",
      "occurred_at": "2026-03-15T10:05:00+08:00", "subjects": [], "txns": [] },
    { "alert_id": "AL-3", "tenant_id": "bank-hk-01", "source": "screening", "case_key": "HK001",
      "occurred_at": "2026-03-15T11:00:00+08:00",
      "subjects": [ { "names": [ { "text": "ZHANG WEI", "lang": "en" } ], "id_no_hash": "", "accounts": [] } ],
      "txns": [] }
  ],
  "poison": [ "{not json", "{\"alert_id\":\"\",\"tenant_id\":\"bank-hk-01\"}" ],
  "radix": [
    { "hit_id": "H-12", "match_norm": "张伟", "kind": "litigation", "title": "(2024)粤0304民初12345号 合同纠纷",
      "date": "2024-06-01", "counterparty": "张伟", "relation": "被告", "source": "cn-court-fixture", "source_id": "CN-LIT-12345" },
    { "hit_id": "H-77", "match_norm": "luckystartradingltd", "kind": "sanction", "title": "Shareholder Golden Dragon Holdings on sanctions list (fixture)",
      "date": "2025-11-20", "counterparty": "Lucky Star Trading Ltd", "relation": "shareholder 60%", "source": "sanction-fixture", "source_id": "SAN-GDH-001" }
  ],
  "radix_unavailable_trigger": "UNAVAILABLE_TRIGGER",
  "claims": {
    "bad_amount": { "text": "张伟账户 HK001 向 HK002 转账 HKD 80,000", "refs": [ { "kind": "TXN", "id": "t1" } ] },
    "good": [
      { "text": "HK001 于 10:00 向 HK002 转账 HKD 50,000", "refs": [ { "kind": "TXN", "id": "t1" } ] },
      { "text": "HK002 在 3 分钟内分两笔共 HKD 49,000 转入 HK003", "refs": [ { "kind": "TXN", "id": "t2" }, { "kind": "TXN", "id": "t3" } ] },
      { "text": "HK003 随后向泰国账户 TH004 转出 HKD 48,500", "refs": [ { "kind": "TXN", "id": "t4" } ] },
      { "text": "HK003 户主的股东疑似在制裁名单上", "refs": [ { "kind": "EVIDENCE", "id": "$RADIX_EVIDENCE_ID" } ] } ],
    "uncited": { "text": "整体呈现分层洗钱特征", "refs": [] }
  }
}
```

fixture 解码时要忽略 `_comment` 和 `match_norm` 这类辅助字段。radix fixture 的匹配规则：对请求的 `name` 做 `normLatin`（中文原样保留），和 `match_norm` 完全相等，同时 `kind ∈ kinds` 才算命中。

</details>

---

## 6. 里程碑（每个都附可直接复制的 prompt）

### M0 骨架（0.5 天）

**步骤（照着做，不要发挥）：**
```bash
git clone https://github.com/go-kratos/kratos-layout.git 221b-go && cd 221b-go
go mod edit -module github.com/yourname/b221
# 删掉：Todo 示例 api、internal/data 里的 ent、MySQL 驱动、cmd/server/wire*.go
# 改名：cmd/server → cmd/b221
# 保留：buf.yaml、buf.gen.yaml、buf.gen.config.yaml、Makefile（去掉 wire 相关的 target）
# 写入：§5.1 proto、conf.proto（按 §5.5 的结构）
make api && make config && go build ./... && go test ./...
```

**DoD：** `make api`、`make config`、`go build ./...` 成功；`go run ./cmd/b221 -conf ./configs` 启动后 `curl :8000/healthz` 返回 200；所有 RPC 先返回 Unimplemented；测试 T0-01、T0-03 通过；CI 脚本 T0-02（生成物和仓库一致）通过。

```text
【M0 prompt】执行开发方案 §6 M0。以克隆下来的 kratos-layout 为基础改造，buf 配置不要自己写，从 layout 继承。
proto 一字不差地使用 §5.1。不用 wire，在 cmd/b221/main.go 手写 newApp(http, grpc)。用 srv.Route 挂 /healthz。
实现测试方案中 T0-01、T0-03，以及脚本 scripts/check_gen.sh（T0-02）。不要写任何业务逻辑。
```

### M1 领域核心，全内存（1.5 天）

**内容：** principal、authn（用户 JWT，挂在 http.Filter；gRPC 用 interceptor 或 middleware 从 metadata 解析，演示时可以共用同一个 dev 密钥）、errs、authz、memory store（含事务）、adler.OpenOrAppend、GetCase、ListCases、observation（投影、同名候选、跨案提示、GetGraph、TraceFunds）、radix（fixture、Search、AdoptHit）、service 翻译、devtoken、testkit。casefeed 先实现最简版 `Append`（分配 seq 即可，M3 再加哈希链）。

**关键实现要求：**
1. **memory 事务（防死锁）：** `Store` 持有一把 `sync.RWMutex`。`InTx` 加写锁，并把 `*tx` 放进 ctx；repo 方法检测到 ctx 里有 tx 就不再加锁，否则加读锁或写锁。tx 里维护**撤销日志**（每次写入登记一个反向操作的闭包）和待发布事件缓冲区。fn 返回错误时，按逆序执行撤销、丢弃事件；成功时提交，并在**释放锁之后**把事件发布到 Hub。
2. **OpenOrAppend 的顺序：** 先校验字段（失败返回 `INVALID_ALERT`），然后在 InTx 里做：查 seen，已见过就记下 ack 并跳到第 4 步；否则 FindOpenByKey，找不到就新建（state=NEW），追加证据 → Save → Append(`case.created`?, `evidence.added`) → seen.Put。第 4 步：**不论是否重复，事务提交后都调用 `Projector.Project`**（它是幂等的，这样上次投影失败、Kafka 重投时能补上）。
3. **证据摘要脱敏：** 只放 source、subjects 数量、txns 数量、doc_id 列表、各语言名字；不放 id_no_hash，也不放金额明细。
4. **投影：** 为每个主体建点、为每个账户建点、建 owns 边、为每笔交易建 transacted 边，所有点加 case_member。主体没有证件号、但 normLatin 后的英文名和本租户已有主体的某个英文名相同 → 建 `same_name_candidate` 边，attrs 里写 `rule=latin_exact`、`score=1.0`，**不合并**。有新增时，在**单独一个 InTx** 里 Append 一条 `graph.patched`。新加入本案的成员点如果已经属于其他未结案件 → Append 一条 `link.suggested`。
5. **TraceFunds：** 按开发底稿 v2 的 DFS 写，但**去掉守恒（金额递减）过滤**。要求时间单调（下一跳 `BookedAt >= 上一跳`，用包含边界）、路径内不成环、扩展次数有预算；`to_account` 为空时，每到达一个节点就输出一条路径；结果按 (len, 各跳 BookedAt) 排序，保证顺序确定。授权：调用方的 tenant 必须相同，`from_account` 对应的节点必须是本案成员。
6. **授权：** `authz.CanReadCase(ctx, c)`：tenant 不同 → `FORBIDDEN_CASE`；`p.CaseID` 不为空且不等于 c.ID → `FORBIDDEN_CASE`。角色要求：Search、AdoptHit、读接口需要 analyst 或 mlro；OpenOrAppend 走 HTTP 时需要 ingestor。
7. **错误：** 对外只给稳定的 reason 和固定 message；内部错误用 `WithCause` 包起来。

**DoD：** `go test -race ./...` 全绿；测试方案 T1-* 全部通过；`curl` 能演示立案和 TraceFunds（README 里附上命令）。

```text
【M1 prompt】执行开发方案 §6 M1。严格使用 §5.2 的冻结类型和接口、§5.3 的事件名、§5.6 的 fixture。
先实现 internal/testkit（fixture 加载、FixedClock、SeqIDGen、MintUserToken、NewInProcApp(:0 端口)），再按 TDD 实现测试方案中全部 T1-* 用例。
memory 事务必须按「关键实现要求 1」写（撤销日志 + ctx 里的 tx 标记，提交后再发布）。不引入 pgx 或任何数据库。
casefeed 只写最简 Append（分配 seq）。
```

### M2 Kafka 摄入（0.5 天）

**内容：** `server/ingest.go` 实现 Kratos 的 `transport.Server`（Start/Stop）；ingest 依赖接口 `AlertHandler{ OpenOrAppend(ctx, model.Alert) (model.CaseAck, error) }`，便于测试注入；`alert-sim` 读 fixture，按 key 写入；`deploy/docker-compose.yaml`（只放 redpanda，外部端口 19092）。

**语义（冻结）：**
- `kgo.DisableAutoCommit()` 加 `kgo.BlockRebalanceOnPoll()`；每次 poll 后，各 partition 并发处理、partition 内串行；全部处理完再 `CommitUncommittedOffsets`，最后 `AllowRebalance`。
- 解码失败或 `INVALID_ALERT` → **不重试**，直接写 DLQ。header 带 `reason`、`orig_topic`、`orig_partition`、`orig_offset`。
- 其他错误重试 `max_retries` 次，退避 100ms × 2^n；耗尽后写 DLQ。**DLQ 写失败就不提交，返回 error 让进程退出**（不能丢消息）。
- `Stop`：先 cancel poll 的 ctx，等当前这一批处理完，再 `Close`，超时 10 秒。

**DoD：** T2-* 用 `kfake` 全绿；`make demo-infra && go run ./cmd/alert-sim` 能把告警打进本地 Redpanda，b221 能消费（README 附上命令）。

```text
【M2 prompt】执行开发方案 §6 M2。先 go get github.com/twmb/franz-go@v1.22.3，并用 go doc 核对 kgo.BlockRebalanceOnPoll、CommitUncommittedOffsets、AllowRebalance、pkg/kfake 的 NewCluster/SeedTopics/ListenAddrs。
提交语义严格按「语义（冻结）」实现。测试全部用 kfake，不依赖 docker。实现 T2-*。
```

### M3 事件流、审计链、WatchCase（0.5 天）

**内容：** casefeed 加上哈希链（公式见 §5.2）；`VerifyAudit`；memory `Hub`；`WatchCase`。

**WatchCase 算法（防止丢事件或重复）：** ① 先 `Subscribe`；② 再 `ListAfter(after_seq)` 补发历史，并记下 lastSeq；③ 进入循环处理实时事件：`Seq != 0 && Seq <= lastSeq` 的跳过；临时事件（Seq=0）直接发送；④ 每 `heartbeat` 发一次心跳；⑤ 到达 `max_lifetime` 或 Send 失败就退出并取消订阅。进入循环前先调用 `authz.CanReadCase`。

**SSE 兜底：** 如果生成的 SSE 不能满足"Filter 鉴权 + 每条 data 是一个 CaseEvent 的 JSON"，就在 `server/http.go` 用 `srv.HandleFunc("/v1/cases/{case_id}/events")` 手写（`text/event-stream`，`Flusher`，`id: <seq>`），复用同一个 service 方法的核心逻辑，并在 PROGRESS 里记录。

**测试钩子：** memory store 提供 `TamperEventPayloadForTest(seq, key, val)`，只在 `_test` 或 testkit 里可见（用 build tag `testhook`，或放在 export_test.go 里）。

```text
【M3 prompt】执行开发方案 §6 M3。哈希公式按 §5.2，WatchCase 严格按「先订阅、再回放、再按 seq 去重」实现。
先尝试用 v3 生成的 server-streaming SSE（参考 kratos-layout 自带的 streaming 示例）；不满足测试 T3-10 时，改走「SSE 兜底」并写进 PROGRESS。实现 T3-*。
```

### M4 Agent 门：MCP、委托 token、证据闸门、agent-sim（1.5 天）

**内容：**
1. `authn/delegation.go`：签发和校验委托 token。claims：`sub`、`act`、`aud=b221-agent`、`tenant`、`roles`、`case_id`、`run_id`、`exp`、`jti`。校验时检查 `aud`、`exp`、`act ∈ allowed_agents`、签名算法必须是 HS256。
2. `server/agentdoor.go`：一个独立的 Kratos `http.Server`（:8100）。`/mcp` = `mcp.NewStreamableHTTPHandler(getServer, &mcp.StreamableHTTPOptions{Stateless: true})`，外面包一层 `delegation.Wrap`（失败返回 401 JSON）。`POST /internal/v1/runs/{run_id}/events` 同样包这层，并要求 token 里的 `run_id` 等于路径里的 run_id。
3. `mcphandler/tools.go` 用 `mcp.AddTool` 泛型注册**恰好 5 个**工具：

| tool | 入参（冻结） | 调用 | 出参白名单 |
|---|---|---|---|
| `get_case_brief` | `case_id` | adler.GetCase | case_id、state、证据（id、kind、status、summary）、本案成员点（id、kind、label） |
| `expand_neighborhood` | `case_id, node_id?, max_hops?` | observation.GetGraph | 点（id、kind、label）、边（id、kind、from、to、txn_id、amount_minor、currency、booked_at）、truncated |
| `trace_funds` | `case_id, from_account, to_account?, since, until (RFC3339), min_amount_minor?, max_hops?, max_paths?` | observation.TraceFunds | paths（node_ids、txn_ids）、truncated |
| `radix_search` | `case_id, name, name_lang?, kinds[]` | radix.Search，**每条命中自动登记为一条 status=retrieved 的证据** | hits 加对应的 evidence_id |
| `propose_finding` | `case_id, typology, claims[{text, refs[{kind,id}]}], report_draft_md?` | copilot.ProposeFinding | accepted、issues[] |

   入参结构体里**没有** uid、tenant、sub 字段。每次调用都 Append 一条 `agent.tool_called`（actor_sub=sub，actor_act=act）。
4. `copilot.StartInvestigation`：检查 state=NEW（如果已经有进行中的 run 就**直接返回它**）→ InTx 里把状态改成 INVESTIGATING，并保存 run（`thread_id = case_id`，`run_id = uuid`），Append `agent.run_started` → 提交后签发委托 token → `AgentRunner.Start`。调用失败 → 补偿：在新的 InTx 里改回 NEW，Append `agent.run_failed`，返回 `AGENT_UNAVAILABLE`。
5. **证据闸门** `copilot/gate.go`：
   - 没有引用 → `CLAIM_UNCITED`。
   - TXN：边存在，且两端至少有一端是本案成员；NODE：是本案成员；EVIDENCE：属于本案，且 status ∈ {retrieved, adopted, ok}。否则 → `CLAIM_REF_NOT_IN_CASE`，detail 写成 `KIND:id`。
   - 金额：正则 `(?i)\b(HKD|USD|CNY|THB)\s?([0-9][0-9,]*(?:\.[0-9]{1,2})?)`。文中的每个金额，必须等于被引用 TXN 中某一笔的金额，或者等于同币种全部被引用 TXN 的合计；否则 → `CLAIM_AMOUNT_MISMATCH`。
   - 全部通过 → `case.Finding = f`，状态 INVESTIGATING → PENDING_REVIEW，Append `finding.accepted`；否则 Append `finding.rejected`，状态不变。
6. `data/agent_client.go`：`POST {agent.endpoint}/runs`，body 是 `{run_id, thread_id, case_id, question, delegated_token, mcp_url, events_url}`，期望返回 202。
7. `cmd/agent-sim`：在 :7000 接收 `/runs`，后台按顺序执行剧本：推送 run.started → get_case_brief → trace_funds(HK001→TH004, 2026-03-15) → radix_search("Lucky Star Trading Ltd", [company, sanction]) → 推送若干 text_delta → propose_finding(**bad_amount + good**) 收到拒绝 → 推送 text_delta「Go 拒绝了金额不符的结论，正在修正」→ propose_finding(**good**，把 `$RADIX_EVIDENCE_ID` 替换成真实 id) → 推送 run.finished。另有 `--attack` 模式：拿当前 token 去访问别的案件，以及在参数里塞 `uid` 字段，打印出被拒绝的结果。

```text
【M4 prompt】执行开发方案 §6 M4。先 go get github.com/modelcontextprotocol/go-sdk@v1.7.0（或更高的 v1.x），用 go doc 核对 mcp.NewServer、mcp.AddTool、NewStreamableHTTPHandler、StreamableHTTPOptions.Stateless、StreamableClientTransport、NewInMemoryTransports。
MCP 不要手写 JSON-RPC。tools/list 必须恰好是表里的 5 个工具，入参结构体禁止出现 uid/tenant/sub。
agent-sim 用同一个 SDK 的客户端，通过 HTTPClient 的 RoundTripper 注入 Authorization: Bearer <delegated_token>。实现 T4-*。
```

### M5 状态机收尾、四眼原则、`make demo`（0.5 天）

**内容：** 完整状态机（§5.4，表驱动）；SubmitReview（analyst，PENDING_REVIEW → PENDING_APPROVAL，记录 submitted_by、recommendation，校验 expected_version）；ApproveReview（mlro，审批人 == submitted_by → `FOUR_EYES_VIOLATION`）；`make demo` 脚本 `scripts/demo.sh` 按 9 步剧本执行并打印关键输出。

```text
【M5 prompt】执行开发方案 §6 M5。状态机必须表驱动（map[from][]to），所有迁移都经过同一个函数 transition(ctx, c, to, actor)，里面完成 Save 和 Append state.changed。
实现 T5-*，以及测试方案里的横切测试 TX-*。scripts/demo.sh 按 §7 剧本输出。
```

### M6 / M7（Later，单独开 prompt）
- **M6：** PG（pgx + sqlc，表结构见 §9）替换 memory、outbox relay、mTLS（`step-ca` 自签）、Redis Hub。**biz 的签名不改**，测试用 build tag 让同一套 biz 测试在 PG 上再跑一遍。
- **M7：** 另起仓库 `221b-agent`（FastAPI + LangGraph + langchain-mcp-adapters，`streamable_http` + Bearer 委托 token，checkpointer 用 `thread_id = case_id`），**照着 agent-sim 的 HTTP 契约**实现。agent-sim 就是它的验收样本。

---

## 7. `make demo` 剧本（M5 交付）

```bash
make demo-infra                              # docker compose up redpanda（只有 demo 需要）
B221_DEV_JWT_SECRET=dev go run ./cmd/b221 -conf ./configs  # 打开 kafka.enabled，seed_fixture=testdata/scenario_mule.json
go run ./cmd/agent-sim &                     # :7000
ALICE=$(go run ./cmd/devtoken -sub alice -roles analyst,mlro -tenant bank-hk-01)
BOB=$(go run ./cmd/devtoken -sub bob -roles mlro -tenant bank-hk-01)
curl -N -H "Authorization: Bearer $ALICE" :8000/v1/cases/case-2/events &   # 另开一个窗口看实时流
go run ./cmd/alert-sim -fixture testdata/scenario_mule.json                 # 1 created / 2 appended / 1 dup / 2 DLQ
curl -H "Authorization: Bearer $ALICE" :8000/v1/cases/case-2/graph          # 能看到同名候选边，没有自动合并
curl -XPOST -H "Authorization: Bearer $ALICE" :8000/v1/cases/case-2/investigate -d '{}'
# 实时流里依次出现：tool_called…finding.rejected(CLAIM_AMOUNT_MISMATCH)…finding.accepted
go run ./cmd/agent-sim -attack -case case-2                                  # 403 / schema 拒绝
curl -XPOST -H "Authorization: Bearer $ALICE" :8000/v1/cases/case-2/review/submit  -d '{"recommendation":"STR","expected_version":N}'
curl -XPOST -H "Authorization: Bearer $ALICE" :8000/v1/cases/case-2/review/approve -d '{"decision":"APPROVE",...}'  # 403 FOUR_EYES_VIOLATION
curl -XPOST -H "Authorization: Bearer $BOB"   :8000/v1/cases/case-2/review/approve -d '{"decision":"APPROVE",...}'  # CLOSED_STR
curl -H "Authorization: Bearer $ALICE" :8000/v1/cases/case-2/audit/verify   # ok=true
```

篡改审计链的演示放在测试 T3-03 里（memory 模式下进程外改不了数据）；现场可以运行 `go test -run TestFeed_TamperDetected -v`。

---

## 8. 给 Grok 的坑点清单（每次都附上）

1. Kratos HTTP 默认超时是 **1 秒**。必须从配置里设成 10 秒，否则 StartInvestigation 调用 agent 时会超时。
2. `srv.Handle` 或 `HandleFunc` 挂的原生路由**不经过 Kratos middleware**，所以鉴权放在 Filter 或者 Wrap 上。
3. go-sdk 的 `2026-07-28` 协议**只在 `Stateless: true` 时才接受**。
4. kfake 和 Kafka 的提交语义：先处理完，再提交；DLQ 写失败就不能提交。
5. memory 事务：在 tx 里调用 repo 不能再加锁（否则死锁）；事件在提交、释放锁之后才发布。
6. 投影即使在"重复告警"的路径上也要调用（幂等），否则投影失败后再也补不回来。
7. `encoding/json` 序列化 map 时会排序 key，哈希链就靠这一点保证确定性；payload 里不要放 struct 指针。
8. `time.Time` 统一 `.UTC()` 之后再哈希、再比较。
9. 生成代码不手改；proto 改了要重跑 `make api`。
10. 不要提前写 Later 清单里的任何东西。

---

## 9. M6 参考：PG schema（M0–M5 禁止实现）

和开发底稿 v2 §3.1 一致（`cases`、`alerts_seen`、`evidence`、`case_events` 带哈希链和 `published_at`、RLS）。M6 才启用。

---

# 文件二：`docs/测试方案.md`

## 1. 原则

| 原则 | 落地方式 |
|---|---|
| 一份剧本数据贯穿所有测试 | 全部用 `testdata/scenario_mule.json`，期望值见 §3 |
| 结果确定 | `FixedClock(fixture.now)` 和 `SeqIDGen`（case-1、case-2…；run-1…） |
| 不依赖外部服务 | Kafka 用 `kfake`；MCP 测试用 `httptest` 加 SDK 客户端；agent 用 agent-sim 或 fake runner |
| 测试名就是验收口径 | 函数名和本文件编号一一对应，Grok 不得改名 |
| 门禁 | `go test -race -count=1 ./...` 全绿；`internal/biz/...` 覆盖率 ≥ 80% |

## 2. 测试基础设施 `internal/testkit`（M1 交付）

| 组件 | 作用 |
|---|---|
| `LoadScenario(t) *Scenario` | 解析 fixture，把告警转成 `model.Alert`，提供 `Alert("AL-2")` 这类按 id 取数据的方法 |
| `FixedClock` / `SeqIDGen` | 实现 `model.Clock` / `model.IDGen` |
| `MintUserToken(sub, tenant, roles...)` / `MintDelegation(opts)` | 用测试密钥签发，可以篡改 aud、exp、act |
| `NewBiz(t, opts...) *Biz` | 用内存 store 组装全部用例，不起网络，供 biz 单测使用 |
| `NewInProcApp(t, opts...) *App` | HTTP、gRPC、Agent 门全部监听 :0；返回地址、生成的客户端、`Close()` |
| `FailingProjector{FailTimes:n}` / `FlakyHandler` | 故障注入 |
| `ConcurrencyProbe` | 包在 `AlertHandler` 外面，按 key 记录处理顺序和最大并发数 |
| `CaptureLogs(t) *bytes.Buffer` | 替换成 slog JSON handler，检查日志里有没有敏感信息 |
| `SSEReader(resp)` | 把 `data:` 行解析成 `CaseEvent` |

## 3. 剧本的期望值（golden）

把 seed 和 alerts 按顺序全部灌完后：

| 项 | 期望 |
|---|---|
| 案件 | `case-1`（seed，TH004）、`case-2`（HK001）；case-2 状态 NEW，证据 3 条（AL-1、AL-2、AL-3） |
| OpenOrAppend 结果 | AL-1 → created；AL-2 → appended；重复的 AL-1 → 和第一次相同（case-2，created）；AL-3 → appended |
| transacted 边 | 本租户共 6 条：t1–t5 加 t9；**t1 只有一条** |
| owns 边 | 4 条：张伟→HK001、陈美玲→HK002、Lucky Star→HK003、SOMCHAI→TH004 |
| same_name_candidate | 1 条：`subj:name:zhangwei` ↔ `subj:id:h-hk-01`，rule=latin_exact |
| link.suggested | case-2 上 1 条：other_case_id=case-1，via_node=acct:TH004 |
| Trace HK001→TH004（2026-03-15 全天） | 恰好 2 条：`[t1,t2,t4]`、`[t1,t3,t4]`，按这个顺序 |
| Trace HK001 开放式（max_hops=3） | 5 条：`[t1]`、`[t1,t2]`、`[t1,t3]`、`[t1,t2,t4]`、`[t1,t3,t4]`；**任何路径都不含 t5** |
| 开放式加 max_paths=2 | 2 条，truncated=true |
| Radix "Lucky Star Trading Ltd" [company,sanction] | 1 条命中 H-77，source_id=SAN-GDH-001 |
| Radix "张伟" [litigation] | 1 条命中 H-12；Radix "张伟" [sanction] → 0 条（合法的空结果） |

## 4. 用例清单

格式：**编号｜测试函数｜层｜前置 → 操作 → 期望**

### M0
| 编号 | 函数 | 层 | 前置 → 操作 → 期望 |
|---|---|---|---|
| T0-01 | `TestHealthz` | e2e | 起进程内 App → GET /healthz → 200 |
| T0-02 | `scripts/check_gen.sh` | CI | `make api config` 之后 `git diff --exit-code` 为空 |
| T0-03 | `TestConfigEnvOverride` | unit | 设置 `B221_DEV_JWT_SECRET=x` → 加载配置 → dev_secret 为 "x" |

### M1 adler
| 编号 | 函数 | 前置 → 操作 → 期望 |
|---|---|---|
| T1-01 | `TestOpenOrAppend_NewCaseCreated` | 空库 → 灌 AL-1 → created；state NEW；1 条证据；事件有 case.created 和 evidence.added |
| T1-02 | `TestOpenOrAppend_DuplicateAlertIdempotent` | 已灌 AL-1 → 再灌 AL-1 → ack 相同；证据数、持久事件数**不变** |
| T1-03 | `TestOpenOrAppend_SameKeyAppended` | AL-1 → AL-2 → appended，case_id 相同 |
| T1-04 | `TestOpenOrAppend_DedupScopedByTenantAndSource` | 两条 alert_id 相同、tenant 不同 → 两个案件；alert_id 相同、source 不同 → 不算重复 |
| T1-05 | `TestOpenOrAppend_InvalidAlert` | 表驱动：tenant、alert_id、case_key、source 为空或非法 → `INVALID_ALERT`；库里没有任何写入 |
| T1-06 | `TestOpenOrAppend_EvidenceRedacted` | 灌 AL-1 → 证据 summary 里不含 `h-hk-01`，不含 `5000000` |
| T1-07 | `TestOpenOrAppend_ProjectionRetryAfterFailure` | 用 FailingProjector{1}：第一次返回错误，案件已提交 → 再灌一次同一条告警 → 图里有 t1 的边 |
| T1-08 | `TestCaseRepo_VersionConflict` | Save 时 expectedVersion 用旧值 → `CASE_VERSION_CONFLICT` |
| T1-09 | `TestTx_RollbackUndoesWrites` | InTx 里 Save 之后返回错误 → Get 返回 `CASE_NOT_FOUND`；Hub 没收到事件 |

### M1 observation
| 编号 | 函数 | 前置 → 操作 → 期望 |
|---|---|---|
| T1-10 | `TestProject_TxnEdgeIdempotent` | 灌 AL-1、AL-2（都含 t1）→ `EdgeByTxn(t1)` 只有一条；第二次投影 t1 时 created=false |
| T1-11 | `TestProject_OwnsEdges` | 灌全部剧本 → owns 边和 §3 一致 |
| T1-12 | `TestProject_SameNameCandidateNotMerged` | 灌 AL-3 → 两个主体点都在，候选边 1 条，attrs.rule=latin_exact |
| T1-13 | `TestProject_LinkSuggestedAcrossCases` | 灌 seed 和 AL-2 → case-2 有 link.suggested（other=case-1，via=acct:TH004） |
| T1-14 | `TestProject_GraphPatchedOnlyWhenNew` | 第二次投影同一条告警 → 不产生新的 graph.patched |
| T1-15 | `TestTrace_MonotonicTime` | → §3 的 HK001→TH004 两条路径，任何路径不含 t5 |
| T1-16 | `TestTrace_OpenEnded` | → §3 的 5 条，顺序也一致 |
| T1-17 | `TestTrace_PathsCarryTxnIDs` | 每条 Path 的 `len(txn_ids) == len(node_ids)-1`，edge_ids 是 `txn:` 加 txn_id |
| T1-18 | `TestTrace_HardLimitRejected` | 表驱动：max_hops=7、max_paths=21、时间窗 32 天 → `QUERY_BUDGET_EXCEEDED` |
| T1-19 | `TestTrace_DefaultsApplied` | max_hops=0 → 按 4 跳执行 |
| T1-20 | `TestTrace_Truncated` | max_paths=2 → 2 条，truncated=true |
| T1-21 | `TestTrace_ExpandBudget` | 合成一张扇出 100×100 的图 → 不 panic，truncated=true，耗时 < 200ms |
| T1-22 | `TestTrace_NoCycle` | 合成 A→B→A 的图 → 路径内不重复节点 |
| T1-23 | `TestTrace_MinAmountAndCurrency` | min_amount=2,450,000 → 只剩 `[t1,t3,t4]` 这一条；currency=USD → 0 条 |
| T1-24 | `TestTrace_TenantIsolation` | 别的租户的 token → `FORBIDDEN_CASE`；别的租户同名账户的边不会出现在结果里 |
| T1-25 | `TestTrace_FromNotCaseMember` | from=HK999（不是本案成员）→ `FORBIDDEN_CASE` |
| T1-26 | `TestGetGraph_NeighborhoodCapped` | max_hops=4 → `QUERY_BUDGET_EXCEEDED`；合成 400 个点 → 最多返回 300 个，truncated=true |

### M1 radix 与传输层
| 编号 | 函数 | 前置 → 操作 → 期望 |
|---|---|---|
| T1-30 | `TestSearch_KindsWhitelist` | kinds=[foo] → `INVALID_ARGUMENT` |
| T1-31 | `TestSearch_EmptyIsValid` | "张伟" [sanction] → 空列表，没有报错 |
| T1-32 | `TestSearch_HitHasSource` | Lucky Star → H-77，source 和 source_id 都不为空 |
| T1-33 | `TestSearch_UnavailableNotEmpty` | name=UNAVAILABLE_TRIGGER → `RADIX_UNAVAILABLE`（**不是**空结果） |
| T1-34 | `TestAdoptHit_CreatesEvidence` | AdoptHit(H-77) → 证据 kind=hit，status=adopted，ref_id=SAN-GDH-001；有一条 evidence.added |
| T1-35 | `TestAdoptHit_NotFound` | hit_id=H-404 → `HIT_NOT_FOUND` |
| T1-40 | `TestHTTP_ErrorMapping` | GET /v1/cases/case-404 → 404，body 里 reason=CASE_NOT_FOUND，message 不含内部细节 |
| T1-41 | `TestGRPC_SameImplementation` | 同一个 GetCase 分别走 gRPC 和 HTTP → proto 结果相同 |
| T1-42 | `TestHTTP_Unauthenticated` | 不带 token、签名错、过期 → 401 UNAUTHENTICATED；/healthz 不需要 token |
| T1-43 | `TestAuthz_CrossTenant` | 别的租户的用户 GET case-2 → 403 FORBIDDEN_CASE |
| T1-44 | `TestAuthz_RoleRequired` | 没有 ingestor 角色调用 POST /v1/cases/ingest → 403 ROLE_REQUIRED |

### M2 Ingest（kfake）
| 编号 | 函数 | 前置 → 操作 → 期望 |
|---|---|---|
| T2-01 | `TestIngest_ConsumesAndCommits` | 写入 4 条剧本告警 → 处理完成后，消费组提交的 offset 等于 end offset |
| T2-02 | `TestIngest_OrderingPerKey` | 3 个 key × 10 条，交错写入 → ConcurrencyProbe 记录的每个 key 的处理顺序和写入顺序一致 |
| T2-03 | `TestIngest_NoConcurrentSameKey` | 同上，处理函数里 sleep 5ms → 每个 key 的最大并发为 1；不同 key 之间有并发（峰值 > 1） |
| T2-04 | `TestIngest_PoisonToDLQ` | 写入 `poison[0]` → DLQ 有 1 条，header reason=INVALID_ALERT；**没有重试**（handler 调用 0 次） |
| T2-05 | `TestIngest_RetryThenSuccess` | FlakyHandler 前 2 次失败 → 第 3 次成功；DLQ 为空 |
| T2-06 | `TestIngest_RetryExhaustedToDLQ` | 一直失败 → 调用 1+3 次；DLQ 有 1 条；原 offset 已提交；后续消息继续处理 |
| T2-07 | `TestIngest_RedeliveryIdempotent` | 处理完但不提交就 Close；新消费者重新消费 → 案件和证据数不变（靠 alerts_seen 去重） |
| T2-08 | `TestIngest_GracefulStop` | 处理中调用 Stop → 10 秒内返回，本批处理完，Start 返回 nil |
| T2-09 | `TestIngest_DLQWriteFailNoCommit` | 让 DLQ topic 写入失败 → 不提交，Start 返回错误 |
| T2-10 | `TestAlertSim_KeyedMessages` | alert-sim 写入 kfake → key 都是 `bank-hk-01:HK001`；value 能被 protojson 解析 |

### M3 事件流与审计
| 编号 | 函数 | 前置 → 操作 → 期望 |
|---|---|---|
| T3-01 | `TestFeed_MonotonicSeq` | 并发 50 次 Append → seq 严格递增，没有重复 |
| T3-02 | `TestFeed_HashChainValid` | 灌全部剧本 → VerifyAudit 返回 ok=true，events 等于持久事件数 |
| T3-03 | `TestFeed_TamperDetected` | 用测试钩子改掉第 k 条事件的 payload → ok=false，broken_at_seq=k |
| T3-04 | `TestFeed_RollbackNoEvent` | InTx 里 Append 后返回错误 → ListAll 里没有这条；Hub 没收到 |
| T3-05 | `TestWatch_ReplayAfterSeq` | 已有 N 条事件，after_seq=3 → 先收到 seq 4..N，顺序正确 |
| T3-06 | `TestWatch_NoGapNoDup` | 回放的同时并发 Append 20 条 → 客户端收到的 seq 是连续区间，没有重复（重复跑 100 次，开 -race） |
| T3-07 | `TestWatch_EphemeralLiveOnly` | Publish text_delta → 在线订阅者能收到；之后 after_seq=0 重连 → 回放里没有它 |
| T3-08 | `TestWatch_Unauthorized` | 不带 token → 401；别的租户 → 403 |
| T3-09 | `TestWatch_HeartbeatAndLifetime` | heartbeat=50ms、max_lifetime=300ms → 至少收到 3 次心跳，之后流被关闭 |
| T3-10 | `TestWatch_SSEWire` | HTTP GET /events → Content-Type 是 text/event-stream；每条 data 都能解析成 CaseEvent JSON |
| T3-11 | `TestVerifyAudit_HTTP` | GET /audit/verify → 200，ok=true |

### M4 Agent 门
| 编号 | 函数 | 前置 → 操作 → 期望 |
|---|---|---|
| T4-01 | `TestMCP_ToolsListExactlyWhitelist` | SDK 客户端调 ListTools → 名字集合**恰好**是那 5 个 |
| T4-02 | `TestMCP_InputSchemasGolden` | 每个工具的 inputSchema 和 `testdata/golden/tools.json` 一致；任何 schema 里都没有 uid、tenant、sub |
| T4-03 | `TestAgentDoor_NoToken` | 不带 token 访问 /mcp → 401 |
| T4-04 | `TestAgentDoor_WrongAudience` | aud=b221-api（用户 token）→ 401 |
| T4-05 | `TestAgentDoor_Expired` | exp 已过 → 401 |
| T4-06 | `TestAgentDoor_UnknownActor` | act=evil-agent → 401 |
| T4-07 | `TestMCP_CaseScopedToken` | case_id=case-2 的 token 调 get_case_brief(case-1) → 工具返回错误，reason=FORBIDDEN_CASE |
| T4-08 | `TestMCP_UIDFromTokenNotArgs` | 参数里多带 `"uid":"admin"` → SDK 的 schema 校验拒绝（或忽略这个字段）；审计里 actor_sub 仍然是 alice |
| T4-09 | `TestMCP_TraceBudget` | trace_funds max_hops=9 → QUERY_BUDGET_EXCEEDED |
| T4-10 | `TestMCP_OutputWhitelist` | get_case_brief 的原始 JSON 里不含 `id_no_hash`、`h-hk-01`、`tenant_id` |
| T4-11 | `TestMCP_ToolCallAudited` | 调用 3 次 → 3 条 agent.tool_called，actor_sub=alice，actor_act=agent-sim |
| T4-12 | `TestMCP_RadixSearchRegistersEvidence` | radix_search 返回的 evidence_id 在案件里能找到，status=retrieved |
| T4-20 | `TestGate_Uncited` | claims.uncited → issues 里有 CLAIM_UNCITED@0 |
| T4-21 | `TestGate_RefNotInCase` | 引用 t9（case-1 的交易）→ CLAIM_REF_NOT_IN_CASE，detail=TXN:t9 |
| T4-22 | `TestGate_AmountMismatch` | claims.bad_amount → CLAIM_AMOUNT_MISMATCH，detail 里含 "HKD 80,000" |
| T4-23 | `TestGate_AmountSumMatch` | good[1]（合计 49,000）→ 通过 |
| T4-24 | `TestGate_CurrencyMismatch` | "USD 50,000" 引用 t1 → CLAIM_AMOUNT_MISMATCH |
| T4-25 | `TestGate_AcceptedTransitions` | 全部 good → accepted；状态 PENDING_REVIEW；有一条 finding.accepted |
| T4-26 | `TestGate_RejectedKeepsState` | 含一条 bad → accepted=false；状态仍是 INVESTIGATING；有一条 finding.rejected |
| T4-27 | `TestGate_WrongState` | 状态为 NEW 时提交 → ILLEGAL_STATE_TRANSITION |
| T4-30 | `TestStart_ThreadIDIsCaseID` | Start → run.thread_id=case-2；run_id 不为空；状态 INVESTIGATING；fake runner 收到的 token 里 case_id=case-2、run_id 一致 |
| T4-31 | `TestStart_IdempotentActiveRun` | 连续 Start 两次 → 返回同一个 run_id；runner 只被调用 1 次 |
| T4-32 | `TestStart_AgentUnavailableCompensates` | runner 返回错误 → AGENT_UNAVAILABLE；状态回到 NEW；有 agent.run_failed |
| T4-33 | `TestRunEvents_TextDeltaToWatchers` | POST events（text_delta）→ 在线 WatchCase 收到 ephemeral=true 的事件；持久事件里没有它 |
| T4-34 | `TestRunEvents_RunIDMismatch` | token 里的 run_id 和路径不一致 → 403 |
| T4-35 | `TestDelegation_ClaimsShape` | 解析签发的 token → sub、act、aud=b221-agent、tenant、case_id、run_id、exp 都在，且有效期 ≤ 600 秒 |
| T4-40 | `TestE2E_AgentSimHappyPath` | 进程内 App 加 agent-sim（httptest）→ Start → 60 秒内状态变成 PENDING_REVIEW；事件序列里**先有** finding.rejected（AMOUNT_MISMATCH）**再有** finding.accepted；tool_called 恰好 5 次（brief、trace、radix、propose×2） |
| T4-41 | `TestE2E_AgentSimAttack` | `-attack` 模式 → 跨案调用收到 FORBIDDEN_CASE；塞 uid 的调用被拒绝或忽略；案件状态不受影响 |

### M5 状态机与四眼
| 编号 | 函数 | 前置 → 操作 → 期望 |
|---|---|---|
| T5-01 | `TestStateMachine_TransitionTable` | 7×7 的全部组合表驱动：合法迁移成功，其余返回 ILLEGAL_STATE_TRANSITION |
| T5-02 | `TestSubmitReview_RequiresAnalyst` | 只有 mlro 角色的人提交 → ROLE_REQUIRED；状态不是 PENDING_REVIEW → ILLEGAL_STATE_TRANSITION |
| T5-03 | `TestApprove_FourEyesViolation` | alice（analyst+mlro）提交后自己批准 → FOUR_EYES_VIOLATION；状态不变 |
| T5-04 | `TestApprove_STRCloses` | alice 提交 STR，bob 批准 → CLOSED_STR；有 review.approved |
| T5-05 | `TestApprove_FPCloses` | 提交 FP，bob 批准 → CLOSED_FP |
| T5-06 | `TestApprove_ReturnToInvestigating` | bob 选 RETURN → INVESTIGATING；有 review.returned |
| T5-07 | `TestReview_VersionConflict` | expected_version 用旧值 → CASE_VERSION_CONFLICT |
| T5-08 | `TestClosedCase_NewAlertOpensNewCase` | case-2 结案后再来一条 HK001 的告警 → created，生成新的 case-3 |
| T5-09 | `TestE2E_FullDemo` | 按 §7 剧本的 9 步在进程内全部跑通（Kafka 用 kfake）；最终 VerifyAudit ok=true |

## 5. 横切专项

| 编号 | 函数 / 命令 | 检查内容 |
|---|---|---|
| TX-01 | `go test -race -count=1 ./...` | 没有数据竞争 |
| TX-02 | `TestNoSecretsInLogs` | 跑一遍 T4-40，再看捕获的日志：不含 `Bearer `、`eyJ`（JWT 前缀）、`h-hk-01` |
| TX-03 | `TestInternalErrorsNotLeaked` | repo 注入 `errors.New("pq: connection refused at 10.0.0.5")` → 对外 message 固定为 "internal error"，reason=INTERNAL |
| TX-04 | `TestArch_BizImports` | 用 `golang.org/x/tools/go/packages`，或者解析 `go list -deps -json ./internal/biz/...` → biz 不 import `api/b221`、`internal/server`、`internal/data`、`kratos/v3/transport` |
| TX-05 | `FuzzDecodeAlert` / `FuzzGateAmountRegex` | 随机输入不 panic；金额解析和 `strconv` 实现的参考函数结果一致 |
| TX-06 | `BenchmarkTraceFunds5k` | 合成 5000 个点、15000 条边 → 单次 p99 < 50ms（只作参考，不卡 CI） |

## 6. 需求追溯（面试时可以直接拿出来）

| 业务或合规要求 | 由哪些测试证明 |
|---|---|
| 告警至少一次投递也不重复立案 | T1-02、T1-04、T2-07 |
| 同一主体的告警有序、不并发 | T2-02、T2-03 |
| 毒消息不卡主流程 | T2-04、T2-06、T2-09 |
| 资金路径必须时间单调，查询要封顶 | T1-15、T1-18、T1-21、T4-09 |
| 多语言名字不擅自合并 | T1-12 |
| 跨案件发现钱骡 | T1-13 |
| 外查失败不能当成"未命中" | T1-33 |
| 防幻觉：结论必须挂证据，金额要对得上 | T4-20～T4-26、T4-40 |
| 混淆代理人防护：uid 只来自 token，token 绑定案件 | T4-03～T4-08、T4-41 |
| 数据出库前裁剪 | T4-10、T1-06 |
| 四眼原则 | T5-03 |
| 审计不可篡改，可以回放 | T3-02、T3-03、T3-05、T3-06 |
| 白板断线续传不丢事件 | T3-06、T3-07 |
| 分层不越界 | TX-04 |

## 7. CI 门禁（`make test`）

```bash
scripts/check_gen.sh                   # T0-02
go vet ./...
go test -race -count=1 ./...
go test -coverprofile=c.out ./internal/biz/... && go tool cover -func=c.out | tail -1   # biz ≥ 80%
go test -run XXX -fuzz=FuzzDecodeAlert -fuzztime=20s ./internal/server/
```

---

### 相比上一版改了什么

1. Grok 提到的几个工程问题都在 §1 里定下来了：模块名、buf 配置、wire、要不要用内存、`thread_id` 和 `run_id` 分工、`b221` 的命名。
2. 删掉了五个不影响 demo 的部分：守恒过滤、request_human、实体合并、特征打分、playbook。MCP 工具从 9 个减到 5 个，proto 只剩 1 个文件，HTTP 路径里不再用冒号。
3. Kafka 测试改用 franz-go 自带的 `kfake`，不用起 docker。franz-go v1.22.3 要求 Go 1.26，所以 Go 版本也跟着锁到 1.26。
4. 我自己补了一个隐蔽的 bug：投影失败后，Kafka 重投的告警会被当成重复直接跳过，结果那几笔交易永远进不了图。现在重复告警也会重新投影一次（投影本身是幂等的），测试 T1-07 专门覆盖这一点。
5. 委托 token 现在绑定单个案件（`case_id` 写在 token 里），agent 只能碰这一个案子，测试 T4-07 覆盖。

### 用之前要确认的几件事

- **我只做了版本核对，代码一行都没编译过。** 已核实的有：Kratos v3.0.0（2026-06）、franz-go v1.22.3（要求 Go 1.26）、MCP go-sdk v1.7.0（新协议要求 `Stateless: true`）。kfake、go-sdk 的具体函数，以及 v3 生成器对 SSE 的实际行为，都标了 `// VERIFY:`，Grok 要先用 `go doc` 核对再写。
- **SSE 有兜底方案。** 如果 v3 生成的 SSE 过不了 T3-10，M3 已经写好手写路由的退路。
- **Python agent 仍不在这个仓库。** M7 要另起仓库，照着 agent-sim 的 HTTP 契约实现。

建议先把 M0 + M1 交给 Grok。M1 跑通，案件、图和资金追踪就能演示了，后面每个里程碑都是在这之上加功能。