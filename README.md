# 221b-explore - AML Investigation Platform

香港 RegTech 公司 221b 的 AI 驱动反洗钱调查平台 Demo。

## 架构

```
┌─────────────────────────────────────────────┐
│         数据库集群 (目标平台)                │
├──────────┬──────────┬──────────┬────────────┤
│PostgreSQL│  Neo4j   │  Redis   │  Redpanda  │
│  (OLTP)  │ (Graph)  │ (Cache)  │  (Stream)  │
└──────────┴──────────┴──────────┴────────────┘
     ▲          ▲         ▲          ▲
     └──────────┴─────────┴──────────┘
                   │
          ┌────────┴────────┐
          │   221b-go       │  Go + Kratos v3
          │   (Backend)     │  HTTP/gRPC API
          └────────┬────┬───┘
                   │    │
        ┌──────────┘    └──────────┐
        ▼                           ▼
┌───────────────┐          ┌───────────────┐
│ 221b-ai-agent │          │   221b-web    │
│   (Python)    │◄────────►│    (Vue 3)    │
│  MCP Tools    │   API    │  Vite + UI    │
└───────────────┘          └───────────────┘
```

当前 `221b-go` 里程碑使用内存存储。`docker-compose.yaml` 里的 PostgreSQL、Neo4j、Redis、Redpanda 是目标平台，后端进程还不会连接它们。Kafka 在 `221b-go/configs/config.yaml` 里默认关闭。

## 技术栈

| 组件 | 技术 | 说明 |
|-----|------|------|
| **Backend** | Go + Kratos v3 | HTTP `:8000`、gRPC `:9000`、agent 门 `:8100` |
| **Agent** | Python 3.11 + FastAPI | 骨架服务，LangGraph 尚未接入 |
| **Web** | Vue 3 + Vite | 调查白板 |
| **OLTP** | PostgreSQL 16 | 目标关系数据库 |
| **Graph** | Neo4j 5.13 | 目标图数据库 |
| **Cache** | Redis 7 | 目标缓存 |
| **Stream** | Redpanda | Kafka 兼容消息队列 |

## 快速开始

### 1. 安装依赖

```bash
make setup
```

这会安装:

- Go 依赖 (`go mod download`)
- Python 依赖 (创建 venv + `pip install`)
- Node.js 依赖 (`npm install`)

### 2. 启动完整 Demo

```bash
make demo
```

这会启动:

- 数据库 (PostgreSQL, Neo4j, Redis, Redpanda)
- 后端镜像 (`:8000` HTTP, `:9000` gRPC, `:8100` agent 门)
- Agent 服务 (`:7000`)
- Web 前端 (`:5173`)

访问:

- Web UI: http://localhost:5173
- Backend API: http://localhost:8000
- Agent API: http://localhost:7000
- Neo4j Browser: http://localhost:7474 (neo4j / dev-password)

本地开发不必构建镜像。先 `make db-up`，再分别 `make backend`、`make agent`、`make web`。

### 3. 运行测试

```bash
make test
```

`221b-web` 没有测试脚本，`make test-web` 跑的是 `npm run build`。

### 4. 停止服务

```bash
make demo-down
```

---

## 开发指南

### 单独启动某个服务

```bash
# 仅启动数据库
make db-up

# 启动后端 (内存存储，不依赖数据库)
make backend

# 启动 Agent
make agent

# 启动 Web
make web
```

### 目录结构

```
221b-explore/
├── 221b-go/              # Go 后端
├── 221b-ai-agent/        # Python Agent 骨架
├── 221b-web/             # Vue 3 前端
├── infra/                # 数据库初始化脚本
├── docs/                 # 文档
└── scripts/              # 脚本
```

### 子项目说明

#### [221b-go](./221b-go/README.md)

Go 后端。HTTP 契约见 [221b-go/openapi.yaml](./221b-go/openapi.yaml)，proto 见 [221b-go/api/b221/v1/investigation.proto](./221b-go/api/b221/v1/investigation.proto)。

开发用 token: `221b-go/cmd/devtoken`。

#### [221b-ai-agent](./221b-ai-agent/README.md)

Python Agent 骨架。现在提供 `/health` 和 `/query`。LangGraph 和 MCP tools 还没接上。

#### [221b-web](./221b-web/README.md)

Vue 3 调查白板：登录、案件列表、案件详情、事件流。API 根地址是 `VITE_API_BASE`，默认 `http://127.0.0.1:8000`。

---

## 面试材料

演示步骤见 [docs/interview-demo.md](./docs/interview-demo.md)。

- Monorepo：一个仓库管理 backend、agent、web
- Kratos 分层：service / biz / data
- 当前存储是内存；图数据库和流式处理在 compose 里，尚未接到 Go 进程

---

## 开发规范

### Go 后端

详见 [221b-go/CLAUDE.md](./221b-go/CLAUDE.md) 和 [221b-go/AGENTS.md](./221b-go/AGENTS.md)。

### Git 提交

```bash
git commit -m "feat(backend): add trace API"
git commit -m "fix(agent): handle timeout error"
git commit -m "docs: update architecture diagram"
```

### 测试

```bash
make test-backend
make test-agent
make test-web
```

---

## 常见问题

### Q: 如何重置数据库?

```bash
make db-reset
```

命名卷不会被这条命令删掉。要连数据一起清掉，用 `make clean-all`。

### Q: 如何查看日志?

```bash
docker-compose logs -f backend
docker-compose logs -f agent
```

### Q: 如何修改配置?

- Backend: 编辑 `221b-go/configs/config.yaml`
- Agent: 复制 `221b-ai-agent/.env.example` 为 `.env`
- Web: `VITE_API_BASE`，或 `221b-web/.env.local`

---

## License

MIT

## 原始仓库

- **221b-go**: `git@github.com:leixiaoxiao7/221b-go.git`（历史已并入本仓库，`main` 未改）
