# Architecture

`221b-explore` is one git repository with three apps.

| Path | Role |
|---|---|
| `221b-go` | Kratos v3 investigation service. Cases live in memory. HTTP `:8000`, gRPC `:9000`, agent gate `:8100`. |
| `221b-web` | Vue 3 + Vite board. Talks to the HTTP API. `VITE_API_BASE` defaults to `http://127.0.0.1:8000`. |
| `221b-ai-agent` | FastAPI skeleton on `:7000`. `/health` and `/query` only. |

`docker-compose.yaml` also starts PostgreSQL, Neo4j, Redis, and Redpanda. Those processes are the target platform. The Go binary does not open them. Kafka stays off unless `221b-go/configs/config.yaml` sets `kafka.enabled: true`. That file currently points brokers at `127.0.0.1:19092`, while this compose file publishes Redpanda on `9092`.

The HTTP contract is `221b-go/openapi.yaml`. The proto is `221b-go/api/b221/v1/investigation.proto`.
