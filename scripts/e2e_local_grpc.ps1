$ErrorActionPreference = "Stop"
$root = Split-Path $PSScriptRoot -Parent
Set-Location $root

$null = New-Item -ItemType Directory -Path "bin" -Force

Write-Host "[0/7] Freeing ports 9090 and 8080..."
foreach ($port in @(9090, 8080)) {
    $conn = Get-NetTCPConnection -LocalPort $port -ErrorAction SilentlyContinue
    if ($conn) {
        Stop-Process -Id $conn.OwningProcess -Force -ErrorAction SilentlyContinue
        Write-Host "      Killed existing process on :$port"
    }
}

Write-Host "[1/7] Starting Postgres via docker compose..."
docker compose -f deploy/docker-compose.yml up -d postgres
Write-Host "      Waiting for Postgres to be ready..."
Start-Sleep -Seconds 6

Write-Host "[2/7] Applying migration (skipping errors if already applied)..."
$ErrorActionPreference = "Continue"
Get-Content deploy/migrations/001_init.sql | docker exec -i deploy-postgres-1 psql -U postgres -d audit 2>&1 | Out-Null
$ErrorActionPreference = "Stop"
Write-Host "      OK"

Write-Host "[3/7] Building binaries..."
go build -o bin\ingestor.exe .\services\ingestor\...
go build -o bin\query-api.exe .\services\query-api\...
go build -o bin\producer.exe .\services\producer\...
Write-Host "      OK"

Write-Host "[4/7] Starting ingestor on :9090..."
$env:DB_HOST     = "localhost"
$env:DB_PORT     = "5432"
$env:DB_NAME     = "audit"
$env:DB_USER     = "postgres"
$env:DB_PASSWORD = "postgres"
$env:DB_SSLMODE  = "disable"
$ingestor = Start-Process -FilePath ".\bin\ingestor.exe" -PassThru -WindowStyle Hidden
Start-Sleep -Seconds 2
Write-Host "      PID $($ingestor.Id)"

Write-Host "[5/7] Starting query-api on :8080..."
$env:API_KEY_MAP = "e2ekey=tnt_e2e"
$queryApi = Start-Process -FilePath ".\bin\query-api.exe" -PassThru -WindowStyle Hidden
Start-Sleep -Seconds 2
Write-Host "      PID $($queryApi.Id)"

Write-Host "[6/7] Sending 5 events via producer (tenant=tnt_e2e)..."
$env:TENANT_ID   = "tnt_e2e"
$env:SERVICE_NAME = "e2e-test"
$env:RATE_PER_SEC = "0"
1..5 | ForEach-Object {
    & .\bin\producer.exe
}

Write-Host "[7/7] Querying results from query-api..."
$start = "2026-01-01T00:00:00Z"
$end   = "2030-12-31T00:00:00Z"
$json  = curl.exe -s -H "X-API-Key: e2ekey" `
    "http://localhost:8080/v1/audit/events?start=$start&end=$end&limit=10"
Write-Host ""
Write-Host "--- Response ---"
$json | ConvertFrom-Json | ConvertTo-Json -Depth 6
Write-Host "--- End ---"
Write-Host ""

Write-Host "Stopping services..."
Stop-Process -Id $ingestor.Id  -Force -ErrorAction SilentlyContinue
Stop-Process -Id $queryApi.Id  -Force -ErrorAction SilentlyContinue

Write-Host "E2E complete."
