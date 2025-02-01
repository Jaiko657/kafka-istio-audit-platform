param(
    [switch]$SkipBuild,
    [switch]$Teardown
)

$ErrorActionPreference = "Stop"
$root = Split-Path $PSScriptRoot -Parent

if ($Teardown) {
    Write-Host "=== Tearing down ===" -ForegroundColor Yellow
    kubectl delete namespace audit --ignore-not-found
    exit 0
}

if (-not $SkipBuild) {
    Write-Host "=== Building images ===" -ForegroundColor Cyan
    docker build -f "$root\services\ingestor\Dockerfile"  -t auditlogvisibility/ingestor:local  $root
    docker build -f "$root\services\query-api\Dockerfile" -t auditlogvisibility/query-api:local  $root
    docker build -f "$root\services\producer\Dockerfile"  -t auditlogvisibility/producer:local   $root
    Write-Host "Images built." -ForegroundColor Green
}

Write-Host "=== Ensuring docker-compose infra is running ===" -ForegroundColor Cyan
docker compose -f "$root\deploy\docker-compose.yml" up -d postgres zookeeper kafka
Start-Sleep -Seconds 10

Write-Host "=== Creating Kafka topics ===" -ForegroundColor Cyan
& "$root\scripts\create_topics.ps1"

Write-Host "=== Applying K8s manifests ===" -ForegroundColor Cyan
kubectl apply -f "$root\deploy\k8s\namespace.yaml"
kubectl apply -f "$root\deploy\k8s\local\configmap.yaml"
kubectl apply -f "$root\deploy\k8s\local\secret.yaml"

Write-Host "=== Running migration job ===" -ForegroundColor Cyan
kubectl delete job db-migrate -n audit --ignore-not-found
kubectl apply -f "$root\deploy\k8s\local\migration-job.yaml"
Write-Host "Waiting for migration to complete..."
kubectl wait --for=condition=complete job/db-migrate -n audit --timeout=60s

Write-Host "=== Deploying services ===" -ForegroundColor Cyan
kubectl apply -f "$root\deploy\k8s\services\ingestor.yaml"
kubectl apply -f "$root\deploy\k8s\services\query-api.yaml"
kubectl apply -f "$root\deploy\k8s\services\producer.yaml"

Write-Host "=== Waiting for pods to be ready ===" -ForegroundColor Cyan
kubectl rollout status deployment/ingestor  -n audit --timeout=120s
kubectl rollout status deployment/query-api -n audit --timeout=120s

Write-Host ""
Write-Host "=== Done! ===" -ForegroundColor Green
Write-Host ""
Write-Host "Port-forward query-api:"
Write-Host "  kubectl port-forward svc/query-api 8080:8080 -n audit"
Write-Host ""
Write-Host "Then query:"
Write-Host "  curl.exe -H 'X-API-Key: mykey' 'http://localhost:8080/v1/audit/events?start=2026-01-01T00:00:00Z&end=2026-12-31T00:00:00Z'"
Write-Host ""
Write-Host "Check pod logs:"
Write-Host "  kubectl logs -l app=ingestor  -n audit -f"
Write-Host "  kubectl logs -l app=query-api -n audit -f"
Write-Host "  kubectl logs -l app=producer  -n audit -f"
