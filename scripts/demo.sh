#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

echo "Checking backend /healthz"
curl -fsS http://127.0.0.1:8000/healthz
echo
echo "Checking agent /health"
curl -fsS http://127.0.0.1:7000/health
echo
echo "Web UI: http://127.0.0.1:5173"
echo "Ingest and case flow: 221b-web/README.md"
