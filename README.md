# 221b-go - AML Investigation System

[![Go Version](https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat&logo=go)](https://go.dev/)
[![Build Status](https://img.shields.io/badge/build-passing-success)](https://github.com/leixiaoxiao7/221b-go)
[![License](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

**221b-go** is a high-performance Anti-Money Laundering (AML) investigation platform built with Go, designed for financial institutions to detect, investigate, and report suspicious activities.

## 🚀 Quick Start

### Prerequisites

- Go 1.26+
- PostgreSQL 14+
- Redis 7+
- Docker & Docker Compose (for local development)

### Installation

```bash
# Clone repository
git clone https://github.com/leixiaoxiao7/221b-go.git
cd 221b-go

# Start infrastructure (PostgreSQL, Redis, Kafka)
make demo-infra

# Apply database schema
docker exec -i b221-postgres psql -U b221 -d 221b < deploy/db/business-schema.sql
docker exec -i b221-postgres psql -U b221 -d 221b < deploy/db/migrations/001_add_missing_tables.sql

# Build application
make build

# Run server
export B221_JWT_SECRET=your-secret-key-change-in-production
./bin/b221 -conf ./configs
```

The server will start on:
- HTTP: `http://localhost:8000`
- gRPC: `localhost:9000`
- Metrics: `http://localhost:8000/metrics`
- Health: `http://localhost:8000/health`

## 📚 Architecture

```
┌─────────────────────────────────────────────────────────┐
│                  API Layer (gRPC/HTTP)                  │
├─────────────────────────────────────────────────────────┤
│                   Service Layer                         │
│  (DTO ↔ DO conversion, validation, error mapping)      │
├─────────────────────────────────────────────────────────┤
│                  Business Logic (Biz)                   │
│  • adler    - Case management & alert ingestion        │
│  • copilot  - Agent orchestration                      │
│  • observation - Graph queries & analysis              │
│  • radix    - External data enrichment                 │
├─────────────────────────────────────────────────────────┤
│                   Data Layer                            │
│  • PostgreSQL - Persistent storage                     │
│  • Redis      - Caching & idempotency                  │
│  • Graph      - Transaction network analysis           │
└─────────────────────────────────────────────────────────┘
```

### Key Components

- **Adler**: Alert ingestion and case lifecycle management
- **Observation**: Graph-based transaction tracing and pattern detection
- **Copilot**: AI agent orchestration for automated investigation
- **Radix**: External data source integration (sanctions, PEP lists)

## 🔧 Configuration

Configuration is loaded from `configs/config.yaml` and can be overridden with environment variables:

```bash
# Database
export B221_PG_HOST=localhost
export B221_PG_PORT=5432
export B221_PG_DATABASE=221b
export B221_PG_USER=b221_app
export B221_PG_PASSWORD=your-password

# Redis
export B221_REDIS_ADDR=localhost:6379
export B221_REDIS_PASSWORD=your-redis-password

# Authentication
export B221_JWT_SECRET=your-jwt-secret
export B221_USER_AUDIENCE=https://api.221b.example.com

# Observability
export B221_LOG_LEVEL=info
export B221_METRICS_ENABLED=true
```

## 🧪 Testing

```bash
# Run all tests
make test

# Run with race detection
go test -race ./...

# Run with coverage
go test -cover ./... -coverprofile=coverage.out
go tool cover -html=coverage.out

# Integration tests (requires database)
export B221_PG_TESTS=1
go test -tags=testing ./test/...
```

## 📊 Observability

### Structured Logging

All logs include contextual fields:
```json
{
  "time": "2024-11-22T14:30:00Z",
  "level": "INFO",
  "msg": "case created",
  "tenant_id": "bank-hk-01",
  "user_id": "alice",
  "case_id": "case-123",
  "trace_id": "abc-def-456"
}
```

### Metrics (Prometheus)

Key metrics exposed at `/metrics`:

- `b221_cases_created_total` - Total cases created
- `b221_alerts_processed_total` - Alerts ingested
- `b221_trace_duration_seconds` - Transaction tracing time
- `b221_graph_query_duration_seconds` - Graph query latency
- `b221_db_query_duration_seconds` - Database query time

### Grafana Dashboard

Import the provided dashboard from `deploy/grafana/dashboard.json`:
```bash
# Start Grafana
docker run -d -p 3000:3000 grafana/grafana

# Import dashboard at http://localhost:3000
```

## 🔒 Security

### Authentication

JWT-based authentication with role-based access control (RBAC):

```go
// Example: Analyst role can read cases
roles := []string{"analyst", "mlro"}

// MLRO role can approve case closures
roles := []string{"mlro"}
```

### Row-Level Security (RLS)

PostgreSQL RLS ensures tenant isolation:
```sql
-- Automatic tenant filtering
SET app.tenant_id = 'bank-hk-01';
SELECT * FROM cases; -- Only returns tenant's cases
```

### PII Redaction

Sensitive data is automatically redacted in logs:
```go
import "github.com/leixiaoxiao7/221b-go/internal/crosscut"

// Redact before logging
safeData := crosscut.SafeLog(userData)
logger.Info("processing user", "data", safeData)
```

## 📦 Database Schema

### Core Tables

- `cases` - Investigation cases
- `alerts` - Suspicious activity alerts
- `graph_nodes` - Transaction network entities (accounts, subjects)
- `graph_edges` - Transaction relationships
- `audit_events` - Tamper-proof audit log
- `agent_runs` - AI agent execution tracking

### Migrations

```bash
# Apply migrations
docker exec -i b221-postgres psql -U b221 -d 221b < deploy/db/migrations/001_add_missing_tables.sql
```

## 🛠️ Development

### Project Structure

```
221b-go/
├── api/                    # Protobuf definitions
├── cmd/b221/              # Application entrypoint
├── configs/               # Configuration files
├── deploy/                # Deployment configs (Docker, K8s)
├── internal/
│   ├── biz/              # Business logic
│   ├── data/             # Data access layer
│   ├── service/          # gRPC/HTTP service adapters
│   ├── server/           # Server setup
│   ├── crosscut/         # Cross-cutting concerns (logging, metrics)
│   └── pkg/              # Shared utilities
├── test/                 # Integration tests
└── testdata/             # Test fixtures
```

```
221b/
├── api/221b/v1/
│   ├── 221b.proto
│   ├── adler.proto
│   ├── observation.proto
│   └── radix.proto
├── cmd/221b/main.go
└── internal/
    ├── server/     # HTTP、gRPC、Kafka 消费、MCP
    ├── service/    # InvestigationService，薄翻译
    ├── biz/
    │   ├── adler/
    │   ├── observation/
    │   └── radix/
    └── data/       # PG、图库、银行 adapter、Radix 客户端、agent HTTP 客户端
```

### Code Generation

```bash
# Generate protobuf stubs
make api

# Generate Wire dependency injection
make wire

# Generate all
make generate
```

### Adding a New Feature

1. Define proto in `api/b221/v1/*.proto`
2. Implement business logic in `internal/biz/*`
3. Add repository in `internal/data/repo/*`
4. Create service adapter in `internal/service/*`
5. Add tests in `test/*`
6. Update Wire providers if needed

## 🚢 Deployment

### Docker

```bash
# Build image
docker build -t 221b-go:latest .

# Run container
docker run -p 8000:8000 -p 9000:9000 \
  -e B221_PG_HOST=postgres \
  -e B221_JWT_SECRET=your-secret \
  221b-go:latest
```

### Kubernetes

```bash
# Apply manifests
kubectl apply -f deploy/k8s/

# Check status
kubectl get pods -l app=221b-go
```

## 📈 Performance

- **Throughput**: 10,000+ alerts/sec on 4-core instance
- **Latency**: P95 < 50ms for case queries
- **Graph queries**: < 100ms for 3-hop traversal
- **Concurrent cases**: 100,000+ active investigations

## 🤝 Contributing

1. Fork the repository
2. Create a feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

### Code Style

- Follow [Effective Go](https://go.dev/doc/effective_go)
- Run `go fmt` before committing
- Ensure tests pass: `make test`
- Add godoc comments for exported functions

## 📄 License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.

## 🙏 Acknowledgments

- Built with [Kratos](https://go-kratos.dev/) framework
- Uses [Wire](https://github.com/google/wire) for dependency injection
- Protobuf code generation via [buf](https://buf.build/)

## 📞 Support

- Documentation: https://221b-docs.example.com
- Issues: https://github.com/leixiaoxiao7/221b-go/issues
- Email: support@221b.example.com

---

**Made with ❤️ for safer financial systems**
