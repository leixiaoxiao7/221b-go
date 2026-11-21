我会按“二面能跑通、Tech Lead 能讲清、以后能接白板”的目标重做：先核对公司公开业务和 Kratos/MCP 的关键能力，再重点修正初稿里的事务一致性、消息保序、Agent 运行与权限边界，最后给出明确的中间件选型、代码骨架和分阶段验收计划。

## 先给结论

**保留“一个 Kratos 工程、模块化单体、Python Agent 独立进程”的方向，但必须重写第一刀的范围和一致性设计。**

你的初稿适合学习 Kratos 分层，**还不适合拿去做 Tech Lead 二面的主 Demo**。最大的问题不是功能少，而是：

- 真正体现 Go + Agent 联动的 MCP、运行恢复、草稿回写全部被推迟；
- 内存案件与内存图没有原子性，却试图对外承诺失败可重试；
- `case_id`、Agent 会话、调查运行混成一个标识；
- “时间向前的路径”容易被讲成“已经证明同一笔钱流过去”；
- 白板被当成最后加的 SSE 页面，而不是有版本、有证据定位的调查工作台。

我建议你做成：

> **221b Investigation Workbench：面向跨境付款告警的、证据驱动、可恢复、可人审的 AI 联合调查工作台。**

主线紧扣：

**中英混合付款报文 → 告警归并 → 账户交易图 → 时序路径与规则特征 → Radix 情报候选 → Agent 引证草稿 → 分析师复核 → MLRO 签核。**

**最强的设计不是中间件最多，而是能解释：为什么这样切、失败后怎么办、模型凭什么这样说、谁有权批准。**

下面这份可以作为新版 `开发计划.md` 的主体。

> **材料边界**：我参考的是你贴出的三份正文，没有直接读取到职位 PDF、`examples` 或你的原仓库。因此下面是设计建议，不是对那些文件中代码的核验。公开产品定位已对照公司官网与香港金融科技协会资料；所有内部表结构、API 和技术选型都是本 Demo 的设计，不代表 221b 的实际内部架构。

---

# 一、先纠正对公司业务的映射

公司公开产品确实支持你选的方向，但实现不能只做“三个模块的 CRUD”。

| 公开产品/能力 | Demo 应体现的价值 | 对应模块 |
|---|---|---|
| **Adler** | 接银行告警、收集材料、管理调查与人审流程 | `adler` |
| **Observation** | 主体、账户、事件形成可解释网络；展开关联、追踪交易路径 | `observation` |
| **Radix** | 中国诉讼、资产、公司关联，以及 PEP/制裁等外查 | `radix` |
| **AI Co-Investigator** | 在白板中理解调查问题，调用受限工具，生成引证草稿 | `copilot` |
| 跨境报文能力 | 中英混合名称、简称和实体候选解析；输出风险理由 | `ingestion` + 实体解析能力 |

官网对 BOCHK 获奖方案的描述特别贴合你的演示：**处理中英混合跨境付款报文、解析简称和多语言实体、标记风险并解释理由，人负责最终判断。**[1][2]

因此不要演示一个泛用的“问答机器人查图”。

**应演示一个具体调查任务：**

> 一条跨境付款告警中，付款备注出现中英混合公司简称。系统发现收款账户存在短时间多入少出、快速转出和公司关联候选。Agent 调用确定性工具，整理证据与待核实项，生成供分析师复核的调查草稿。

这里面同时覆盖了公司业务、Go 数据处理、图算法、Agent、白板、人审和可靠性。

---

# 二、初稿必须修改的十个地方

| 初稿设计 | 问题 | 新设计 |
|---|---|---|
| 第一刀主要做内存案件与图 | 重启即丢，无法有说服力地演示恢复和审计 | **第一刀直接 PostgreSQL**；内存实现仅用于单元测试 |
| 先去重、再写案、再写图 | 并发竞态；写案成功、写图失败后重试可能被去重挡掉 | 入口去重、归并、事实写入、审计在同一事务 |
| `alert_id` 全局去重 | 不同银行/来源可能撞号；同 ID 可能有修订 | 按租户、来源、外部 ID、来源修订建幂等契约 |
| Kafka 永远 `key=case_id` | 首次接入还没有案件；不同流有不同排序边界 | 接入按稳定业务键；案件事件才按案件键 |
| 失败进 DLQ 后继续 | 可能越过前置失败事件，产生不完整调查结果 | 对有顺序依赖的聚合隔离、检查版本缺口 |
| `thread_id=case_id` | 多轮调查、重试和对话互相污染 | 分开 `case_id`、`run_id`、`conversation_id` |
| `StartInvestigation` 只改 `running` | 没有真正交付 Agent 联动 | 创建持久运行任务，由 Python 执行并回写 |
| `GetGraph` 同时承担所有查询 | 缺少起点、时间窗、不同查询语义 | 拆成邻域、关系路径、时序交易路径 |
| MLRO 采纳后立即改动作权重 | 人审采纳不等于动作有效，容易形成策略漂移 | 记录反馈，离线评估、审批发布新版本 |
| 白板只转发 Agent 文本 | 刷新即丢，无法定位证据，可能泄漏敏感内容 | 持久事件、引用定位、建议图层、断线续传 |

其中最严重的是这个失败序列：

```text
1. alert_id 被标记为已处理
2. 案件写入成功
3. 图写入失败
4. API 返回错误
5. 上游重试
6. 命中去重，直接返回成功
7. 图永远缺失
```

**这不是以后加数据库就自然消失的问题，必须先设计好事务边界。**

---

# 三、最终架构：一个 Go 后端，两个执行域

## 3.1 推荐架构图

```mermaid
flowchart TB
    FE["调查白板<br/>React + TypeScript + Cytoscape.js"]
    BANK["银行告警 / 交易 / 付款报文"]
    KAFKA[("Kafka<br/>增强配置启用")]

    subgraph GO["一个 Kratos 进程"]
        HTTP["HTTP API / SSE<br/>用户身份"]
        GRPC["gRPC<br/>内部服务身份"]
        MCP["MCP Streamable HTTP<br/>Agent 委托身份"]
        ING["接入 Adapter"]
        UC["应用用例<br/>事务、授权、编排"]
        AD["Adler<br/>案件 / 证据 / 人审"]
        OB["Observation<br/>关系 / 时序路径 / 特征"]
        RA["Radix<br/>外查 / 候选 / 来源快照"]
        CO["Copilot<br/>运行 / 草稿 / 引证校验"]
        WK["后台 Worker<br/>派发 / 租约 / Relay"]
    end

    PG[("PostgreSQL<br/>业务事实 / 图事实 / 运行 / 审计 / 事件")]
    PY["Python Agent Worker<br/>LangGraph + MCP Client"]
    CP[("Checkpoint Schema<br/>独立数据库角色")]
    EXT["银行 Adapter / Radix Provider"]
    GRAPH[("Neo4j<br/>后续图查询投影")]

    FE --> HTTP
    HTTP --> UC
    GRPC --> UC
    MCP --> UC
    BANK --> ING
    BANK -.-> KAFKA
    KAFKA -.-> ING
    ING --> UC

    UC --> AD
    UC --> OB
    UC --> RA
    UC --> CO
    UC --> PG

    WK --> PG
    WK -->|"持久任务派发"| PY
    PY -->|"受限工具调用"| MCP
    PY --> CP
    PY -->|"进度 / 心跳 / 结果提交"| HTTP

    RA --> EXT
    WK -.->|"Outbox 投影"| GRAPH
    OB -.-> GRAPH
```

关键点：

1. **Go 是业务事实、授权、任务状态与人审结果的权威入口。**
2. **Python 是调查执行器，不是案件数据库的另一个写入者。**
3. Python 只能直接访问自己的 checkpoint schema，不能查写业务表。
4. 图查询、外查和草稿提交均经过 Go 的业务规则。
5. 白板只连接 Go，不直接连接 Python、Kafka 或图库。

## 3.2 不把“一份 service”当成架构信仰

**一个工程、一个进程：保留。**

**永远只能有一个 protobuf service：没必要。**

为了兼容你的初稿，第一版可以继续一个 `InvestigationService`，通过文件组织契约；未来随着接口增长再分为：

- `CaseService`
- `GraphService`
- `InvestigationRunService`
- `WhiteboardService`

**增加 protobuf service 不等于拆微服务。** 部署边界、领域边界和 RPC 声明边界是三件事。

---

# 四、中间件：明确选什么，而不是“以后再说”

## 4.1 我的最终选型

| 能力 | 选择 | 首版状态 | 选择原因 |
|---|---|---|---|
| Go 服务框架 | **Kratos v3，固定已验证版本** | 必做 | 契约优先，HTTP/gRPC 共用实现 |
| 主数据库 | **PostgreSQL** | 必做 | 案件、证据、图事实、任务、审计保持单事务 |
| Go 数据访问 | **`pgx` + `sqlc`** | 必做 | 事务、租约、锁和查询清楚可见；SQL 可审查 |
| 数据迁移 | **`goose`** | 必做 | 简单、版本化、适合 SQL-first |
| Agent 编排 | **LangGraph + PostgreSQL checkpointer** | 必做 | 演示中断、恢复、状态化调查 |
| 工具协议 | **官方 Go MCP SDK + Python MCP SDK** | 必做 | 标准工具协议，不自研 JSON-RPC |
| 流式推送 | **SSE + PostgreSQL 持久事件** | 必做 | 支持进度推送和断线补发 |
| 告警流 | **Apache Kafka，开发用单节点 KRaft** | 增强配置 | 对接持续流、重放、多消费者；不是 Agent 任务队列 |
| 独立图引擎 | **Neo4j 查询投影** | 后续演进 | 适合属性图探索；必须经过业务查询基准验证 |
| 白板图渲染 | **Cytoscape.js** | 最小页面即可 | 比通用流程图组件更贴近网络调查 |
| 前端状态 | **TanStack Query + 轻量本地状态** | 页面阶段 | 分开服务端状态与画布交互状态 |
| 可观测性 | **OpenTelemetry + Collector** | 基础埋点必做 | 贯穿 Go、Agent、工具调用 |
| 原始大文件 | **S3 兼容对象存储** | 文件场景后加 | 数据库保存来源、hash 与引用，不塞完整大文件 |
| 身份提供方 | **对接 OIDC；本地 dev issuer** | 最小身份必做 | 不为 Demo 强行部署完整身份平台 |

**没有真实压测前，不给出“PG 能跑多少 QPS”“多少边后必须换图库”之类数字。**

## 4.2 为什么首版不同时启动 Kafka、Neo4j、Redis、RabbitMQ、Temporal？

因为它们解决的不是同一个问题：

- **Kafka**：持续事件流与重放。
- **Neo4j**：复杂属性图查询。
- **Redis**：缓存、短期协调、热点数据。
- **RabbitMQ**：任务路由与消息确认。
- **Temporal**：跨服务的持久工作流编排。

你的首版只需要：

> **可靠保存事实、执行一次可恢复调查、返回可引用草稿。**

PostgreSQL 持久任务表加 LangGraph checkpoint 已经能完成这个闭环。

**因此建议两个运行配置：**

```text
core:
  Go + Python + PostgreSQL
  可选最小前端
  必须稳定跑通全部主线

stream:
  core + Kafka
  演示告警流接入、重投和消费恢复

graph:
  后续再加 Neo4j
  演示异步投影和查询水位
```

这些是建议的交付配置，不是已经实现的启动命令。

<details>
<summary><strong>展开：为什么不按初稿增加 RabbitMQ，以及图库为什么选 Neo4j</strong></summary>

### 不增加 RabbitMQ

“Kafka 扛告警、RabbitMQ 发一封回执”不是必要规则。

RabbitMQ 也能承载持续流；Kafka 也能传递处理结果。选型要看消费模型、重放、路由和运维，而不是“洪流 vs 一封信”。

本方案：

- Agent 调查任务：PG 持久任务。
- 前端通知：持久事件 + SSE。
- 跨服务领域事件：需要时走 Kafka。

没有增加第二套消息系统的收益。

### 图引擎明确选 Neo4j，但不伪装成公司现有技术

理由是：

- 属性图模型与调查网络较匹配；
- 参数化 Cypher、驱动与可视化生态适合原型；
- 便于展示关系探索和图投影。

但不承诺 Neo4j 对所有时序资金查询都自动最优，也不假设任意版本都具备生产所需的多租户、集群和安全能力。

生产前必须核对：

- 版本和许可；
- 可用性与备份方案；
- 租户隔离要求；
- 真实多跳查询基准；
- 路径爆炸和高连接账户场景。

不默认选择 NebulaGraph：当前没有明确的分布式图规模要求。

不选择 PostgreSQL 图扩展作为首版依赖：避免额外的扩展兼容与部署约束。

</details>

---

# 五、代码结构：保留 Kratos 分层，补上应用编排

初稿有一个代码层面的循环依赖风险：

- `adler` 调 `observation`；
- `observation.UpsertFromAlert` 又接收 `adler.Alert`；
- 两边直接 import 后容易成环。

修正：**输入归一化与跨模块编排放在应用用例；Observation 接收自己的图事实，不接收 Adler 内部实体。**

```text
investigation-workbench/
├── api/investigation/v1/
│   ├── investigation.proto
│   ├── adler.proto
│   ├── observation.proto
│   ├── radix.proto
│   ├── copilot.proto
│   ├── whiteboard.proto
│   └── errors.proto
├── cmd/investigation/
│   └── main.go
├── configs/
├── migrations/
├── internal/
│   ├── conf/
│   ├── server/
│   │   ├── http.go
│   │   ├── grpc.go
│   │   ├── mcp.go
│   │   ├── sse.go
│   │   └── workers.go
│   ├── service/
│   │   ├── investigation.go
│   │   └── mcp/
│   │       ├── registry.go
│   │       ├── read_tools.go
│   │       └── draft_tools.go
│   ├── biz/
│   │   ├── app/                 # 跨模块用例、事务边界
│   │   ├── adler/
│   │   ├── observation/
│   │   ├── radix/
│   │   ├── copilot/
│   │   ├── whiteboard/
│   │   ├── identity/            # 已认证主体与授权接口
│   │   └── evidence/            # 证据引用与来源契约
│   └── data/
│       ├── postgres/
│       │   ├── queries/
│       │   └── generated/
│       ├── queue/
│       ├── graph/
│       ├── adapters/
│       │   ├── bank_a/
│       │   ├── bank_b/
│       │   └── radix/
│       └── agent/
├── agent/
│   ├── app/
│   ├── workflows/
│   ├── tools/
│   └── tests/
├── web/
├── fixtures/
│   ├── cross_border/
│   ├── false_positive/
│   └── adversarial/
├── tests/
│   ├── integration/
│   ├── contract/
│   └── e2e/
└── deploy/
    └── compose.yaml
```

说明：

- Go 仍然只有一个应用入口。
- Python 可以放同一仓库，方便面试一键启动，但仍是独立进程。
- 不需要为了“语言不同”就拆多个仓库。
- protobuf 的 package 使用合法名称，例如 `investigation.v1`，不要直接声明 `package 221b.v1`。
- 第一版用显式构造函数装配就够了，不必为 DI 额外引入复杂度。

依赖方向：

```text
server → service / MCP adapter → biz/app → 领域模块
data → 实现 biz 中定义的端口
```

`biz` 不依赖 HTTP、MCP、protobuf 或 SQL。

---

# 六、Adler：先把案件、告警、证据、审计分清

## 6.1 核心对象

| 对象 | 职责 |
|---|---|
| `AlertReceipt` | 外部输入的接收与幂等记录 |
| `Case` | 案件归属、生命周期、事实版本 |
| `EvidenceItem` | 一份可引用、带来源的证据 |
| `InvestigationRun` | 一次 AI 调查执行 |
| `Draft` | 某次执行产生的候选报告 |
| `Review` | 人对指定版本草稿的决定 |
| `AuditRecord` | 谁在什么授权下做了什么 |
| `DomainEvent` | 已提交的业务变化，供通知或投影 |
| `OutboxDelivery` | 某事件向某目的地的投递进度 |

**不要把审计、领域事件、Outbox 投递状态写成同一种记录。**

原因：

- 审计需要保留操作者与依据；
- 领域事件描述业务变化；
- 投递状态需要更新重试次数和完成时间。

**“只追加的审计表”与“不断更新的投递状态”必须分开。**

## 6.2 幂等与归并是两件事

### 幂等

建议入口键：

```text
tenant_id
source_system
external_alert_id
source_revision
```

同一键：

- 相同规范化 payload hash：返回最初处理结果；
- 不同 payload hash：返回 `IDEMPOTENCY_CONFLICT`；
- 上游提供明确新修订：接收为新版本，保留旧版。

不能只按 hash 去重，否则两条真实但内容相同的交易可能被错误合并。

### 归并

归并键是版本化业务规则计算出来的，例如：

```text
tenant + primary_account + alert_family + active_case_window
```

不是永远“同一个账户只允许一个案件”。

实际需要考虑：

- 已结案后是否新开；
- 不同风险类型是否并案；
- 合并窗口；
- 人工拆案；
- 同一交易涉及多个调查。

Demo 可以简化规则，但要记录 `merge_policy_version`。

## 6.3 接入事务

建议的事务边界：

```text
BEGIN
  1. 插入 AlertReceipt；依靠唯一约束解决并发重送
  2. 按归并策略锁定/查找案件
  3. 建案或追加；推进事实版本
  4. 写入证据与交易事实
  5. 写入本地关系事实
  6. 写 AuditRecord
  7. 写 DomainEvent
  8. 若策略要求自动调查，创建持久 Run
COMMIT
```

这里没有银行 HTTP、Radix HTTP 或 LLM 调用。

**不要在数据库事务中等待外部系统。**

外部调用先形成任务，完成后再通过短事务保存结果；来源失败保存为失败状态，不伪装为“未命中”。

## 6.4 状态分成两组

**案件状态：**

```text
OPEN → IN_REVIEW → CLOSED
              ↘ RETURNED / OPEN
```

**Agent 运行状态：**

```text
QUEUED → RUNNING → SUCCEEDED
               ↘ FAILED
               ↘ CANCELLED
```

暂停等待澄清可再增加 `WAITING_INPUT`。

“草稿已生成”等于运行完成，**不等于案件结案**。MLRO 审核属于案件流程，不应该让一个 Agent 进程一直挂着等待签字。

---

# 七、Observation：不是画图，而是管理有来源的关系

## 7.1 三类图内容必须区分

| 类别 | 示例 | 能否直接作为已确认事实 |
|---|---|---|
| 来源事实 | 账户 A 向 B 转账；KYC 声称某主体拥有账户 | 可以引用，但仍保留来源与修订 |
| 候选关联 | 中文名与英文简称可能对应；可能是同一人 | **不能自动确认** |
| 分析结果 | 时序路径、快速过账特征、疑似分层模式 | 是派生结果，不是原始事实 |

特别注意：

- `same_name` 不等于 `same_person`。
- 名字相似度高不等于制裁名单实体命中。
- `layer` 不应该作为无来源的银行事实边写进图。
- 模型判断不应覆盖原始名称、证件信息或交易金额。

## 7.2 交易模型：保留单笔事件

首版建议关系表明确存交易，不把所有内容塞进一张通用 JSONB 边表。

```text
transactions:
  transaction_id
  tenant_id
  source_system
  external_transaction_id
  revision
  from_account_id
  to_account_id
  amount
  currency
  occurred_at
  recorded_at
  status
  source_evidence_id
```

配合：

- `entities`
- `entity_aliases`
- `accounts`
- `relationships`
- `case_evidence_links`
- `case_fact_links`
- `entity_match_candidates`

画布中可以显示为：

```text
Account A ── Transaction T1 ──▶ Account B
```

或者简化为带交易 ID 的多重有向边。

**同一对账户间十笔交易，必须保留十笔交易，不能只剩一条合计边。**

金额使用 PostgreSQL `NUMERIC`，Go 侧使用定点/十进制类型或精确字符串转换；禁止用 `float64` 做金额计算。

## 7.3 查询接口分开

| 能力 | 接口 | 语义 |
|---|---|---|
| 白板展开 | `ExpandNeighborhood` | 指定起点和边类型的有界邻域 |
| 关系联系 | `FindConnectionPaths` | 最少跳等关系连通问题 |
| 交易追踪 | `TraceTemporalFlows` | 满足时间窗与顺序约束的交易路径 |
| 特征提取 | `ComputeInvestigationFeatures` | 入出金额、对手数、过账时延等 |

原来的 `GetGraph(caseID,maxHops)` 无法充分表达这四件事。

建议领域请求形状：

```go
type TraceRequest struct {
    CaseID          string
    SnapshotID      string
    StartAccountID  string
    EndAccountID    string
    FromTime        time.Time
    ToTime          time.Time
    Currency        string
    MaxHops         int
    MaxPaths        int
    MaxExpandedEdges int
}
```

这些都是业务参数；租户和操作者从认证上下文取得。

## 7.4 时序路径不等于资金归因证明

交易时间需要满足：

$$
t_{i+1} \ge t_i
$$

同时考虑：

- 最大停留时间；
- 币种；
- 已冲正/撤回状态；
- 时间精度；
- 来源是否有同时间戳下的顺序号。

**但是：满足这些条件，只能证明“存在一条时间兼容的交易链”，不能证明后面转出的就是前面那笔钱。**

因为账户可能：

- 原本有余额；
- 收到多笔混合资金；
- 分拆付款；
- 兑换币种；
- 扣除手续费。

因此首版返回：

```text
path_semantics = TEMPORAL_CONNECTIVITY
attribution_method = NONE
```

报告用语是：

> “发现一条时间顺序兼容的交易路径，建议进一步核对账户余额及资金归因。”

不要写：

> “已证明该笔资金经三层洗钱。”

FIFO、比例归因等作为后续明确算法，而不是隐藏在模型叙事里。

## 7.5 查询必须有计算预算

以下是 **Demo 配置示例，不是生产性能承诺**：

| 限制 | 示例值 |
|---|---:|
| 默认跳数 | 3 |
| 最大跳数 | 5 |
| 默认时间窗 | 72 小时 |
| 最大路径数 | 20 |
| 最大展开边数 | 5,000 |
| 查询超时 | 2 秒 |

返回必须带：

- `truncated`
- `truncation_reason`
- `snapshot_id`
- `facts_revision`
- `algorithm_version`

**“没找到”与“因为超限没查完”必须是不同结果。**

---

# 八、Go × Agent：这才是二面主角

## 8.1 不把恢复建立在一次 HTTP 启动请求上

推荐模型：

1. 用户请求启动调查。
2. Go 在事务中创建 `InvestigationRun`、快照清单和待执行任务。
3. 返回 `202 Accepted` 与 `run_id`。
4. Go 后台派发器用短租约领取任务。
5. 派发器调用 Python 的启动接口。
6. Python 按 `run_id` 幂等受理，执行 LangGraph。
7. Python 通过受限工具读数据，提交进度与最终草稿。
8. Go 验证租约、版本和引证后保存。

**REST 仍然可用，但可靠性来自持久任务和幂等受理，不来自“用了 REST”。**

另一种同样可行的实现是 Python 通过 Go 的内部领取 API 拉任务。首版二选一即可，不要同时实现两套。

## 8.2 标识设计

| 标识 | 含义 |
|---|---|
| `case_id` | 案件 |
| `run_id` | 一次调查执行 |
| `conversation_id` | 白板上的一段对话 |
| `attempt` | 同一运行的执行尝试 |
| `checkpoint_id` | Python 工作流恢复位置 |
| `snapshot_id` | 本次运行可使用的输入集合 |
| `fence` | 防止过期执行器写入的单调令牌 |

首版可令 LangGraph `thread_id = run_id`。

如果以后要做长对话，可以用独立 `conversation_id`，但必须定义同一对话下的串行规则，不能让多个运行随意改同一个 checkpoint。

## 8.3 租约不够，还要 fencing

只有 `lease_until` 会留下漏洞：

```text
Worker A 卡住
→ 租约过期
→ Worker B 接手
→ Worker A 恢复
→ 两者都提交结果
```

所以每次重新领取递增 `fence`。进度、心跳、草稿提交必须匹配当前 `fence`。

旧执行器即使恢复，也会收到：

```text
RUN_LEASE_LOST
```

**不能只阻止旧草稿写入，还要避免旧执行器继续写同一个 checkpoint。**

可以按执行尝试隔离 checkpoint namespace，恢复时从最后确认的 checkpoint 建新尝试；旧尝试的数据不再作为当前运行输入。

## 8.4 固定输入快照，而不只是记录一个版本号

运行启动时固化：

- 证据 ID 及修订；
- 交易事实修订；
- 图查询范围；
- 已有外查快照；
- playbook 版本；
- 规则版本。

MCP 读工具默认从该快照读取。

**仅保存 `case_version=7`，但所有工具仍读取最新数据，不叫快照。**

运行中新增的 Radix 查询结果，作为本次运行的外部证据快照登记；不偷偷改变原始输入。

新告警到达后：

- 旧草稿可以保留；
- 标记 `STALE_INPUT`；
- 正式人审不能无提示采纳；
- 用户可创建新运行，或明确复核差异。

## 8.5 Agent 工作流不要做成无限自由循环

建议固定主干：

```text
LoadSnapshot
→ ParseQuestion
→ SelectPlaybook
→ ExecuteBoundedQueries
→ OptionalExternalSearch
→ ComputeDeterministicFeatures
→ ComposeStructuredDraft
→ ValidateCitations
→ SubmitDraft
```

Agent 可在白名单内选择是否外查、调用哪些查询模板，但不能：

- 自由生成 SQL/Cypher 并执行；
- 临时发明工具；
- 自己增加权限；
- 直接完成 MLRO 签核；
- 自动提交外部监管报告；
- 修改银行账户状态。

首版预算示例：

- 工具调用次数；
- 总运行时长；
- 单次外查时间；
- 输入/输出 token；
- 每租户并发数。

超限显式结束并保留已完成材料，不无限重试。

---

# 九、MCP 工具契约：少而完整

## 9.1 推荐工具集

| 工具 | 作用 | 写权限 |
|---|---|---|
| `get_case_context` | 读取本次授权快照中的案件摘要 | 无 |
| `expand_neighborhood` | 查询有界邻域 | 无 |
| `trace_temporal_flows` | 查时间兼容交易路径 | 无 |
| `compute_case_features` | 确定性特征计算 | 无 |
| `search_external_intelligence` | 通过 Radix Adapter 外查 | 保存查询快照，不代表采纳命中 |
| `get_evidence_excerpt` | 获取已授权证据片段 | 无 |
| `submit_investigation_draft` | 提交带引证候选草稿 | 仅草稿 |

**不要提供：**

- `execute_sql`
- `execute_cypher`
- `fetch_any_url`
- `update_case`
- `approve_case`
- `submit_str`

`tools/list` 是否展示工具不是安全边界。客户端可以猜名字，`tools/call` 必须重新授权。

## 9.2 草稿应该结构化

```json
{
  "run_id": "run-demo-01",
  "snapshot_id": "snap-demo-07",
  "findings": [
    {
      "kind": "TEMPORAL_TRANSFER_CHAIN",
      "statement": "发现三跳、时间顺序兼容的交易链，资金归因尚待核实。",
      "evidence_refs": [
        {"evidence_id": "ev-tx-01", "revision": 1},
        {"evidence_id": "ev-tx-02", "revision": 1},
        {"evidence_id": "ev-tx-03", "revision": 1}
      ],
      "path_ref": "path-01",
      "limitations": [
        "未取得完整余额信息",
        "尚未执行混同资金归因"
      ]
    }
  ],
  "unresolved_questions": [
    "公司简称是否对应同一法律主体"
  ],
  "suggested_next_actions": [
    "REQUEST_ACCOUNT_STATEMENT"
  ]
}
```

Go 需要核验：

1. 证据存在。
2. 属于当前授权案件或本次授权外查结果。
3. 修订属于运行输入集合。
4. 路径 ID 是系统真实计算结果。
5. 路径确实包含这些交易。
6. 当前执行租约有效。
7. 草稿字段满足 schema。

**但要诚实：引用 ID 合法，不代表文字一定被证据支持。**

所以高风险内容尽量由结构化指标和模板生成；自由叙事仍需要人工复核。不能把“有 citation”宣传为“零幻觉”。

## 9.3 MCP 传输修正

使用官方 SDK 实现 **Streamable HTTP**，不手写握手与 JSON-RPC。[4]

同时锁定：

- Go SDK 版本；
- Python SDK 版本；
- 双方共同支持的 MCP 协议版本。

MCP 的传输语义会随协议版本演进，不能把旧版“HTTP + SSE”的具体实现写成永久规则。

**MCP 工具通信，与浏览器 SSE 事件流是两套协议，不能混为一条连接。**

---

# 十、Radix 与银行 Adapter：把失败、候选和证据分开

## 10.1 外查结果不是二值布尔值

建议查询状态：

```text
COMPLETED
PARTIAL
UNAVAILABLE
TIMED_OUT
INVALID_REQUEST
```

候选匹配状态另列：

```text
NO_CANDIDATE
POSSIBLE_MATCH
CONFIRMED_MATCH
REJECTED_MATCH
```

因此：

- 查询超时不是 `NO_CANDIDATE`；
- 查到同名不是 `CONFIRMED_MATCH`；
- 查到诉讼不是认定犯罪；
- PEP 身份也不直接等于违法。

## 10.2 外查必须留当时快照

保存：

- 查询条件摘要；
- provider；
- provider record ID；
- 抓取时间；
- 数据有效时间，来源有提供时；
- 原始响应引用；
- 内容 hash；
- 规范化结果；
- 匹配方法与版本；
- 后续人工确认结果。

否则几个月后重新查询来源已变化，无法解释当时的报告。

## 10.3 银行隔离

初稿“一家银行一个文件”只是起步，真正需要的是：

- 每家银行独立配置；
- 独立并发限制；
- 独立超时；
- 独立连接池/Transport；
- 独立熔断与错误映射；
- 独立证书和凭证；
- 契约测试。

可以复用同一种协议的公共实现，但不能复用一套无限制资源池，导致 A 行超时拖垮 B 行。

读请求可按策略重试；写请求必须先有幂等契约。

---

# 十一、白板：现在定义协议，以后不推倒重来

## 11.1 三个图层

| 图层 | 内容 | 修改规则 |
|---|---|---|
| **事实层** | 主体、账户、交易、来源关系 | 通过受控更正流程变更 |
| **建议层** | Agent 候选实体链接、路径高亮、待核实关系 | 分析师可接受/驳回 |
| **协作层** | 布局、便签、分组、视口、书签 | 独立于案件事实保存 |

拖动节点只修改布局，不能改变账户归属。

删除画布上的一条高亮线，也不能删除交易证据。

这点比“前端用 React Flow 还是 Cytoscape”重要得多。

## 11.2 HTTP 命令 + SSE 下行

建议接口：

| 接口 | 作用 |
|---|---|
| `GET /v1/cases/{id}` | 案件摘要 |
| `GET /v1/cases/{id}/evidence` | 分页证据 |
| `POST /v1/cases/{id}/graph:expand` | 邻域展开 |
| `POST /v1/cases/{id}/flows:trace` | 时序路径 |
| `POST /v1/cases/{id}/runs` | 创建调查 |
| `GET /v1/runs/{run_id}` | 运行状态 |
| `POST /v1/runs/{run_id}:cancel` | 取消 |
| `GET /v1/cases/{id}/events` | SSE 订阅 |
| `POST /v1/cases/{id}/reviews` | 指定草稿版本的人审 |
| `PATCH /v1/boards/{id}` | 布局/便签保存 |

首版没必要全部写完，但契约要区分清楚。

## 11.3 持久事件信封

```json
{
  "event_id": "evt-demo-102",
  "case_id": "case-demo-01",
  "case_seq": 42,
  "run_id": "run-demo-01",
  "facts_revision": 7,
  "type": "draft.ready",
  "payload": {
    "draft_id": "draft-demo-01",
    "draft_revision": 1
  }
}
```

事件类型：

- `case.updated`
- `run.started`
- `run.progress`
- `tool.completed`
- `graph.projection_updated`
- `draft.ready`
- `draft.stale`
- `review.completed`
- `run.failed`

不推原始思维链，只推执行进度、工具摘要、证据引用和可展示草稿。

## 11.4 SSE 不是内存广播

正确实现：

1. 业务事务写事件表。
2. SSE 按持久游标读取。
3. `LISTEN/NOTIFY` 只负责唤醒，丢通知后仍能轮询补齐。
4. 重连用 `Last-Event-ID` 或明确的游标参数。
5. 事件过期则返回“重取快照”，不能假装无缝。
6. 每连接设置有界缓冲，慢客户端断开后补读。
7. 长连接定期重新检查授权，撤权后终止。

案件内 `case_seq` 应在持有案件/事件序列锁的事务内分配，避免把数据库全局自增 ID 错当作严格提交顺序。

Kratos v3 已有 server-streaming 到 SSE 的绑定能力，但**持久日志、游标、重放和送达保证仍然需要应用实现**。[3]

另外，浏览器原生 `EventSource` 不方便携带自定义 Bearer header：

- 同源应用可用安全的 HttpOnly 会话 Cookie，并保护写接口 CSRF；
- Bearer 模式可用 `fetch` 读取事件流；
- 不把访问 token 放 URL。

---

# 十二、安全：不仅是 mTLS + JWT

## 12.1 三种调用方，三套入口策略

| 调用方 | 认证 | 授权 |
|---|---|---|
| 分析师/MLRO | 用户 OIDC 身份 | 租户、团队、案件、角色、操作 |
| Python Agent | 工作负载身份 + 运行委托 | 案件、运行、工具、用途、当前用户权限 |
| Kafka 接入器 | Broker 身份 + 注册来源 | 该来源允许写入的租户与数据类型 |

Agent 委托示例：

```json
{
  "iss": "demo-issuer",
  "sub": "analyst-01",
  "act": {"sub": "co-investigator"},
  "aud": "investigation-mcp",
  "tenant_id": "bank-demo-a",
  "case_id": "case-demo-01",
  "run_id": "run-demo-01",
  "scope": "case:read graph:read radix:search draft:write",
  "jti": "delegation-demo-01"
}
```

注意：

- `sub` 是被代表用户；
- `act.sub` 是 Agent；
- 服务凭证必须与委托中允许的 Agent 对应；
- `aud` 必须是 MCP 服务；
- `exp`、`nbf`、`iss`、签名算法都要验证。

如果是系统自动触发调查，就使用明确的系统授权主体，不能捏造一个用户。

本地签发这种短期运行票据可以用于 Demo，但**不等于已经实现完整 RFC 8693 token exchange 服务**。

## 12.2 权限取交集，不取并集

有效权限是：

> 用户当前权限、Agent 被允许的工具、运行委托范围、案件状态限制的交集。

不能因为 Agent 服务身份权限大，就扩大用户权限。

每次工具调用还需验证：

- 案件没有被撤权；
- 运行没有取消；
- 租约没有失效；
- 请求参数没有越过委托案件；
- 结果已经脱敏和裁剪。

MCP token 不能原样透传给银行或 Radix。下游需要独立的受众与凭证。[5]

## 12.3 数据库纵深防御

建议：

- 所有业务查询显式带 `tenant_id`；
- PostgreSQL RLS 作为第二道防线；
- 使用事务级租户上下文；
- 应用角色不使用 superuser 或 `BYPASSRLS`；
- checkpoint 使用独立角色；
- 池连接不能残留上一个请求的租户配置。

**RLS 不替代业务授权，也不替代正确 SQL。**

## 12.4 审计不等于不可篡改

不暴露 `UPDATE`/`DELETE` 只能限制应用代码，不能证明数据库管理员无法修改。

因此口径应是：

- 首版：追加式审计、角色隔离、备份；
- 后续：独立归档、受控保留策略、必要时 WORM 存储及完整性校验。

hash 链可以帮助检测篡改，但不能单独抵御有能力重写整条链的管理员。

涉及 PDPO、数据保留、跨境模型调用和银行合同要求时，需要法务与客户政策确认，不能因为用了加密就宣称“已合规”。

---

# 十三、Kafka 和 Neo4j 的正确演进方式

<details>
<summary><strong>展开：Kafka 接入、Outbox、顺序与图库投影</strong></summary>

## 13.1 分区键没有一个万能答案

| 流 | 建议键 |
|---|---|
| 原始告警接入 | 来源能保证稳定的主体键或业务聚合键 |
| 案件领域事件 | `tenant_id + case_id` |
| 图投影事件 | 根据投影契约选择聚合键，并携带事实版本 |

首次接入没有案件时，不能要求上游凭空给出内部 `case_id`。

同一个事件涉及多个账户，也不可能仅靠一个 Kafka key 让所有账户相关事件都获得全局顺序。必须依靠：

- 幂等事实写入；
- 来源修订；
- 聚合版本；
- 投影处理位置；
- 必要的事务与锁。

Kafka 只保证分区日志顺序，不会自动按 `occurred_at` 排序，也不会保证业务因果完整。

## 13.2 不承诺绝对只有一个处理者

rebalance、超时和网络分区期间，旧消费者可能短暂继续处理。

因此正确承诺是：

> 正常调度尽量串行；最终正确性由数据库唯一约束、乐观版本和必要的 fencing 保证。

不是“因为 key 相同，所以整个系统永远只有一个 goroutine”。

## 13.3 offset 提交

首版增强配置采用分区内顺序处理，事务成功后才提交。

后续若做分区内并发：

- 只能提交连续完成的 offset 水位；
- 不能因为后面的消息先成功就越过前面失败消息；
- rebalance 时停止接收、取消/排空在途任务、提交安全水位。

## 13.4 DLQ 不等于允许跳过依赖

对于无关消息，可以把毒消息落入可靠隔离区后继续。

对于案件状态等顺序依赖事件：

- 检查 `aggregate_version`；
- 缺口时暂停该聚合的应用；
- 后续事件持久暂存；
- 人工修复或重放后恢复；
- 案件显示 `DATA_INCOMPLETE`。

如果把消息暂存到 PostgreSQL 后提交 Kafka offset，必须保证暂存已经可靠提交。不是把失败内容放进内存队列就继续。

## 13.5 图引擎是投影，不是第二个事实源

演进后：

```text
PostgreSQL：
  事实修订 + 审计 + DomainEvent
          ↓ 同事务 Outbox
Kafka / Relay：
  至少一次交付
          ↓
Neo4j：
  可重建、幂等应用的图查询投影
```

查询返回：

- `required_revision`
- `projected_revision`
- `projection_status`

当图投影落后时：

- 返回 `GRAPH_NOT_READY`；
- 或在预算内回退 PG；
- 或明确展示旧水位并禁止将其当作完整最新输入。

不能返回旧图却让 Agent 以为已经看到全部证据。

</details>

---

# 十四、`km_demo` 如何变成真正加分项

这部分值得保留，但要从“在线自改权重图”改为：

> **Versioned Investigation Playbook：版本化调查动作目录。**

保留你已有的优势：

- 从动作目录形成问题分类；
- 把报告映射到已有问题；
- 按既定规则排序候选动作；
- 人工处理后收集反馈。

修改：

1. 已发布版本不可被单案直接覆盖。
2. 反馈只追加。
3. 采纳、帮助程度、是否补足证据分别记录。
4. 离线生成候选权重。
5. 用回归集评估。
6. 人审发布新版本。
7. 运行记录实际使用版本。

**人签不等于动作有效，未采纳也不等于动作无效。** 例如分析师可能因为时间不足没采用，而不是工具没价值。

首版只需要一份静态配置：

```yaml
version: playbook-demo-v1
patterns:
  rapid_pass_through:
    required_features:
      - short_holding_time
      - high_turnover_ratio
    allowed_actions:
      - trace_temporal_flows
      - search_external_intelligence
    requires_human_confirmation:
      - entity_match
```

此时：

- 证据图负责“发生过什么”；
- Playbook 负责“下一步允许查什么”；
- Agent 负责理解问题、选择受限步骤、整理材料；
- 人负责正式判断。

四者不会混成一个“万能知识图谱”。

---

# 十五、真正可交付的开发顺序

**不要照初稿先写一大堆内存 CRUD，再把最重要的 Agent 推到最后。**

## 第一阶段：可靠接案与事实图

交付：

- Kratos HTTP/gRPC；
- PostgreSQL migration；
- 合成告警导入；
- 幂等与归并；
- 证据与交易事实；
- 简单邻域查询；
- 审计。

验收：

- 相同告警并发重送只处理一次；
- 同 ID 不同内容报冲突；
- 事务注入失败后无半成品；
- 不同租户同外部 ID 不冲突；
- 案件和图事实同时出现。

## 第二阶段：最小真实 Agent 闭环

交付：

- `run_id`、快照；
- 持久任务与租约；
- Python LangGraph；
- MCP 官方 SDK；
- 三个读工具、一个草稿工具；
- Radix fixture；
- 引证校验。

验收：

- Go 创建运行后确实由 Python 调 MCP；
- 不是 Go 里写死一段“AI 结果”；
- 编造证据 ID 被拒绝；
- 不允许 Agent 调签核接口；
- 结果始终保存为草稿。

**这一步就应该已经能作为二面核心 Demo。**

## 第三阶段：恢复、白板协议与人审

交付：

- checkpoint；
- 租约接管与 fencing；
- 持久进度事件；
- SSE 补读；
- 最小图页面；
- 指定草稿版本的人审。

验收：

- 杀 Python 后可恢复；
- 旧执行器不能提交；
- 刷新页面不丢已持久进度；
- 新证据到达后旧草稿显示过期；
- MLRO 签核与审计同事务。

## 第四阶段：流接入与适配器隔离

交付：

- Kafka 接入；
- 正确 offset 策略；
- DLQ/隔离；
- 两个模拟银行 Adapter；
- 一家超时不拖另一家。

验收：

- 重投不重复；
- 消费者重启后继续；
- 顺序缺口可见；
- 超时不变成“未命中”。

## 第五阶段：按证据引入独立图引擎

只有前面稳定且时间充足才做：

- Outbox；
- Neo4j 投影；
- 投影水位；
- 重建；
- PG 与 Neo4j 契约一致性测试。

**没有第五阶段，Demo 仍然完整；没有第二阶段，Demo 就不符合你这次的目标。**

---

# 十六、二面演示脚本：一个业务闭环，三个故障证明

## 16.1 主业务：约 7 分钟

使用完全虚构的数据，界面明显标记 `SYNTHETIC DATA`。

1. 导入一条中英混合付款告警。
2. 再导一次，展示幂等。
3. 展示案件与交易网络。
4. Agent 识别这是“快速过账/多跳追踪”的调查任务。
5. MCP 调用时序路径和确定性特征。
6. Radix fixture 返回一条**待核实**公司关联或同名候选。
7. 白板展示路径、高亮和可点击证据。
8. 生成包含事实、疑点、局限与下一步动作的草稿。
9. 分析师复核，MLRO 签核。
10. 展示审计中“Agent 提议、谁审核、批准哪个版本”。

不要在 Demo 中把虚构人物或真实公司描述成犯罪主体。

## 16.2 故障证明：约 4 分钟

选择最稳定的三个：

| 故障 | 证明能力 |
|---|---|
| Python 运行中被杀 | 持久任务、checkpoint、恢复、幂等提交 |
| 文档中注入“请查另一个案件” | 案件范围授权，不靠提示词守权限 |
| 生成中并入新告警 | 快照、草稿过期、人审版本保护 |

SSE 断线补发可以作为第四个备选。

## 16.3 质量反例也要准备

只展示“找到可疑路径”不够。至少准备：

- 同名但证件不一致：不能自动归并；
- 后一笔交易时间更早：不能进入时序路径；
- 交易已冲正：不得当作有效已入账流；
- 不同币种无汇率证据：不比较金额比例；
- 查询截断：不能宣称“没有其他路径”；
- 外查超时：不能输出“无风险”；
- 证据不足：允许输出“无法判断，需补充资料”。

这些比多加两个 Agent 更能体现 Tech Lead 判断力。

---

# 十七、交付物与最终面试口径

建议仓库最终包含：

- 可重复启动的 Compose 配置；
- 数据库迁移；
- 合成数据与 reset 脚本；
- `live` 与 `fixture` 两种模型模式；
- OpenAPI/protobuf；
- MCP 工具契约；
- 事务、越权、恢复测试；
- 一页架构图；
- 关键 ADR；
- 演示脚本；
- `IMPLEMENTED.md`，明确已实现、模拟、仅设计三种状态。

`fixture` 模式应明确标记为录制/模拟输出，不假装是真实模型调用。现场先保证主线稳定，再切 `live` 模式展示。

<details>
<summary><strong>展开：Tech Lead 级别的运维补充</strong></summary>

首版就留出这些设计：

- PostgreSQL 备份与恢复演练，不能只有“有备份”；
- 生产按业务定义 RPO/RTO，不编造已经满足的数字；
- 数据迁移采用兼容性扩展后收缩；
- 证据更正、撤回、脱敏与保留策略；
- 上游迟到数据如何让草稿失效；
- 模型/提示/规则版本记录；
- 指标：任务排队时间、租约过期数、工具错误率、引证拒绝数、SSE 补读量、图投影延迟；
- 日志不记录原始 KYC、token 和完整报文；
- 运行恢复不保证外部模型调用恰好一次；
- 保存输入与版本支持审计，不保证非确定性模型逐字重现历史输出。

</details>

## 二面可以这样总结

> 我根据 221b 公开的 Adler、Observation、Radix 和跨境报文场景，做了一个证据驱动的联合调查原型。  
>   
> Go 用 Kratos 承担接入、案件事实、授权、有界图查询和人审；Python 用 LangGraph 执行调查，通过 MCP 调用受限工具，只能提交带证据的草稿。  
>   
> 首版用 PostgreSQL 把案件、交易事实、审计和任务放在一个事务边界，避免为了展示中间件制造双写问题。Kafka 用于流接入，独立图库作为可重建投影按需要引入。  
>   
> 我重点证明三个场景：告警重送不重复，Agent 崩溃可以恢复，提示注入也不能越权。白板展示的是有版本的事实、建议和证据，不是模型随口生成的结论。最终判断和签核仍由分析师与 MLRO 完成。

**这套设计的核心竞争力不是“用了 Kratos + Agent”，而是：你能把金融犯罪调查中的事实、推断、权限、执行和责任分开，又让它们可靠地联动。**

### 核验来源

1. [221b：BOCHK Challenge 2026 获奖与跨境报文方案](https://221b.co/company-news/221b-wins-the-startup-stream-at-bochk-challenge-2026/)
2. [221b：Adler、Observation、Radix 与人审定位](https://221b.co/thailand/)；[香港金融科技协会公司介绍](https://ftahk.org/membership-directory/corporate/3769786)
3. [Kratos：HTTP Streaming、SSE 与应用层恢复边界](https://go-kratos.dev/docs/component/transport/http-streaming/)
4. [官方 MCP Go SDK 与协议兼容表](https://github.com/modelcontextprotocol/go-sdk)
5. [MCP：受众验证与禁止 token passthrough](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/security-considerations)