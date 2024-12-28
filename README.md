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

## Run (placeholder)

After setup, services can be started with:

- `make run-ingestor` — Audit Ingestor (gRPC + Kafka consumer)
- `make run-query` — Query API (HTTP + Swagger)
- `make run-producer` — Producer service (gRPC/Kafka)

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
