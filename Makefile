.PHONY: all setup test demo clean help

# ==================== 主命令 ====================

all: setup test
	@echo "All checks passed"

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
	@echo "All dependencies installed"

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
	@echo "All tests passed"

test-backend:
	@echo "==> Testing backend..."
	cd 221b-go && go test -race ./...

test-agent:
	@echo "==> Testing agent..."
	cd 221b-ai-agent && .venv/bin/pytest

test-web:
	@echo "==> Checking web (no test script; production build)..."
	cd 221b-web && npm run build

# ==================== Database ====================

db-up:
	@echo "==> Starting databases..."
	docker-compose up -d postgres neo4j redis redpanda
	@echo "Waiting for databases to be healthy..."
	@sleep 10
	@echo "Databases ready"

db-down:
	docker-compose stop postgres neo4j redis redpanda

db-reset:
	@echo "==> Resetting databases..."
	docker-compose stop postgres neo4j redis redpanda
	docker-compose rm -fv postgres neo4j redis redpanda
	docker-compose up -d postgres neo4j redis redpanda
	@sleep 15
	@echo "Databases reset"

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
	@echo "Full stack running:"
	@echo "   Backend:  http://localhost:8000"
	@echo "   Agent:    http://localhost:7000"
	@echo "   Web:      http://localhost:5173"
	@echo "   Neo4j:    http://localhost:7474"
	@echo ""
	@echo "Run './scripts/demo.sh' for the health check"

demo-down:
	docker-compose down

# ==================== Cleanup ====================

clean: clean-backend clean-agent clean-web
	@echo "All artifacts cleaned"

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
	@echo "All data cleaned"
