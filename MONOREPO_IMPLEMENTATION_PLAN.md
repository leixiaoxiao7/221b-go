# 221b-explore Monorepo 实施方案

## 项目概述

将 `221b-explore` 转换为 monorepo,统一管理三个子项目:
- **221b-go**: Go 后端 (Kratos v3),已有 git 历史
- **221b-web**: React 前端 (Vite)
- **221b-ai-agent**: Python Agent (待创建)

## 目标架构

```
221b-explore/                    # Monorepo 根目录
├── .git/                        # 统一的 git 仓库
├── .gitignore                   # 统一的忽略规则
├── README.md                    # 项目总览 + 架构图
├── docker-compose.yaml          # 统一启动全栈
├── Makefile                     # 统一的构建命令
│
├── 221b-go/                     # Go 后端 (保持原名)
│   ├── api/
│   ├── cmd/
│   ├── internal/
│   ├── configs/
│   ├── go.mod
│   ├── Makefile
│   ├── CLAUDE.md
│   └── README.md
│
├── 221b-ai-agent/               # Python Agent (保持原名)
│   ├── agent.py
│   ├── pyproject.toml
│   ├── requirements.txt
│   ├── tools/                   # MCP tools
│   ├── tests/
│   └── README.md
│
├── 221b-web/                    # React 前端 (保持原名)
│   ├── src/
│   ├── public/
│   ├── package.json
│   ├── vite.config.js
│   └── README.md
│
├── infra/                       # 基础设施配置
│   ├── docker/
│   │   ├── postgres.Dockerfile
│   │   ├── neo4j.Dockerfile
│   │   └── redis.Dockerfile
│   ├── k8s/                     # Kubernetes 配置
│   │   ├── backend.yaml
│   │   ├── agent.yaml
│   │   └── web.yaml
│   └── db/
│       ├── postgres-schema.sql
│       ├── postgres-seed.sql
│       └── neo4j-init.cypher
│
├── docs/                        # 统一文档
│   ├── architecture.md
│   ├── api-spec.md
│   ├── development-guide.md
│   └── interview-demo.md
│
└── scripts/                     # 统一脚本
    ├── setup.sh                 # 一键安装依赖
    ├── demo.sh                  # 完整 demo 演示
    ├── test-all.sh              # 跨项目集成测试
    └── init-db.sh               # 初始化数据库
```

---

## 实施步骤

### 阶段 1: Git 仓库初始化

#### 1.1 检查当前状态

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore

# 检查 221b-go 是否已经有 git
ls -la 221b-go/.git

# 检查远程仓库
cd 221b-go && git remote -v && cd ..

# 记录当前的远程 URL (如果有)
# 输出示例: origin  https://github.com/username/221b-go.git (fetch)
```

#### 1.2 初始化 Monorepo

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore

# 检查是否已有 .git (应该没有)
if [ -d ".git" ]; then
    echo "ERROR: .git already exists in 221b-explore"
    exit 1
fi

# 初始化 git 仓库
git init
echo "✅ Initialized git repository in 221b-explore"
```

#### 1.3 合并 221b-go 的 Git 历史 (保留历史方案)

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore

# 添加 221b-go 作为临时远程源
git remote add go-origin ./221b-go
git fetch go-origin

# 合并历史 (允许不相关的历史)
git merge go-origin/master --allow-unrelated-histories -m "chore: merge 221b-go history into monorepo"

# 移除临时远程源
git remote remove go-origin

echo "✅ Merged 221b-go git history"
```

**注意**: 如果不需要保留 git 历史,跳过此步骤,直接执行阶段 2。

#### 1.4 移除 221b-go 的 .git 目录

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore

# 备份原始仓库信息
cd 221b-go
ORIGINAL_REMOTE=$(git remote get-url origin 2>/dev/null || echo "no-remote")
echo "Original 221b-go remote: $ORIGINAL_REMOTE" > ../221b-go-original-remote.txt
cd ..

# 移除 221b-go 的 .git
rm -rf 221b-go/.git

echo "✅ Removed nested .git from 221b-go"
echo "Original remote saved to: 221b-go-original-remote.txt"
```

---

### 阶段 2: 创建统一配置文件

#### 2.1 创建根目录 .gitignore

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore

cat > .gitignore << 'EOF'
# === Monorepo .gitignore ===

# ============ Go (221b-go) ============
221b-go/**/*.pb.go
221b-go/**/*_grpc.pb.go
221b-go/**/*_http.pb.go
221b-go/wire_gen.go
221b-go/testdata/*.db
221b-go/testdata/tmp/

# Go build artifacts
221b-go/bin/
221b-go/tmp/

# ============ Python (221b-ai-agent) ============
221b-ai-agent/__pycache__/
221b-ai-agent/.pytest_cache/
221b-ai-agent/.venv/
221b-ai-agent/venv/
221b-ai-agent/*.pyc
221b-ai-agent/.coverage
221b-ai-agent/htmlcov/

# ============ Node.js (221b-web) ============
221b-web/node_modules/
221b-web/dist/
221b-web/.vite/
221b-web/build/

# ============ Docker & Runtime ============
*.log
docker-compose.override.yaml
.env.local

# ============ IDE ============
.vscode/
.idea/
*.swp
*.swo

# ============ OS ============
.DS_Store
Thumbs.db

# ============ Secrets ============
*.pem
*.key
*.crt
.env
credentials.json
secrets/
EOF

echo "✅ Created root .gitignore"
```

#### 2.2 创建 docker-compose.yaml

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore

cat > docker-compose.yaml << 'EOF'
version: '3.8'

services:
  # ==================== 数据库集群 ====================
  postgres:
    image: postgres:16-alpine
    container_name: 221b-postgres
    environment:
      POSTGRES_DB: b221
      POSTGRES_USER: b221
      POSTGRES_PASSWORD: dev-password
      POSTGRES_INITDB_ARGS: "--encoding=UTF8 --locale=C"
    ports:
      - "5432:5432"
    volumes:
      - postgres-data:/var/lib/postgresql/data
      - ./infra/db/postgres-schema.sql:/docker-entrypoint-initdb.d/01-schema.sql
      - ./infra/db/postgres-seed.sql:/docker-entrypoint-initdb.d/02-seed.sql
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U b221"]
      interval: 5s
      timeout: 3s
      retries: 5

  neo4j:
    image: neo4j:5.13-community
    container_name: 221b-neo4j
    environment:
      NEO4J_AUTH: neo4j/dev-password
      NEO4J_dbms_memory_heap_max__size: 512M
      NEO4J_dbms_memory_pagecache_size: 256M
    ports:
      - "7474:7474"  # HTTP
      - "7687:7687"  # Bolt
    volumes:
      - neo4j-data:/data
      - ./infra/db/neo4j-init.cypher:/docker-entrypoint-initdb.d/init.cypher
    healthcheck:
      test: ["CMD-SHELL", "cypher-shell -u neo4j -p dev-password 'RETURN 1'"]
      interval: 10s
      timeout: 5s
      retries: 5

  redis:
    image: redis:7-alpine
    container_name: 221b-redis
    ports:
      - "6379:6379"
    volumes:
      - redis-data:/data
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 5s
      timeout: 3s
      retries: 5

  redpanda:
    image: redpandadata/redpanda:v23.2.18
    container_name: 221b-redpanda
    command:
      - redpanda
      - start
      - --smp 1
      - --memory 512M
      - --overprovisioned
      - --node-id 0
      - --kafka-addr PLAINTEXT://0.0.0.0:29092,OUTSIDE://0.0.0.0:9092
      - --advertise-kafka-addr PLAINTEXT://redpanda:29092,OUTSIDE://localhost:9092
    ports:
      - "9092:9092"   # Kafka
      - "8081:8081"   # Schema Registry
      - "9644:9644"   # Admin API
    volumes:
      - redpanda-data:/var/lib/redpanda/data
    healthcheck:
      test: ["CMD-SHELL", "rpk cluster health"]
      interval: 10s
      timeout: 5s
      retries: 5

  # ==================== 应用服务 ====================
  backend:
    build:
      context: ./221b-go
      dockerfile: Dockerfile
    container_name: 221b-backend
    environment:
      DATABASE_DSN: "postgres://b221:dev-password@postgres:5432/b221?sslmode=disable"
      NEO4J_URI: "bolt://neo4j:7687"
      NEO4J_USER: neo4j
      NEO4J_PASSWORD: dev-password
      REDIS_ADDR: "redis:6379"
      KAFKA_BROKERS: "redpanda:29092"
      B221_DEV_JWT_SECRET: "dev-only-change-me"
    ports:
      - "8000:8000"  # HTTP
      - "9000:9000"  # gRPC
    depends_on:
      postgres:
        condition: service_healthy
      neo4j:
        condition: service_healthy
      redis:
        condition: service_healthy
      redpanda:
        condition: service_healthy
    volumes:
      - ./221b-go:/app
    command: ["/app/bin/b221", "-conf", "/app/configs"]

  agent:
    build:
      context: ./221b-ai-agent
      dockerfile: Dockerfile
    container_name: 221b-agent
    environment:
      BACKEND_URL: "http://backend:8000"
      ANTHROPIC_API_KEY: "${ANTHROPIC_API_KEY}"
    ports:
      - "7000:7000"
    depends_on:
      - backend
    volumes:
      - ./221b-ai-agent:/app

  web:
    build:
      context: ./221b-web
      dockerfile: Dockerfile
    container_name: 221b-web
    environment:
      VITE_API_URL: "http://localhost:8000"
    ports:
      - "5173:80"
    depends_on:
      - backend

volumes:
  postgres-data:
  neo4j-data:
  redis-data:
  redpanda-data:
EOF

echo "✅ Created docker-compose.yaml"
```

#### 2.3 创建根目录 Makefile

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore

cat > Makefile << 'EOF'
.PHONY: all setup test demo clean help

# ==================== 主命令 ====================

all: setup test
	@echo "✅ All checks passed"

help:
	@echo "221b-explore Monorepo Commands:"
	@echo ""
	@echo "  make setup       - Install all dependencies"
	@echo "  make test        - Run all tests"
	@echo "  make demo        - Start full stack demo"
	@echo "  make clean       - Clean all artifacts"
	@echo "  make db-up       - Start databases only"
	@echo "  make db-down     - Stop databases"
	@echo "  make backend     - Start backend only"
	@echo "  make agent       - Start agent only"
	@echo "  make web         - Start web only"

# ==================== Setup ====================

setup: setup-backend setup-agent setup-web
	@echo "✅ All dependencies installed"

setup-backend:
	@echo "==> Setting up backend (Go)..."
	cd 221b-go && go mod download
	cd 221b-go && make config || true
	cd 221b-go && make api || true

setup-agent:
	@echo "==> Setting up agent (Python)..."
	cd 221b-ai-agent && python3 -m venv .venv
	cd 221b-ai-agent && .venv/bin/pip install -r requirements.txt

setup-web:
	@echo "==> Setting up web (Node.js)..."
	cd 221b-web && npm install

# ==================== Testing ====================

test: test-backend test-agent test-web
	@echo "✅ All tests passed"

test-backend:
	@echo "==> Testing backend..."
	cd 221b-go && go test -race ./...

test-agent:
	@echo "==> Testing agent..."
	cd 221b-ai-agent && .venv/bin/pytest

test-web:
	@echo "==> Testing web..."
	cd 221b-web && npm run test

# ==================== Database ====================

db-up:
	@echo "==> Starting databases..."
	docker-compose up -d postgres neo4j redis redpanda
	@echo "Waiting for databases to be healthy..."
	@sleep 10
	@echo "✅ Databases ready"

db-down:
	docker-compose down postgres neo4j redis redpanda

db-reset:
	@echo "==> Resetting databases..."
	docker-compose down -v postgres neo4j redis redpanda
	docker-compose up -d postgres neo4j redis redpanda
	@sleep 15
	@echo "✅ Databases reset"

# ==================== Services ====================

backend: db-up
	@echo "==> Starting backend..."
	cd 221b-go && go run ./cmd/b221 -conf ./configs

agent:
	@echo "==> Starting agent..."
	cd 221b-ai-agent && .venv/bin/uvicorn agent:app --host 0.0.0.0 --port 7000 --reload

web:
	@echo "==> Starting web..."
	cd 221b-web && npm run dev

# ==================== Demo ====================

demo:
	@echo "==> Starting full stack demo..."
	docker-compose up -d
	@echo ""
	@echo "✅ Full stack running:"
	@echo "   Backend:  http://localhost:8000"
	@echo "   Agent:    http://localhost:7000"
	@echo "   Web:      http://localhost:5173"
	@echo "   Neo4j:    http://localhost:7474"
	@echo ""
	@echo "Run './scripts/demo.sh' for full demo scenario"

demo-down:
	docker-compose down

# ==================== Cleanup ====================

clean: clean-backend clean-agent clean-web
	@echo "✅ All artifacts cleaned"

clean-backend:
	@echo "==> Cleaning backend..."
	cd 221b-go && rm -rf testdata/*.db testdata/tmp
	cd 221b-go && go clean

clean-agent:
	@echo "==> Cleaning agent..."
	cd 221b-ai-agent && rm -rf __pycache__ .pytest_cache htmlcov .coverage

clean-web:
	@echo "==> Cleaning web..."
	cd 221b-web && rm -rf dist build

clean-all: clean
	@echo "==> Cleaning docker volumes..."
	docker-compose down -v
	@echo "✅ All data cleaned"
EOF

echo "✅ Created root Makefile"
```

#### 2.4 创建根目录 README.md

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore

cat > README.md << 'EOF'
# 221b-explore - AML Investigation Platform

香港 RegTech 公司 221b 的 AI 驱动反洗钱调查平台 Demo。

## 架构

```
┌─────────────────────────────────────────────┐
│         数据库集群 (Go 独占)                 │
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
│   (Python)    │◄────────►│    (React)    │
│  MCP Tools    │   API    │  Vite + UI    │
└───────────────┘          └───────────────┘
```

## 技术栈

| 组件 | 技术 | 说明 |
|-----|------|------|
| **Backend** | Go 1.22 + Kratos v3 | 微服务框架,支持 HTTP/gRPC |
| **Agent** | Python 3.11 + LangGraph | AI Agent 编排 |
| **Web** | React 18 + Vite | 前端 SPA |
| **OLTP** | PostgreSQL 16 | 关系数据库 |
| **Graph** | Neo4j 5.13 | 图数据库 (资金链路) |
| **Cache** | Redis 7 | 缓存 + Session |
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
- 所有数据库 (PostgreSQL, Neo4j, Redis, Redpanda)
- 后端服务 (`:8000` HTTP, `:9000` gRPC)
- Agent 服务 (`:7000`)
- Web 前端 (`:5173`)

访问:
- 🌐 **Web UI**: http://localhost:5173
- 🔧 **Backend API**: http://localhost:8000
- 🤖 **Agent API**: http://localhost:7000
- 📊 **Neo4j Browser**: http://localhost:7474 (neo4j / dev-password)

### 3. 运行测试

```bash
make test
```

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

# 启动后端 (需要数据库先启动)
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
│   ├── api/              # Proto 定义
│   ├── cmd/              # 可执行文件入口
│   ├── internal/         # 内部代码 (service/biz/data)
│   ├── configs/          # 配置文件
│   └── CLAUDE.md         # 开发规范
│
├── 221b-ai-agent/        # Python Agent
│   ├── agent.py          # Agent 主逻辑
│   ├── tools/            # MCP Tools
│   └── tests/
│
├── 221b-web/             # React 前端
│   ├── src/
│   ├── public/
│   └── vite.config.js
│
├── infra/                # 基础设施配置
│   ├── docker/           # Dockerfiles
│   ├── k8s/              # Kubernetes YAML
│   └── db/               # 数据库初始化脚本
│
├── docs/                 # 文档
│   ├── architecture.md
│   └── api-spec.md
│
└── scripts/              # 脚本
    ├── setup.sh
    └── demo.sh
```

### 子项目说明

#### [221b-go](./221b-go/README.md)

Go 后端,提供:
- 立案 API (`POST /v1/cases/ingest`)
- 资金追踪 API (`POST /v1/cases/{id}/trace`)
- JWT 认证 (开发用 `./cmd/devtoken`)

详见: [221b-go/README.md](./221b-go/README.md)

#### [221b-ai-agent](./221b-ai-agent/README.md)

Python Agent,提供:
- MCP Tools (调用后端 API)
- LangGraph 编排
- Claude API 集成

详见: [221b-ai-agent/README.md](./221b-ai-agent/README.md)

#### [221b-web](./221b-web/README.md)

React 前端,提供:
- 案件列表
- 资金链路图 (Sigma.js)
- Agent 对话界面

详见: [221b-web/README.md](./221b-web/README.md)

---

## 面试材料

### Demo 流程

1. **启动全栈**: `make demo` (30 秒)
2. **立案**: 通过 API 提交可疑交易
3. **资金追踪**: 调用追踪 API,展示图谱
4. **Agent 分析**: Agent 自动调用 MCP Tools 分析

详见: [docs/interview-demo.md](./docs/interview-demo.md)

### 架构亮点

- ✅ **Monorepo 管理**: 一个命令启动全栈
- ✅ **微服务架构**: Kratos v3 + 清晰分层 (service/biz/data)
- ✅ **AI Agent**: LangGraph + MCP Tools
- ✅ **图数据库**: Neo4j 资金链路追踪
- ✅ **流式处理**: Redpanda (Kafka 兼容)

---

## 开发规范

### Go 后端

详见 [221b-go/CLAUDE.md](./221b-go/CLAUDE.md):
- 严格的三层架构 (service/biz/data)
- DTO/DO/PO 转换规范
- Wire 依赖注入

### Git 提交

使用 Conventional Commits:
```bash
git commit -m "feat(backend): add trace API"
git commit -m "fix(agent): handle timeout error"
git commit -m "docs: update architecture diagram"
```

### 测试

每个子项目必须通过测试:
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

### Q: 如何查看日志?

```bash
docker-compose logs -f backend
docker-compose logs -f agent
```

### Q: 如何修改配置?

- **Backend**: 编辑 `221b-go/configs/config.yaml`
- **Agent**: 编辑 `221b-ai-agent/.env`
- **Web**: 编辑 `221b-web/.env.local`

---

## License

MIT

## 原始仓库

- **221b-go**: 原始开发仓库 (已迁移到此 monorepo)

---

**Generated**: 2026-11-21  
**Maintained by**: 221b Team
EOF

echo "✅ Created root README.md"
```

---

### 阶段 3: 创建基础设施配置

#### 3.1 创建 infra 目录结构

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore

mkdir -p infra/db
mkdir -p infra/docker
mkdir -p infra/k8s

echo "✅ Created infra directories"
```

#### 3.2 创建数据库初始化脚本

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore

cat > infra/db/postgres-schema.sql << 'EOF'
-- 221b PostgreSQL Schema

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

CREATE TABLE cases (
    case_id VARCHAR(64) PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL,
    case_key VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'open',
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    UNIQUE(tenant_id, case_key)
);

CREATE INDEX idx_cases_tenant ON cases(tenant_id);
CREATE INDEX idx_cases_status ON cases(status);

CREATE TABLE transactions (
    txn_id VARCHAR(64) PRIMARY KEY,
    case_id VARCHAR(64) REFERENCES cases(case_id),
    from_account VARCHAR(128) NOT NULL,
    to_account VARCHAR(128) NOT NULL,
    amount_minor BIGINT NOT NULL,
    currency VARCHAR(8) NOT NULL,
    booked_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_txns_case ON transactions(case_id);
CREATE INDEX idx_txns_from ON transactions(from_account);
CREATE INDEX idx_txns_to ON transactions(to_account);

CREATE TABLE subjects (
    subject_id VARCHAR(64) PRIMARY KEY,
    case_id VARCHAR(64) REFERENCES cases(case_id),
    name_zh VARCHAR(256),
    name_en VARCHAR(256),
    account VARCHAR(128) NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_subjects_case ON subjects(case_id);
EOF

cat > infra/db/postgres-seed.sql << 'EOF'
-- 221b PostgreSQL Seed Data (for demo)

-- Insert demo case
INSERT INTO cases (case_id, tenant_id, case_key, status) VALUES
('case-demo-001', 'bank-hk-01', 'HK001', 'open');

-- Insert demo transactions
INSERT INTO transactions (txn_id, case_id, from_account, to_account, amount_minor, currency, booked_at) VALUES
('t1', 'case-demo-001', 'HK001', 'HK002', 5000000, 'HKD', '2026-03-15 10:00:00'),
('t2', 'case-demo-001', 'HK002', 'HK003', 3000000, 'HKD', '2026-03-15 14:00:00');

-- Insert demo subjects
INSERT INTO subjects (subject_id, case_id, name_zh, name_en, account) VALUES
('subj-1', 'case-demo-001', '张伟', 'ZHANG Wei', 'HK001');
EOF

cat > infra/db/neo4j-init.cypher << 'EOF'
// 221b Neo4j Initialization

CREATE CONSTRAINT account_id IF NOT EXISTS FOR (a:Account) REQUIRE a.id IS UNIQUE;
CREATE INDEX account_tenant IF NOT EXISTS FOR (a:Account) ON (a.tenant_id);

// Demo data
CREATE (a1:Account {id: 'HK001', tenant_id: 'bank-hk-01', name: 'ZHANG Wei'})
CREATE (a2:Account {id: 'HK002', tenant_id: 'bank-hk-01', name: 'LI Ming'})
CREATE (a3:Account {id: 'HK003', tenant_id: 'bank-hk-01', name: 'WANG Fang'})

CREATE (a1)-[:TRANSFERRED {txn_id: 't1', amount: 5000000, currency: 'HKD', booked_at: datetime('2026-03-15T10:00:00')}]->(a2)
CREATE (a2)-[:TRANSFERRED {txn_id: 't2', amount: 3000000, currency: 'HKD', booked_at: datetime('2026-03-15T14:00:00')}]->(a3);
EOF

echo "✅ Created database initialization scripts"
```

---

### 阶段 4: 创建 Python Agent

#### 4.1 创建 221b-ai-agent 基本结构

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore/221b-ai-agent

# 创建目录结构
mkdir -p tools
mkdir -p tests

# 创建 requirements.txt
cat > requirements.txt << 'EOF'
# Agent Framework
langgraph>=0.0.20
langchain>=0.1.0
anthropic>=0.18.0

# HTTP Client
httpx>=0.26.0
pydantic>=2.5.0

# MCP
mcp>=0.1.0

# Testing
pytest>=7.4.0
pytest-asyncio>=0.21.0

# Development
uvicorn>=0.25.0
fastapi>=0.109.0
EOF

# 创建 pyproject.toml
cat > pyproject.toml << 'EOF'
[project]
name = "221b-ai-agent"
version = "0.1.0"
description = "AI Agent for 221b AML Investigation Platform"
requires-python = ">=3.11"
dependencies = [
    "langgraph>=0.0.20",
    "langchain>=0.1.0",
    "anthropic>=0.18.0",
    "httpx>=0.26.0",
    "pydantic>=2.5.0",
    "uvicorn>=0.25.0",
    "fastapi>=0.109.0",
]

[project.optional-dependencies]
dev = [
    "pytest>=7.4.0",
    "pytest-asyncio>=0.21.0",
]

[build-system]
requires = ["setuptools>=68.0"]
build-backend = "setuptools.build_meta"
EOF

# 创建 .env.example
cat > .env.example << 'EOF'
ANTHROPIC_API_KEY=your-api-key-here
BACKEND_URL=http://localhost:8000
LOG_LEVEL=INFO
EOF

# 创建 README.md
cat > README.md << 'EOF'
# 221b-ai-agent

Python AI Agent for 221b AML Investigation Platform.

## Features

- LangGraph orchestration
- MCP Tools for backend API calls
- Claude API integration

## Setup

```bash
python3 -m venv .venv
source .venv/bin/activate
pip install -r requirements.txt
```

## Run

```bash
# Copy .env.example to .env and fill in your API key
cp .env.example .env

# Start agent server
uvicorn agent:app --host 0.0.0.0 --port 7000 --reload
```

## Test

```bash
pytest
```
EOF

# 创建基本的 agent.py
cat > agent.py << 'EOF'
"""
221b AI Agent
"""
from fastapi import FastAPI
from pydantic import BaseModel

app = FastAPI(title="221b-ai-agent")

class Query(BaseModel):
    text: str

@app.get("/health")
async def health():
    return {"status": "ok"}

@app.post("/query")
async def query(q: Query):
    # TODO: Implement LangGraph agent
    return {"result": f"Received: {q.text}"}
EOF

# 创建 Dockerfile
cat > Dockerfile << 'EOF'
FROM python:3.11-slim

WORKDIR /app

COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

COPY . .

CMD ["uvicorn", "agent:app", "--host", "0.0.0.0", "--port", "7000"]
EOF

echo "✅ Created 221b-ai-agent structure"
```

---

### 阶段 5: Git 提交和远程仓库配置

#### 5.1 提交初始 Monorepo

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore

# 添加所有文件
git add .

# 提交
git commit -m "chore: initialize 221b-explore monorepo

- Add unified docker-compose.yaml
- Add root Makefile for cross-project commands
- Add root README.md with architecture
- Add infra/ with database initialization scripts
- Add 221b-ai-agent skeleton
- Keep 221b-go and 221b-web in subdirectories
"

echo "✅ Committed monorepo structure"
```

#### 5.2 配置远程仓库

**方案 A: 创建新的远程仓库 (推荐)**

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore

# 在 GitHub/GitLab 创建新仓库: 221b-explore
# 然后添加远程:

git remote add origin https://github.com/YOUR_USERNAME/221b-explore.git

# 或者使用 SSH:
# git remote add origin git@github.com:YOUR_USERNAME/221b-explore.git

# 推送到远程
git branch -M main
git push -u origin main

echo "✅ Pushed to remote repository"
```

**方案 B: 使用现有的 221b-go 远程仓库 (如果你想保留原 URL)**

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore

# 读取保存的原始远程 URL
ORIGINAL_REMOTE=$(cat 221b-go-original-remote.txt | cut -d' ' -f3)

if [ "$ORIGINAL_REMOTE" != "no-remote" ]; then
    # 使用原来的 221b-go 远程地址
    git remote add origin $ORIGINAL_REMOTE
    
    # 强制推送 (会覆盖远程的 221b-go 历史)
    git branch -M main
    git push -u origin main --force
    
    echo "⚠️  WARNING: Force pushed to original 221b-go remote"
    echo "   The remote now contains the full monorepo"
    echo "   Original 221b-go history is preserved in commits"
else
    echo "❌ No original remote found. Use Method A to create a new repository."
fi
```

#### 5.3 更新 221b-go 原仓库 (如果使用方案 B)

```bash
# 在原 221b-go 仓库添加迁移说明
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore

cat > 221b-go/MIGRATION.md << 'EOF'
# 迁移说明

此项目已迁移到 monorepo 结构。

## 新仓库

- **URL**: [填写你的新仓库 URL]
- **目录**: `221b-go/` (在 monorepo 根目录下)

## 为什么迁移?

- 统一管理 Backend (Go), Agent (Python), Web (React)
- 一键启动全栈: `make demo`
- 简化 CI/CD 和版本管理

## 如何获取?

```bash
git clone [新仓库 URL]
cd 221b-explore
make setup
make demo
```

## 原始历史

原 221b-go 的 git 历史已完整保留在新 monorepo 中。
EOF

git add 221b-go/MIGRATION.md
git commit -m "docs: add migration notice for 221b-go"
git push

echo "✅ Added migration notice"
```

---

### 阶段 6: 验证和测试

#### 6.1 验证目录结构

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore

echo "==> Checking directory structure..."

tree -L 2 -I 'node_modules|.venv|.git' || ls -la

echo ""
echo "Expected structure:"
echo "  ✓ 221b-go/"
echo "  ✓ 221b-web/"
echo "  ✓ 221b-ai-agent/"
echo "  ✓ infra/"
echo "  ✓ docker-compose.yaml"
echo "  ✓ Makefile"
echo "  ✓ README.md"
```

#### 6.2 测试 Makefile 命令

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore

# 测试 help
make help

# 测试 setup (不运行,只显示)
make -n setup

echo "✅ Makefile commands verified"
```

#### 6.3 测试 Docker Compose

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore

# 验证 docker-compose.yaml 语法
docker-compose config

# 启动数据库测试
docker-compose up -d postgres redis

# 等待启动
sleep 5

# 检查状态
docker-compose ps

# 停止
docker-compose down

echo "✅ Docker Compose verified"
```

---

## 实施检查清单

完成后检查以下项目:

### Git 仓库
- [ ] `221b-explore/.git` 已创建
- [ ] `221b-go/.git` 已移除
- [ ] Git 历史已合并 (如果使用历史保留方案)
- [ ] 远程仓库已配置
- [ ] 已推送到远程

### 文件结构
- [ ] 根目录有 `docker-compose.yaml`
- [ ] 根目录有 `Makefile`
- [ ] 根目录有 `README.md`
- [ ] 根目录有 `.gitignore`
- [ ] `infra/db/` 有数据库初始化脚本
- [ ] `221b-ai-agent/` 有基本结构

### 子项目
- [ ] `221b-go/` 保持原有结构
- [ ] `221b-web/` 保持原有结构
- [ ] `221b-ai-agent/` 有 `requirements.txt`
- [ ] 各子项目的 README.md 已更新

### 功能测试
- [ ] `make help` 显示命令列表
- [ ] `docker-compose config` 无错误
- [ ] `make setup` 可以安装依赖 (实际运行时)
- [ ] `make demo` 可以启动全栈 (实际运行时)

---

## 后续开发工作流

### 日常开发

```bash
# 1. 拉取最新代码
git pull

# 2. 启动数据库
make db-up

# 3. 启动你要开发的服务
make backend   # 或 make agent, make web

# 4. 修改代码...

# 5. 运行测试
make test-backend  # 或 test-agent, test-web

# 6. 提交
git add .
git commit -m "feat(backend): add new API"
git push
```

### 添加新功能

```bash
# 1. 创建分支
git checkout -b feature/new-api

# 2. 开发...

# 3. 测试
make test

# 4. 提交
git commit -m "feat: add new API"

# 5. 推送并创建 PR
git push -u origin feature/new-api
```

### 更新依赖

```bash
# Go
cd 221b-go && go get -u ./... && go mod tidy

# Python
cd 221b-ai-agent && .venv/bin/pip install --upgrade -r requirements.txt

# Node.js
cd 221b-web && npm update
```

---

## 故障排除

### 问题: Git 历史合并冲突

```bash
# 放弃合并,使用简单复制方案
git merge --abort

# 移除 .git 并重新初始化
rm -rf .git
git init
git add .
git commit -m "chore: initialize monorepo"
```

### 问题: Docker Compose 端口冲突

```bash
# 检查端口占用
lsof -i :8000
lsof -i :5432

# 修改 docker-compose.yaml 端口映射
# 例如: "15432:5432" 代替 "5432:5432"
```

### 问题: 子项目依赖安装失败

```bash
# Go: 清理缓存
cd 221b-go && go clean -modcache

# Python: 重建虚拟环境
cd 221b-ai-agent && rm -rf .venv && python3 -m venv .venv

# Node.js: 清理 node_modules
cd 221b-web && rm -rf node_modules && npm install
```

---

## 面试演示脚本

### 1. 克隆仓库 (30 秒)

```bash
git clone https://github.com/YOUR_USERNAME/221b-explore.git
cd 221b-explore
```

### 2. 安装依赖 (2 分钟)

```bash
make setup
```

### 3. 启动全栈 (1 分钟)

```bash
make demo
```

### 4. 演示功能 (5 分钟)

```bash
# 打开浏览器
open http://localhost:5173  # Web UI
open http://localhost:7474  # Neo4j Browser

# 调用 API
cd scripts && ./demo.sh
```

### 5. 讲解架构 (5 分钟)

展示:
- Monorepo 结构
- 三层架构 (service/biz/data)
- MCP Tools 集成
- 图数据库资金链路

---

## 完成

执行以上所有步骤后,你将得到:

✅ 一个统一的 `221b-explore` monorepo  
✅ 保留 `221b-go` 的 git 历史  
✅ 统一的 `docker-compose.yaml` 启动全栈  
✅ 统一的 `Makefile` 管理所有命令  
✅ 完整的 `infra/` 基础设施配置  
✅ 基本的 `221b-ai-agent` 结构  
✅ 远程 git 仓库已配置  

---

**生成时间**: 2026-11-21  
**执行者**: Grok 4.7 或手动执行  
**预计耗时**: 15-30 分钟
