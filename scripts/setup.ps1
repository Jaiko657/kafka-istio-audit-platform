$ErrorActionPreference = "Stop"
$root = Split-Path $PSScriptRoot -Parent
Set-Location $root

Write-Host "Step 1: Installing protoc-gen-go..."
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
Write-Host "  OK"

Write-Host "Step 2: Installing protoc-gen-go-grpc..."
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
Write-Host "  OK"

Write-Host "Step 3: Generating proto stubs with buf..."
buf generate
$generated = Get-ChildItem -Path "proto\audit\v1" -Filter "*.pb.go" -ErrorAction SilentlyContinue
if ($generated) {
    Write-Host "  Generated files:"
    $generated | ForEach-Object { Write-Host "    $_" }
} else {
    Write-Error "  ERROR: No .pb.go files found in proto\audit\v1\ after buf generate"
    exit 1
}

Write-Host "Step 4: go get chi router..."
go get github.com/go-chi/chi/v5
Write-Host "  OK"

Write-Host "Step 5: go mod tidy..."
go mod tidy
Write-Host "  OK"

Write-Host "Step 6: go build ./..."
go build ./...
Write-Host "  OK"

Write-Host "Step 7: go test ./internal/model/... (no DB needed)"
go test ./internal/model/...
Write-Host "  OK"

Write-Host ""
Write-Host "Setup complete."
