#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
mkdir -p bin

echo "[1/7] Starting Postgres via docker compose..."
docker compose -f deploy/docker-compose.yml up -d postgres
echo "      Waiting for Postgres to be ready..."
sleep 6

echo "[2/7] Applying migration..."
docker exec -i deploy-postgres-1 psql -U postgres -d audit < deploy/migrations/001_init.sql 2>/dev/null || true
echo "      OK"

echo "[3/7] Building binaries..."
go build -o bin/ingestor  ./services/ingestor/...
go build -o bin/query-api ./services/query-api/...
go build -o bin/producer  ./services/producer/...
echo "      OK"

echo "[4/7] Starting ingestor on :9090..."
DB_HOST=localhost DB_PORT=5432 DB_NAME=audit DB_USER=postgres DB_PASSWORD=postgres DB_SSLMODE=disable \
    ./bin/ingestor &
INGESTOR_PID=$!
sleep 2
echo "      PID $INGESTOR_PID"

echo "[5/7] Starting query-api on :8080..."
API_KEY_MAP="e2ekey=tnt_e2e" ./bin/query-api &
QUERYAPI_PID=$!
sleep 2
echo "      PID $QUERYAPI_PID"

echo "[6/7] Sending 5 events via producer (tenant=tnt_e2e)..."
for i in 1 2 3 4 5; do
    TENANT_ID=tnt_e2e SERVICE_NAME=e2e-test RATE_PER_SEC=0 ./bin/producer
done

echo "[7/7] Querying results from query-api..."
START="2026-01-01T00:00:00Z"
END="2030-12-31T00:00:00Z"
echo ""
echo "--- Response ---"
curl -s -H "X-API-Key: e2ekey" \
    "http://localhost:8080/v1/audit/events?start=$START&end=$END&limit=10" | jq .
echo "--- End ---"
echo ""

echo "Stopping services..."
kill "$INGESTOR_PID" "$QUERYAPI_PID" 2>/dev/null || true

echo "E2E complete."
