# 221b‑ai‑agent AI‑Agent系统架构【全量优化修订版V1.1】

> 
> 重要修正：cookbook**不预置业务案件领域（p2p/分层洗钱等业务研判场景不在Agent代码仓库硬编码）**。
> 业务SOP、业务知识全部作为**可交付的业务素材包**，外部挂载注入，Git仓库只保留通用框架、通用模板、公共skill定义。
> 
> 
> 核心背景：
> 
> 
> - 代码仓库：`221b‑ai‑agent`，存放**框架、解析器、LangGraph流程、bootstrap解析引擎、公共规约**，不带任何业务案件SOP；
> - 业务素材包（cookbook‑bundle）：独立交付制品，包含各个业务domain的`SKILL.md`、`route‑*.md`、`static/**/*.md`、`apispec.yaml`；部署时以配置卷/容器挂载方式注入Agent，不侵入代码仓库。
> - Agent启动时bootstrap扫描**挂载的cookbook‑bundle目录**，解析全部素材灌入Agent‑DB；无业务bundle时Agent可以启动，仅具备通用ReAct兜底能力。
> - 保留原有机制：每个domain内部`SKILL.md`提供description用于语义路由；`route‑*.md`结构化Markdown作为SOP源；`static/`静态RAG文档；`apispec.yaml`接口契约。
> - Agent依然**运行时不读取原始md/yaml文件，全部解析落库，运行时访问PostgreSQL Agent‑DB**。
> - 硬性约束不变：不直连Business‑DB；MCP Delegated‑Token访问Go MCP网关；Agent不存储原始业务图谱二进制附件；Mem0三层记忆；三级SOP降级。

## 1 项目目标、范围、非目标

### 1.1 目标

1. FastAPI提供SSE流式ChatBot接口，支持附件元数据接入、报告导出Markdown/PDF。
2. 预处理层：规则优先+LLM增强意图识别；`zh/en/th`多语言识别输出；附件OCR文本拉取；Mem0记忆召回。
3. **外部可挂载Cookbook业务素材Bundle机制**：业务SOP/知识不硬编码进代码仓库，部署阶段挂载注入；bootstrap完成解析入库；domain语义路由基于bundle内每个domain的`SKILL.md`。
4. SOP三级降级：domain匹配后的领域SOP → 该领域静态RAG范本兜底 → 全局通用ReAct兜底。
5. Mem0分层记忆（自研，不引入第三方库）：短期会话消息、中期滚动Digest、长期case/analyst向量记忆；记忆去重、冲突合并、衰减淘汰，解决上下文膨胀。
6. MCP Client访问Go MCP网关获取卷宗、证据、原始业务图谱、资金链路；Agent**仅做图谱解读渲染，不持久化原始graph_nodes/graph_edges**。
7. 案件分析、链路报告生成，强制引用`evidence_id/order_id`；safety‑guard输出校验防幻觉。
8. RAG知识库Feature‑Flag可开关，关闭不破坏主办案链路。
9. 接口契约：每个domain自带`apispec.yaml`；公共skill规约放在框架内部；bootstrap自动生成skill白名单、参数校验schema、聚合输出总文档`ALL_SKILL.md`。

### 1.2 非目标

1. ❌ Agent代码仓库不内置任何业务研判domain（p2p、layering、pep等全部属于外部业务bundle）。
2. ❌ Agent不持久化业务原始证据图谱；业务图谱完全由Go侧Business‑DB维护。
3. ❌ Agent不生成MCP Delegated‑Token，全部由Go签发。
4. ❌ Agent不存储PDF/Excel原始二进制；二进制全部存Go，Agent仅持有attachment_id+OCR文本。
5. ❌ Agent不实现账号登录鉴权；鉴权由Go完成，token透传Agent。
6. ❌ 不把业务SOP写死在代码，业务素材支持版本独立迭代，不重新编译Agent镜像。

## 2 技术栈

- Python 3.12
- LangGraph / LangChain：Agent编排
- FastAPI：HTTP/SSE服务
- PostgreSQL16 + pgvector：Agent‑DB（:5433，会话、SOP、记忆、向量知识库）
- MCP‑HTTP Streamable‑HTTP：对接Go AgentGate(:8100)，Delegated‑Token鉴权
- Embedding模型：可配置外部模型服务
- 文档处理：PyPDF；ReportLab生成PDF报告
- Cookbook引擎：自研bootstrap解析套件，解析外部挂载bundle；CI校验工具校验bundle素材合法性
- 记忆：自研Mem0风格记忆模块

## 3 目录结构（Agent代码仓库，无业务domain）

> 
> ⚠️ `cookbook‑bundle` 不属于本代码仓库，**部署时通过docker volume/k8s configmap挂载到容器内固定路径`/opt/cookbook‑bundle`**。

```
221b‑ai‑agent/
├── docs/
│   ├── agent_architecture.mmd          # 主架构mermaid
│   ├── sop_fallback_flow.mmd           # SOP三级降级流程图
│   ├── api_chatbot.md                  # chatbot接口文档
│   ├── cookbook_bundle_spec.md         # ✅【重要】业务bundle素材编写规范，交付给业务方使用
│   └── ALL_SKILL.md                    # ✅bootstrap自动聚合挂载bundle生成，禁止手写
├── agent/
│   ├── bootstrap/                      # ✅Cookbook Bundle解析&初始化引擎
│   │   ├── parse_bundle.py             # 核心：扫描挂载目录 /opt/cookbook‑bundle
│   │   │                               # 1.读取每个domain/SKILL.md → 解析domain元数据+description向量入库cookbook_domains
│   │   │                               # 2.解析 routes/route‑*.md结构化markdown SOP → 转为JSON upsert sop_templates
│   │   │                               # 3.解析 routes/static/**/*.md → 切片embedding写入kb_documents/kb_chunks
│   │   │                               # 4.解析每个domain/apispec.yaml + 框架公共apispec
│   │   │                               #    → 合并全局skill白名单、入参出参schema校验器
│   │   │                               # 5.聚合输出 docs/ALL_SKILL.md
│   │   └── validate_bundle.py          # CI/本地校验工具：校验bundle素材完整性；skill引用合法性；md元数据格式
│   ├── graph/
│   │   ├── nodes/
│   │   │   ├── pre_processing_node.py      # 预处理：意图识别、多语言、附件解析、mem0记忆召回
│   │   │   ├── domain_route_node.py        # ⭐领域语义路由节点：query向量匹配cookbook_domains.description，输出target_domain_id
│   │   │   ├── load_sop_node.py            # SOP加载+三级降级，输入target_domain_id + case_typology
│   │   │   ├── mcp_orchestrator_node.py    # MCP编排，容错，部分失败不崩图
│   │   │   ├── kb_retrieve_node.py         # RAG检索，feature‑flag开关
│   │   │   ├── graph_interpret_node.py     # 图谱解读，消费Go原始图，不持久化业务原始图
│   │   │   ├── reasoning_node.py           # 综合推理、报告生成，强制evidence_id引用
│   │   │   ├── safety_guard_node.py        # 输出校验、多语言改写、幻觉防护
│   │   │   ├── memory_digest_node.py      # Mem0核心：滚动digest、长期记忆抽取、去重、冲突、衰减淘汰
│   │   │   ├── export_report_node.py       # 报告组装导出，二进制推送Go存储
│   │   │   └── persist_all_node.py         # 全部持久化落盘Agent‑DB
│   │   ├── state.py                        # AgentState TypedDict完整定义
│   │   └── main_graph.py                   # 组装完整StateGraph、条件边
│   ├── mcp_client/
│   │   ├── skills.py                       # bootstrap自动生成，聚合bundle+公共apispec，禁止手写
│   │   └── skill_validator.py              # schema校验器
│   ├── sop/
│   │   └── sop_loader.py                   # DB sop_templates读取逻辑
│   ├── mem0/                               # Mem0记忆模块：召回、digest、向量入库、记忆衰减
│   └── rag/
│       └── sop_fallback_retriever.py       # SOP RAG降级检索
├── tests/
│   ├── unit/
│   └── bundle_sample/                      # ✅仅存放【样例模板】，不是真实业务SOP，用于单元测试
│       └── sample_domain/                  # 样例domain，给开发者参考bundle编写格式
│           ├── SKILL.md
│           ├── apispec.yaml
│           └── routes/
├── .env.example
├── pyproject.toml
└── deploy/
    └── docker‑compose‑agent.yaml           # 配置挂载 /opt/cookbook‑bundle 卷
```

### 外部业务cookbook‑bundle【独立制品，不在代码仓库】挂载目录`/opt/cookbook‑bundle`

> 
> 业务方、产品、分析师按照`docs/cookbook_bundle_spec.md`规范制作这个bundle包，可独立版本迭代。
> 里面可以包含任意数量业务domain（如layering、pep、cross_border，按需交付），Agent代码无需改动。

```
/opt/cookbook‑bundle/
├── README.md
├── layering_money_laundering/        # 业务domain1（业务包内，不在agent代码库）
│   ├── SKILL.md                       # domain元数据+description语义路由描述
│   ├── apispec.yaml                   # domain依赖MCP接口规约
│   └── routes/
│       ├── static/                    # 静态RAG文档，降级兜底
│       │   ├── risk_pattern.md
│       │   └── case_sample.md
│       ├── route‑scenario01.md        # 结构化Markdown动态SOP场景
│       └── route‑scenario02.md
├── pep_high_risk/                     # 业务domain2
│   ├── SKILL.md
│   ├── apispec.yaml
│   └── routes/
└── cross_border_fraud/                # 业务domain3
    ├── SKILL.md
    ├── apispec.yaml
    └── routes/
```

> 
> `tests/bundle_sample/sample_domain`只是**格式样例模板，用于单元测试，不是真实业务知识**。

## 4 Agent‑DB完整Schema（PostgreSQL + pgvector :5433）

> 
> 新增 `cookbook_domains` 表存储从挂载bundle解析出来的领域元数据；其余表沿用之前设计。

```
CREATE EXTENSION IF NOT EXISTS vector;

-- 1. 领域元数据表：从挂载cookbook‑bundle解析而来，用于domain_route_node语义向量路由
CREATE TABLE cookbook_domains (
    domain_id TEXT PRIMARY KEY,
    display_name TEXT NOT NULL,
    description TEXT NOT NULL, -- 来自domain/SKILL.md，语义路由匹配文本
    embedding vector(1536),
    version INT NOT NULL,
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_cookbook_domain_embedding ON cookbook_domains USING hnsw (embedding vector_cosine_ops);

-- 2. LangGraph checkpoint，会话断点续跑
CREATE TABLE checkpoints (
    thread_id TEXT NOT NULL,
    checkpoint_id TEXT NOT NULL,
    parent_id TEXT,
    checkpoint JSONB NOT NULL,
    metadata JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (thread_id, checkpoint_id)
);
CREATE INDEX idx_checkpoints_thread_time ON checkpoints(thread_id, created_at DESC);

-- 3. sessions会话元数据
CREATE TABLE sessions (
    session_id TEXT PRIMARY KEY,
    case_id TEXT NOT NULL,
    thread_id TEXT NOT NULL,
    run_id TEXT NOT NULL,
    analyst_id TEXT NOT NULL,
    tenant_id TEXT NOT NULL,
    status TEXT NOT NULL CHECK(status IN ('running','completed','failed','timeout')),
    token_usage JSONB,
    duration_ms INTEGER,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ended_at TIMESTAMPTZ
);

-- 4. conversations对话记录
CREATE TABLE conversations(
    conv_id TEXT PRIMARY KEY,
    thread_id TEXT NOT NULL,
    role TEXT NOT NULL,
    content JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5. tool_calls MCP调用审计记录
CREATE TABLE tool_calls (
    call_id TEXT PRIMARY KEY,
    session_id TEXT NOT NULL,
    case_id TEXT NOT NULL,
    tool_name TEXT NOT NULL,
    input_params JSONB NOT NULL,
    output_result JSONB,
    duration_ms INTEGER,
    success BOOLEAN NOT NULL,
    error_message TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 6. sop_templates：解析route‑*.md后入库的结构化SOP，运行时主数据源
CREATE TABLE sop_templates(
    sop_id TEXT PRIMARY KEY,
    domain_id TEXT NOT NULL REFERENCES cookbook_domains(domain_id),
    sop_name TEXT NOT NULL,
    case_typology TEXT NOT NULL,
    sop_steps JSONB NOT NULL,
    output_spec JSONB NOT NULL,
    version INT NOT NULL,
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);
CREATE INDEX idx_sop_domain_typology ON sop_templates(domain_id,case_typology,is_active);

-- 7. kb_documents / kb_chunks RAG知识库（来自bundle routes/static/**/*.md）
CREATE TABLE kb_documents (
    doc_id TEXT PRIMARY KEY,
    domain_id TEXT REFERENCES cookbook_domains(domain_id),
    title TEXT NOT NULL,
    content TEXT NOT NULL,
    doc_type TEXT NOT NULL, -- sop_blueprint / aml_regulation / case_sample
    language TEXT NOT NULL DEFAULT 'zh',
    metadata JSONB,
    embedding vector(1536),
    status TEXT NOT NULL DEFAULT 'active' CHECK(status IN ('active','archived')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE kb_chunks (
    chunk_id TEXT PRIMARY KEY,
    doc_id TEXT NOT NULL REFERENCES kb_documents(doc_id) ON DELETE CASCADE,
    text TEXT NOT NULL,
    position INTEGER NOT NULL,
    embedding vector(1536),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_chunks_embedding ON kb_chunks USING ivfflat (embedding vector_cosine_ops);

-- 8. mem0_memory 三层向量记忆库（自研Mem0）
CREATE TABLE mem0_memory (
    memory_id TEXT PRIMARY KEY,
    scope_type TEXT NOT NULL, -- session / case / analyst
    scope_id TEXT NOT NULL,
    memory_fact TEXT NOT NULL,
    memory_type TEXT NOT NULL, -- mid_digest / long_fact
    embedding vector(1536),
    importance_score NUMERIC(3,2) DEFAULT 0.5,
    decay_factor NUMERIC(3,2) DEFAULT 1.0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_mem0_scope ON mem0_memory(scope_type,scope_id);
CREATE INDEX idx_mem0_embedding ON mem0_memory USING hnsw (embedding vector_cosine_ops);

-- 9. feedback分析师人工反馈
CREATE TABLE feedback (
    feedback_id TEXT PRIMARY KEY,
    session_id TEXT NOT NULL,
    case_id TEXT NOT NULL,
    analyst_id TEXT NOT NULL,
    rating INTEGER CHECK(rating BETWEEN 1 AND 5),
    helpful BOOLEAN,
    accurate BOOLEAN,
    comments TEXT,
    issue_type TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

## 5 FastAPI对外接口 BaseURL `http://agent:7000`

鉴权：`Authorization: Bearer <delegated_mcp_token>`

1. `POST /chatbot` SSE流式对话
 Request：`thread_id、user_query、attachment_ids、output_language、enable_kb、enable_long_memory`
 Response：SSE `text_delta`流式输出；结束返回完整payload：intent、target_domain_id、report_meta、降级标记。
2. `POST /attachments/upload`：接收附件元数据，MCP向Go拉取OCR文本；Agent不存二进制。
3. `GET /reports/export`：导出报告markdown/pdf，二进制推送Go存储，返回attachment_id。
4. `POST /mem0/memory`：手动写入记忆。
5. `GET /mem0/memory/search`：向量检索记忆。
6. `GET /system/cookbook/status`：运维接口，查看已加载domain列表、版本、导入状态。

## 6 LangGraph AgentState(TypedDict)

> 
> 新增字段：`target_domain_id`；记录domain路由匹配结果；`sop_fallback_trace`记录SOP降级链路用于日志和报告提示。

```
class AgentState(TypedDict):
    # 会话安全元数据（全部来自MCP Delegated‑Token）
    thread_id: str
    case_id: str
    tenant_id: str
    delegated_token: str
    analyst_id: Optional[str]

    # 预处理输出
    user_raw_query: str
    intent_type: Literal["query_case_brief","trace_fund_path","generate_case_analysis","generate_link_report","qa_knowledge_base","general_chat","unknown"]
    extracted_entities: dict
    input_language: str
    output_language: str
    attachment_texts: list[dict]

    # ⭐领域路由输出
    target_domain_id: Optional[str]
    domain_similarity_score: Optional[float]
    sop_fallback_trace: list[str] # 记录降级链路，给报告、日志使用

    # Mem0记忆召回输出
    retrieved_short_memory: Optional[list[BaseMessage]]
    retrieved_mid_digest: Optional[str]
    retrieved_long_memory: Optional[list[dict]]

    # SOP执行信息
    active_sop_id: Optional[str]
    sop_steps: Optional[list[dict]]
    sop_output_spec: Optional[dict]

    # MCP调用缓存（来自Go业务层原始数据）
    case_brief: Optional[dict]
    graph_raw: Optional[dict]
    trace_fund_raw: Optional[dict]
    radix_search_hits: Optional[list[dict]]
    mcp_tool_errors: list[dict]

    # 图谱解读产物（Agent产出，非原始业务图）
    graph_interpreted: Optional[dict]

    # RAG知识库输出
    kb_retrieved_chunks: Optional[list[dict]]

    # LLM生成产物
    case_analysis: Optional[str]
    link_report_markdown: Optional[str]
    final_stream_reply: str

    # Mem0待入库
    new_mid_digest: Optional[str]
    new_long_memory_facts: Optional[list[dict]]

    # 报告导出
    report_meta: Optional[dict]

    # LangGraph消息栈
    messages: list[BaseMessage]
```

## 7 LangGraph完整执行链路

```
START
→ pre_processing_node
    意图识别｜多语言检测｜附件解析｜mem0记忆召回
→ domain_route_node ⭐领域语义路由
    1. 用户query向量化；向量检索cookbook_domains表中每个domain的description embedding
    2. 取最高相似度domain_id写入state.target_domain_id；低于阈值标记为unknown
→ load_sop_node ⭐SOP三级降级（输入target_domain_id + case_typology）
    L1【首选】：查询sop_templates，过滤domain_id、is_active=true，取最高version SOP
        ✅命中 → 使用sop_steps；记录sop_fallback_trace="hit_domain_sop"
        ❌未命中 → 进入L2降级
    L2【领域内RAG降级】：在该domain_id范围内检索kb_documents(doc_type=sop_blueprint)静态SOP范本
        ✅检索到有效片段：LLM读取全局skill白名单+schema规约生成临时steps；做skill名称+schema校验
            ✅校验通过：使用临时steps；sop_fallback_trace追加="rag_fallback"
            ❌校验失败：进入L3
        ❌无有效检索结果：进入L3
    L3【全局兜底ReAct】：使用全局允许skill集合自由规划；sop_fallback_trace追加="global_react_fallback"
    > state把降级痕迹完整记录，报告输出提示分析师复核
→ mcp_orchestrator_node
    MCP编排，携带delegated_token调用Go MCP网关；调用异常写入mcp_tool_errors，不整体崩溃
→ IF enable_kb == True → kb_retrieve_node；ELSE 跳过RAG
→ graph_interpret_node
    消费Go返回graph_raw；风险模式识别、可读链路、前端渲染素材；❌不持久化原始业务图
→ reasoning_node
    综合推理；强制prompt要求引用evidence_id/order_id，防幻觉
→ safety_guard_node
    证据引用校验；多语言改写对齐output_language
→ memory_digest_node ⭐Mem0核心
    会话消息阈值触发mid‑digest滚动摘要；抽取long‑fact长期记忆；记忆去重、冲突合并、importance_score、decay_factor衰减
→ IF need_export_report == True → export_report_node；ELSE跳过导出
→ persist_all_node
    落盘checkpoints、conversations、tool_calls、mem0_memory
END
```

### 关键：当没有挂载任何cookbook‑bundle业务包

- `cookbook_domains`表为空，`domain_route_node`输出`target_domain_id=unknown`
- `load_sop_node`直接走到L3全局ReAct兜底，Agent仍然可以工作，仅缺少业务预定义SOP。

## 8 Cookbook‑Bundle 完整工作机制

1. **部署阶段**：业务bundle以volume挂载到容器固定路径`/opt/cookbook‑bundle`，不属于Agent代码仓库，可独立版本迭代。
2. **容器启动**执行`parse_bundle.py`：
   - 遍历bundle下全部domain目录，读取每个domain的`SKILL.md`，提取`domain_id`、`display_name`、`description`，生成embedding，upsert入`cookbook_domains`。
   - 解析每个domain下`routes/route‑*.md`结构化MarkdownSOP → 转换JSON，upsert入`sop_templates`，带上`domain_id`外键。
   - 解析`routes/static/**/*.md`，切片+embedding写入`kb_documents/kb_chunks`，带上`domain_id`外键。
   - 解析每个domain的`apispec.yaml`，合并框架公共skill规约；生成全局`ALLOWED_SKILLS`白名单、JSON‑Schema校验器；自动聚合输出`docs/ALL_SKILL.md`。
3. CI/本地开发使用`validate_bundle.py`：校验bundle格式，校验route‑*.md引用的skill必须在对应domain apispec存在；元数据完整性。
4. **运行时：Agent绝不读取挂载目录下原始md/yaml，全部读取Agent‑DB。**

> 
> `docs/cookbook_bundle_spec.md`：对外交付文档，告诉业务方如何编写domain/SKILL.md、route‑*.md、apispec.yaml；附带样例模板。

### 文件样例（仅作为bundle编写规范，不在agent代码仓库）

`[bundle]/layering_money_laundering/SKILL.md`

```
# Domain: layering_money_laundering
## Meta
domain_id: layering_money_laundering
display_name: 分层洗钱研判
version: 1.3

## Description
> 用于语义向量路由匹配；描述适用案件类型、用户query特征
处理分层洗钱案件，识别资金拆分、多层中转归集、混淆交易链路；
适用告警类型：money_laundering_layering；
支持用户提问：分析分层洗钱资金流转、识别中转归集账户。

## Available Routes
- route‑scenario01.md：分层洗钱完整研判SOP

## Reference Apispec
- ./apispec.yaml
```

`[bundle]/layering_money_laundering/routes/route‑scenario01.md`

```
# Route‑scenario01 分层洗钱完整研判SOP
meta:
  sop_id: layering_scenario_01
  domain_id: layering_money_laundering
  case_typology: money_laundering_layering
  version: 1
  is_active: true
  output_spec:
    must_evidence_cite: true
    supported_language: ["zh","en","th"]

## Steps
1. skill: get_case_brief
   desc: 获取案件卷宗与涉案证据
   params: {}
2. skill: expand_neighborhood
   desc: 展开账户邻域图谱深度2
   params: {"depth":2}
3. skill: trace_funds
   desc: 追踪完整资金流转链路
   params: {}
4. skill: radix_search
   desc: 外部情报检索涉案主体
   params: {}
5. skill: propose_finding
   desc: 输出分层洗钱风险研判结论
   params: {}

## Notes
报告需要标记资金分层中转模式，每处结论必须引用evidence_id。
```

## 9 Mem0记忆系统设计（自研实现，不引入第三方库）

三层记忆：

1. **短期记忆**：state.messages 当前会话完整消息（LangGraph原生）
2. **中期记忆 mid‑digest**：会话消息达到阈值，执行滚动摘要压缩；存入`mem0_memory(scope_type="session",memory_type="mid_digest")`，减少上下文token。
3. **长期记忆 long‑fact**：一轮对话结束抽取业务事实；scope_type分为`case`（案件专属）、`analyst`（分析师全局）；向量入库。
   - 能力：向量召回、事实去重、新旧事实冲突合并、`importance_score`重要性打分、`decay_factor`记忆衰减，低频记忆自动淘汰。> 
   > 重要约束：记忆只存储摘要、办案经验；原始业务证据不存入记忆，需要时MCP实时向Go拉取。

## 10 MCP Skill契约约束

1. 公共基础skill规约放在Agent框架内部；业务domain特有skill定义在bundle内每个domain的`apispec.yaml`。
2. skill列表：`get_case_brief`、`expand_neighborhood`、`trace_funds`、`radix_search`、`propose_finding`。
3. MCP调用强制携带delegated_mcp_token；token内部case_id会覆盖入参case_id，越权防护。
4. bootstrap合并全部apispec生成全局`ALLOWED_SKILLS`白名单；SOP降级LLM生成skill必须在白名单内，否则触发降级。

## 11 硬性架构约束（必须严格遵守）

1. Agent代码仓库**不内置任何业务domain（p2p/layering/pep等）**，业务SOP与知识通过外部cookbook‑bundle挂载注入，独立版本迭代。
2. Agent绝不直连Business‑DB(5432)；全部业务读写经过Go MCP网关:8100。
3. Agent不持久化原始业务`graph_nodes/graph_edges`；原始图全部来自MCP，Agent只做解读渲染。
4. 挂载的cookbook‑bundle只是素材源码；**运行时代码永远不直接读取md/yaml；全部由bootstrap解析灌入Agent‑DB**。无bundle时Agent可运行，退化为全局ReAct模式。
5. `docs/ALL_SKILL.md`由bootstrap自动聚合生成，禁止手写。
6. 原始二进制附件全部存储Go侧；Agent仅持有attachment_id + OCR解析文本。
7. RAG、Mem0长期记忆为feature‑flag开关；关闭不破坏主办案链路。
8. 报告输出强制引用`evidence_id / order_id`，safety_guard节点校验；降级痕迹完整记录，给分析师可见提示。
9. MCP调用具备容错；部分工具调用失败不会让整个Graph崩溃，state记录错误信息。

## 12 开发里程碑

### Phase‑1 基础底座

1. 项目目录、docker‑compose、Agent‑DB建表脚本；
2. cookbook‑bundle解析引擎`parse_bundle.py` + 校验工具`validate_bundle.py`；单元测试使用`tests/bundle_sample`样例domain；
3. FastAPI骨架，基础chatbot接口（非流式）；系统状态运维接口。

### Phase‑2 LangGraph最小可用链路

1. AgentState完整定义；实现全部节点骨架，组装StateGraph；
2. `domain_route_node`领域路由；`load_sop_node`实现L1动态SOP加载；MCP编排节点；
3. graph_interpret_node、reasoning_node、safety_guard_node；persist_all_node落盘；
4. 关闭RAG、关闭Mem0长期记忆，仅保留mid‑digest；可运行主办案链路；**无业务bundle可进入全局ReAct兜底**。

### Phase‑3 SOP完整降级链路

1. load_sop_node完整L2/L3降级逻辑；skill白名单+schema校验；
2. kb_retrieve_node实现domain隔离的RAG检索；测试SOP范本降级。

### Phase‑4 Mem0完整记忆模块

1. mem0全套逻辑：召回、滚动digest、长期记忆抽取、去重、冲突合并、记忆衰减淘汰。

### Phase‑5 完整对外能力

1. SSE流式输出；附件解析；报告导出；多语言完整逻辑；全部feature‑flag；单元&集成测试；
2. 输出交付文档`docs/cookbook_bundle_spec.md`，定义业务bundle编写规范。

### Phase‑6 可观测与优化

1. 日志、metrics；SOP降级统计；MCP调用性能指标；边界case测试。

## 13 Mermaid架构图

```
flowchart TD
    subgraph "前端层 Frontend"
        WB["白板WebUI"]
    end
    subgraph "挂载外部制品【不属于Agent代码仓库】cookbook‑bundle /opt/cookbook‑bundle"
        BUNDLE["业务SOP&知识Bundle<br>domain/SKILL.md｜route‑*.md｜static/**/*.md｜apispec.yaml"]
    end
    subgraph "Python AI‑Agent FastAPI接入层 :7000"
        API["FastAPI Service"]
        API -->|SSE流式 /chatbot| EP["/chatbot<br>对话接口"]
        API -->|文件元数据| UP["/attachments/upload"]
        API -->|报告导出| EXP["/reports/export"]
        API -->|Mem0记忆管理| MEMAPI["/mem0/memory<br>记忆检索/写入"]
        API -->|运维| SYSAPI["/system/cookbook/status"]
    end
    subgraph "Bootstrap初始化引擎【容器启动执行】"
        BOOT["parse_bundle.py<br>解析挂载bundle，灌入Agent‑DB<br>生成skill白名单、ALL_SKILL.md"]
        VALID["validate_bundle.py<br>bundle素材校验工具"]
    end
    subgraph "Pre‑Processing Layer 预处理层"
        INTENT["intent_recognize_node<br>意图识别<br>规则优先+LLM结构化输出"]
        LANG["multilingual_node<br>多语言检测 zh/en/th"]
        ATTACH["attachment_parser_node<br>附件解析，拉取Go侧OCR文本"]
        MEM_RETR["mem0_retrieve_node<br>记忆召回<br>会话Digest + 长期向量记忆"]
    end
    subgraph "⭐LangGraph StateGraph 核心工作流"
        DOM_ROUTE["domain_route_node ⭐领域语义路由<br>向量匹配cookbook_domains.description"]
        SOP["load_sop_node<br>SOP三级降级<br>L1领域SOP｜L2领域RAG｜L3全局ReAct"]
        MCP["mcp_orchestrator_node<br>MCP编排节点<br>调用Go MCP Skills，容错"]
        KB["kb_retrieve_node<br>【Feature‑Flag可关闭】<br>RAG向量知识库检索，domain隔离"]
        GI["graph_interpret_node<br>图谱解读节点<br>✅消费Go原始图<br>❌不持久化业务原始图"]
        REASON["reasoning_node<br>综合推理<br>强制引用evidence_id防幻觉"]
        SAFE["safety_guard_node<br>输出校验｜证据引用检查｜多语言改写"]
        MEM_DIGEST["memory_digest_node ⭐Mem0核心<br>会话滚动Digest压缩<br>抽取长期记忆事实<br>去重｜冲突｜记忆衰减淘汰"]
        EXPORT["export_report_node<br>生成Markdown/PDF报告<br>二进制推送Go存储"]
        PERSIST["persist_all_node<br>全部落盘<br>checkpoints / conversations / tool_calls / mem0记忆"]
    end
    subgraph "Agent‑DB PostgreSQL + pgvector :5433<br>Agent自有数据库，绝不直连Business‑DB"
        DOMTAB["cookbook_domains<br>从bundle解析得到的领域元数据"]
        CK["checkpoints｜sessions<br>LangGraph会话断点"]
        CONV["conversations｜tool_calls<br>对话、工具调用记录"]
        SOPTAB["sop_templates<br>解析route‑*.md得到的SOP模板"]
        MEMTAB["mem0_memory ⭐Mem0记忆库<br>session/case/analyst三级向量记忆"]
        KBTAB["kb_documents / kb_chunks<br>RAG知识库，domain隔离"]
        FEED["feedback 分析师反馈"]
    end
    subgraph "Golang 221b‑go 服务"
        GATE["Agent MCP网关 :8100<br>MCP Skill实现"]
        BUSINESS["Business‑DB PostgreSQL :5432<br>案件、证据、graph_nodes/graph_edges<br>业务真相存储"]
        GO_FILE["Go附件存储<br>原始PDF/Excel二进制文件"]
    end

    %% 初始化数据流
    BUNDLE -.->|容器启动挂载解析| BOOT
    BOOT -.->|写入| DOMTAB
    BOOT -.->|写入| SOPTAB
    BOOT -.->|写入| KBTAB

    %% 运行时数据流
    WB -->|HTTP JSON/SSE| API
    API --> INTENT
    INTENT --> LANG
    LANG --> ATTACH
    ATTACH --> MEM_RETR
    MEM_RETR --> DOM_ROUTE
    DOM_ROUTE --> SOP
    SOP --> MCP
    MCP -.->|Feature‑Flag=ON| KB
    MCP -.->|Feature‑Flag=OFF| GI
    KB --> GI
    GI --> REASON
    REASON --> SAFE
    SAFE --> MEM_DIGEST
    MEM_DIGEST -.->|需要导出报告| EXPORT
    MEM_DIGEST -.->|不需要导出| PERSIST
    EXPORT --> PERSIST

    PERSIST -.-> CK
    PERSIST -.-> CONV
    PERSIST -.-> MEMTAB
    KB -.->|读取| KBTAB
    DOM_ROUTE -.->|向量检索读取| DOMTAB
    SOP -.->|读取| SOPTAB
    MEM_RETR -.->|向量检索读取| MEMTAB

    MCP <-->|MCP‑HTTP + Delegated‑Token| GATE
    GATE <-->|读写业务| BUSINESS
    ATTACH <-->|MCP获取OCR文本| GATE
    EXPORT <-->|推送报告二进制| GO_FILE
```

---

### 交付给其它Agent继续开发的指令（可直接复制）

> 
> 请严格按照这份221b‑ai‑agent全量优化架构V1.1进行开发。重点：**业务domain（p2p/layering等）不在Agent代码仓库，全部作为外部cookbook‑bundle制品部署挂载；Agent代码库只保留框架、解析引擎、单元测试样例模板；bootstrap启动解析bundle灌入Agent‑DB，运行时不读取原始md/yaml；新增domain_route_node做语义向量领域路由；SOP源是bundle内route‑*.md结构化markdown；SOP三级降级；自研Mem0三层记忆；Agent不直连Business‑DB，MCP Delegated‑Token访问Go网关；Agent不持久化业务原始图谱。优先完成Phase‑1+Phase‑2最小可用版本，输出核心伪代码、curl测试用例，严格遵守全部架构约束，不要擅自修改目录、数据库schema、核心流程。**