#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
echo "PostgreSQL applies infra/db/postgres-*.sql on first volume creation."
echo "Neo4j does not. Run infra/db/neo4j-init.cypher in Neo4j Browser after it is up."
docker-compose up -d postgres neo4j redis redpanda
