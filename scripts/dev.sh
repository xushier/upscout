#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

mkdir -p data

export PORT="${PORT:-8080}"
export DATA_DIR="${DATA_DIR:-./data}"
export ADMIN_PASSWORD="${ADMIN_PASSWORD:-admin12345}"

(cd web && npm run dev) &
FRONTEND_PID=$!
trap 'kill $FRONTEND_PID 2>/dev/null || true; kill 0' EXIT

go run ./cmd/upscout
