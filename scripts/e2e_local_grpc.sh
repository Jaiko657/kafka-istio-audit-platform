#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(dirname "$SCRIPT_DIR")"
cd "$ROOT"

COMPOSE="docker compose -f deploy/docker-compose.yml"

wait_http() {
    local url="$1" label="$2" timeout="${3:-90}"
    echo "      Waiting for $label..."
    local deadline=$(( $(date +%s) + timeout ))
    until curl -sf --max-time 2 "$url" > /dev/null 2>&1; do
        [[ $(date +%s) -lt $deadline ]] || { echo "ERROR: $label did not become healthy within ${timeout}s"; exit 1; }
        sleep 2
    done
    echo "      $label ready"
}

echo "[0/6] Tearing down any previous run..."
$COMPOSE down --remove-orphans --volumes 2>/dev/null || true

echo "[1/6] Building images (Go compiles on Linux — no host toolchain needed)..."
$COMPOSE build ingestor query-api producer

echo "[2/6] Starting Postgres..."
$COMPOSE up -d postgres
echo "      Waiting for Postgres to be healthy..."
until docker inspect deploy-postgres-1 --format '{{.State.Health.Status}}' 2>/dev/null | grep -q "healthy"; do
    sleep 2
done
echo "      OK"

echo "[3/6] Applying schema migration..."
docker exec -i deploy-postgres-1 psql -U postgres -d audit < deploy/migrations/001_init.sql 2>/dev/null || true
echo "      OK"

echo "[4/6] Starting ingestor and query-api..."
$COMPOSE up -d ingestor query-api
wait_http "http://localhost:9091/healthz" "ingestor"
wait_http "http://localhost:8080/healthz"  "query-api"

echo "[5/6] Sending 5 events via producer (tenant=tnt_e2e)..."
for i in $(seq 1 5); do
    $COMPOSE run --rm --no-deps producer
done

echo "[6/6] Querying results from query-api..."
sleep 1
start="2026-01-01T00:00:00Z"
end="2030-12-31T00:00:00Z"
echo ""
echo "--- Response ---"
curl -s -H "X-API-Key: e2ekey" \
    "http://localhost:8080/v1/audit/events?start=${start}&end=${end}&limit=10" | python3 -m json.tool 2>/dev/null || \
curl -s -H "X-API-Key: e2ekey" \
    "http://localhost:8080/v1/audit/events?start=${start}&end=${end}&limit=10"
echo ""
echo "--- End ---"
echo ""

echo "Tearing down..."
$COMPOSE down --remove-orphans --volumes 2>/dev/null || true

echo "E2E complete."
