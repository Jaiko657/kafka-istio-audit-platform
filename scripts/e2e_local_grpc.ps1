$ErrorActionPreference = "Stop"
$root = Split-Path $PSScriptRoot -Parent
Set-Location $root

$compose = "docker compose -f deploy/docker-compose.yml"

function Wait-Http($url, $label, $timeoutSec = 90) {
    Write-Host "      Waiting for $label..."
    $deadline = (Get-Date).AddSeconds($timeoutSec)
    while ((Get-Date) -lt $deadline) {
        try {
            $r = Invoke-WebRequest -Uri $url -UseBasicParsing -TimeoutSec 2 -ErrorAction Stop
            if ($r.StatusCode -eq 200) { Write-Host "      $label ready"; return }
        } catch {}
        Start-Sleep 2
    }
    Write-Error "$label did not become healthy within ${timeoutSec}s"
    exit 1
}

Write-Host "[0/6] Tearing down any previous run..."
docker compose -f deploy/docker-compose.yml down --remove-orphans --volumes *>$null

Write-Host "[1/6] Building images (Go compiles on Linux - no Windows toolchain needed)..."
Invoke-Expression "$compose build ingestor query-api producer"
if ($LASTEXITCODE -ne 0) { Write-Error "docker build failed"; exit 1 }
Write-Host "      OK"

Write-Host "[2/6] Starting Postgres..."
Invoke-Expression "$compose up -d postgres"
Write-Host "      Waiting for Postgres to be healthy..."
$deadline = (Get-Date).AddSeconds(60)
while ((Get-Date) -lt $deadline) {
    $health = docker inspect deploy-postgres-1 --format "{{.State.Health.Status}}" 2>&1
    if ($health -eq "healthy") { break }
    Start-Sleep 2
}
Write-Host "      OK"

Write-Host "[3/6] Applying schema migration..."
$ErrorActionPreference = "Continue"
Get-Content deploy/migrations/001_init.sql | docker exec -i deploy-postgres-1 psql -U postgres -d audit 2>&1 | Out-Null
$ErrorActionPreference = "Stop"
Write-Host "      OK"

Write-Host "[4/6] Starting ingestor and query-api..."
Invoke-Expression "$compose up -d ingestor query-api"
Wait-Http "http://localhost:9091/healthz" "ingestor"
Wait-Http "http://localhost:8080/healthz"  "query-api"

Write-Host "[5/6] Sending 5 events via producer (tenant=tnt_e2e)..."
1..5 | ForEach-Object {
    Invoke-Expression "$compose run --rm --no-deps producer"
}

Write-Host "[6/6] Querying results from query-api..."
Start-Sleep -Seconds 1
$start   = "2026-01-01T00:00:00Z"
$end     = "2030-12-31T00:00:00Z"
$apiUrl  = "http://localhost:8080/v1/audit/events?start=${start}&end=${end}&limit=10"
$json    = curl.exe -s -H "X-API-Key: e2ekey" $apiUrl

Write-Host ""
Write-Host "--- Response ---"
$json | ConvertFrom-Json | ConvertTo-Json -Depth 6
Write-Host "--- End ---"
Write-Host ""

Write-Host "Tearing down..."
docker compose -f deploy/docker-compose.yml down --remove-orphans --volumes *>$null

Write-Host "E2E complete."
