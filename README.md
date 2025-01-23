# Event-Driven Audit Log Platform

Centralized audit trail platform for microservices with gRPC and Kafka ingestion, Postgres storage, and HTTP Query API. See [docs/spec.md](docs/spec.md) for full specification.

## Prerequisites

Install the following before building or running:

| Tool | Purpose | Install |
|------|---------|---------|
| **Go 1.21+** | All services are Go | [go.dev/download](https://go.dev/dl/) |
| **Docker Desktop** | Postgres, Kafka via docker-compose | [docker.com/products/docker-desktop](https://www.docker.com/products/docker-desktop/) |
| **protoc** or **buf** | gRPC code generation | protoc: [protocolbuffers/protobuf](https://github.com/protocolbuffers/protobuf/releases) ; buf: `go install github.com/bufbuild/buf/cmd/buf@latest` |

Verify installation:

```powershell
go version
docker --version
protoc --version   # or: buf --version
```

## Generate gRPC Stubs

With **buf** (recommended):

```bash
buf generate
```

With **protoc** (requires protoc-gen-go and protoc-gen-go-grpc plugins):

```bash
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
protoc -I proto --go_out=. --go-grpc_out=. proto/audit_ingest.proto
```

## Build and Test

```bash
make fmt
make test
make build
```

## Local End-to-End (gRPC path)

Runs the full pipeline in one command — boots Postgres, applies migration, starts ingestor + query-api, fires 5 events via the producer, then prints the query results.

Windows:

```powershell
.\scripts\e2e_local_grpc.ps1
```

Linux / macOS:

```bash
bash scripts/e2e_local_grpc.sh
```

## Run Services Individually

```powershell
go run ./services/ingestor/...
go run ./services/query-api/...
$env:RATE_PER_SEC = "5"; go run ./services/producer/...
```

Key env vars:

| Service | Var | Default |
|---|---|---|
| all | `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, `DB_PASSWORD` | localhost / 5432 / audit / postgres / postgres |
| ingestor | `INGESTOR_GRPC_ADDR` | `:9090` |
| query-api | `HTTP_ADDR`, `API_KEY_MAP` | `:8080`, `devkey=tnt_dev` |
| producer | `INGESTOR_GRPC_ADDR`, `TENANT_ID`, `SERVICE_NAME`, `RATE_PER_SEC` | localhost:9090 / tnt_dev / producer / 0 (single-shot) |

## Dedupe Demo

Proves idempotency by sending the same event via both gRPC and Kafka, then confirming exactly one row exists in Postgres.

Requires ingestor running with `KAFKA_BROKERS` set (so the Kafka consumer is active):

```powershell
$env:CGO_LDFLAGS   = "-lssp"
$env:KAFKA_BROKERS = "localhost:9092"
$env:DB_HOST       = "localhost"
$env:DB_PASSWORD   = "postgres"
go run ./services/ingestor/...
```

Then in a second terminal:

```powershell
$env:CGO_LDFLAGS   = "-lssp"
$env:KAFKA_BROKERS = "localhost:9092"
$env:DB_HOST       = "localhost"
$env:DB_PASSWORD   = "postgres"
go run ./scripts/dedupe_demo.go
```

Expected output:

```
[1] Sending via gRPC (expect INSERTED)...   → status=INSERTED
[2] Sending same event via gRPC again ...   → status=DUPLICATE
[3] Publishing same event via Kafka ...     → published
[4] Waiting 5s for Kafka consumer ...
[5] Querying Postgres ...                   → row count = 1
✓ PASS: exactly 1 row — idempotency confirmed across gRPC and Kafka
```

## Local Infrastructure

```bash
docker compose -f deploy/docker-compose.yml up -d
./scripts/create_topics.sh
```

On Windows:

```powershell
docker compose -f deploy/docker-compose.yml up -d
.\scripts\create_topics.ps1
```
