# Commit Plan (chi + confluent-kafka-go)

This plan produces a clean, reviewable history showing steady progress from scaffolding → local E2E → Kafka dual ingest → Istio → Terraform/AWS.

## Global Cursor Instruction (paste once at the start of each milestone)
> Follow `/docs/spec.md` exactly. Use **chi** for HTTP and **confluent-kafka-go** for Kafka. Make changes only for the current milestone. Keep commits small and buildable. List files you will change before editing. Provide local verification commands at the end. Do not begin the next milestone.

---

## Commit 1 — Scaffold repo + Go module + Makefile
**Goal:** Repository structure exists and builds (no business logic yet).

**Cursor prompt**
> Create the repo skeleton exactly as in `/docs/spec.md` section 16. Initialize a Go module at repo root. Add a root Makefile with targets: fmt, test, build, run-query, run-ingestor, run-producer. Add minimal README with local prerequisites and placeholder run steps. Do not implement services yet.

**Files**
- `go.mod`
- `Makefile`
- `README.md`
- folders per spec

**Commit message**
- `chore: scaffold repo structure, go module, and Makefile`

**Verify**
- `go test ./...` (should pass even if no packages yet)
- `make build` (should succeed or no-op safely)

---

## Commit 2 — Add proto contract (audit_ingest.proto)
**Goal:** gRPC contract is defined and stable.

**Cursor prompt**
> Add `proto/audit_ingest.proto` matching `/docs/spec.md` section 5. Add `buf.gen.yaml` or protoc generation instructions in README. Do not implement server/client yet.

**Files**
- `proto/audit_ingest.proto`
- (optional) `buf.yaml`, `buf.gen.yaml`
- `README.md`

**Commit message**
- `feat(proto): define audit ingestor gRPC contract`

**Verify**
- `protoc` (or `buf generate`) runs successfully (document commands)

---

## Commit 3 — Generate Go stubs + internal proto package wiring
**Goal:** Go stubs compile and are importable.

**Cursor prompt**
> Generate Go gRPC stubs for the proto into a stable package path. Add a small `internal/proto` readme or notes if needed. Ensure `go test ./...` passes. No server yet.

**Files**
- generated `.pb.go` files under chosen path
- `README.md` update (if needed)

**Commit message**
- `chore(proto): generate Go stubs for gRPC`

**Verify**
- `go test ./...`

---

## Commit 4 — Postgres migration: audit_events table + partitioning + indexes
**Goal:** Database schema exists (Postgres-only).

**Cursor prompt**
> Create `deploy/migrations/001_init.sql` implementing `/docs/spec.md` section 7: partitioned `audit_events`, unique(tenant_id,event_id), indexes, and (optional) RLS policy scaffolding behind commented lines. Add a migrations README explaining how to apply locally.

**Files**
- `deploy/migrations/001_init.sql`
- `deploy/migrations/README.md`

**Commit message**
- `feat(db): add audit_events schema with partitioning and indexes`

**Verify**
- Apply to local Postgres (later docker-compose), ensure no SQL errors.

---

## Commit 5 — Local docker-compose for Postgres + Kafka
**Goal:** Local infra boots.

**Cursor prompt**
> Add `deploy/docker-compose.yml` including Postgres and Kafka suitable for confluent-kafka-go clients. Include Kafka UI optional (do not add app containers yet). Add scripts to create topics `audit.events.v1` and `audit.events.dlq.v1`. Update README with bring-up commands.

**Files**
- `deploy/docker-compose.yml`
- `scripts/create_topics.sh` (or `scripts/create_topics.go`)
- `README.md`

**Commit message**
- `chore(local): add docker-compose for postgres and kafka`

**Verify**
- `docker compose -f deploy/docker-compose.yml up -d`
- Topic creation script runs successfully

---

## Commit 6 — Shared model: Event envelope structs + validation
**Goal:** Canonical event type + validator used everywhere.

**Cursor prompt**
> Create `internal/model` with Go structs matching `/docs/spec.md` section 4. Add validation for required fields, timestamp parsing helpers, and JSON marshal/unmarshal tests. Keep the model aligned with spec and do not add extra fields.

**Files**
- `internal/model/*.go`
- `internal/model/*_test.go`

**Commit message**
- `feat(model): add event envelope types and validation`

**Verify**
- `go test ./...`

---

## Commit 7 — Shared DB package: pgx pool + migrations helper
**Goal:** Standard DB connection utilities.

**Cursor prompt**
> Add `internal/db` using pgxpool. Provide `NewPoolFromEnv()` and a small helper to run migrations locally (optional). Do not implement services yet.

**Files**
- `internal/db/*.go`

**Commit message**
- `chore(db): add pgx connection helpers`

**Verify**
- `go test ./...`

---

## Commit 8 — Ingestor core: ProcessEvent + idempotent insert
**Goal:** Core ingestion pipeline exists without transport concerns.

**Cursor prompt**
> Implement `services/ingestor` core: `ProcessEvent(ctx, envelope)` validates and inserts into Postgres with ON CONFLICT (tenant_id,event_id) DO NOTHING. Return statuses INSERTED/DUPLICATE/REJECTED. Add tests that connect to Postgres via env vars and verify dedupe.

**Files**
- `services/ingestor/*.go`
- `services/ingestor/*_test.go`

**Commit message**
- `feat(ingestor): add core ProcessEvent with idempotent inserts`

**Verify**
- With Postgres running: `go test ./...`

---

## Commit 9 — Ingestor gRPC server (internal ingest path)
**Goal:** Producers can ingest via gRPC.

**Cursor prompt**
> Add a gRPC server in `services/ingestor` implementing IngestEvent using generated stubs. It must call ProcessEvent and return INSERTED/DUPLICATE/REJECTED. Add a `/scripts/send_event_grpc.go` client that sends one event. Add a simple health endpoint (gRPC health or HTTP /healthz).

**Files**
- `services/ingestor/*.go`
- `scripts/send_event_grpc.go`

**Commit message**
- `feat(ingestor): expose ProcessEvent via gRPC`

**Verify**
- Run ingestor, run script, confirm row inserted.

---

## Commit 10 — Query API baseline (chi + Swagger skeleton)
**Goal:** HTTP service boots, Swagger wiring exists.

**Cursor prompt**
> Implement `services/query-api` using **chi**. Add routing, middleware skeleton (request logging, auth placeholder), and Swagger UI scaffolding (choose a Go swagger approach and keep consistent). Do not implement DB queries yet—return stub responses but compile cleanly.

**Files**
- `services/query-api/*.go`

**Commit message**
- `feat(query-api): add chi server skeleton and Swagger scaffolding`

**Verify**
- `go test ./...`
- Run server and load swagger endpoint (even if empty)

---

## Commit 11 — Query API: real endpoints + keyset pagination + API key auth
**Goal:** Query endpoints work against Postgres.

**Cursor prompt**
> Implement `/v1/audit/events` and `/v1/audit/events/{event_id}` in query-api. Use API key auth from env mapping (X-API-Key -> tenant_id). Implement keyset pagination with cursor (occurred_at + event_id). Apply tenant scoping in SQL. Update Swagger docs accordingly.

**Files**
- `services/query-api/*.go`

**Commit message**
- `feat(query-api): implement audit query endpoints with pagination and auth`

**Verify**
- Insert sample rows then `curl` endpoints; swagger reflects params.

---

## Commit 12 — Producer (gRPC mode): generate and send events
**Goal:** End-to-end via gRPC.

**Cursor prompt**
> Implement `services/producer` that generates valid events and sends them to ingestor via gRPC. Support env vars: INGESTOR_GRPC_ADDR, TENANT_ID, SERVICE_NAME, RATE_PER_SEC, MODE=grpc. Add a single-shot mode and loop mode.

**Files**
- `services/producer/*.go`

**Commit message**
- `feat(producer): add gRPC event producer`

**Verify**
- Run producer, query API returns events.

---

## Commit 13 — E2E local script (gRPC path)
**Goal:** One script demonstrates the pipeline.

**Cursor prompt**
> Add `scripts/e2e_local_grpc.sh` that starts docker-compose, applies migration, runs ingestor + query-api, runs producer for a short burst, then queries `/v1/audit/events` and prints results.

**Files**
- `scripts/e2e_local_grpc.sh`
- README update (short)

**Commit message**
- `chore(e2e): add local end-to-end script for gRPC ingestion`

**Verify**
- Run script end-to-end successfully

---

## Commit 14 — Ingestor Kafka consumer path (confluent-kafka-go)
**Goal:** Dual ingestion is live.

**Cursor prompt**
> Add Kafka consumer support in ingestor using **confluent-kafka-go**. Read topic `audit.events.v1` JSON messages, decode to EventEnvelope, call ProcessEvent. Commit offsets only after ProcessEvent returns INSERTED/DUPLICATE. Invalid messages go to DLQ topic `audit.events.dlq.v1` with error details.

**Files**
- `services/ingestor/*.go`
- `scripts/publish_event_kafka.go` (sample publisher)

**Commit message**
- `feat(ingestor): add confluent-kafka consumer ingestion with DLQ`

**Verify**
- Publish message to Kafka, confirm it lands in Postgres

---

## Commit 15 — Producer Kafka mode (+ mode=both)
**Goal:** Producers can use Kafka too.

**Cursor prompt**
> Extend producer to support MODE=kafka and MODE=both using **confluent-kafka-go**. Kafka messages must match canonical JSON envelope and set key=tenant_id. Add env vars for KAFKA_BROKERS and KAFKA_TOPIC_AUDIT.

**Files**
- `services/producer/*.go`

**Commit message**
- `feat(producer): add kafka publish mode using confluent client`

**Verify**
- Run producer in kafka mode, query API shows events

---

## Commit 16 — Dedupe demo (same event via gRPC and Kafka)
**Goal:** Prove idempotency with dual ingestion.

**Cursor prompt**
> Add `scripts/dedupe_demo.sh` (or Go) that sends the same event_id via gRPC and Kafka, then queries Postgres to confirm only one row exists. Document in README.

**Files**
- `scripts/dedupe_demo.sh`
- `README.md`

**Commit message**
- `test: demonstrate dedupe across grpc and kafka ingestion`

**Verify**
- Demo script prints “1 row” result

---

## Commit 17 — Observability: metrics endpoints
**Goal:** Basic metrics exist for ingestor + query-api.

**Cursor prompt**
> Add Prometheus metrics endpoints to ingestor and query-api (e.g., `/metrics`). Track totals for received/inserted/duplicate/rejected and query latencies. Keep it simple; no dashboards yet.

**Files**
- `services/ingestor/*.go`
- `services/query-api/*.go`

**Commit message**
- `feat(obs): add prometheus metrics to ingestor and query-api`

**Verify**
- `curl localhost:<port>/metrics`

---

# Kubernetes + Istio Phase

## Commit 18 — K8s manifests for services (no Istio resources yet)
**Goal:** Deploy app to a cluster.

**Cursor prompt**
> Add Kubernetes manifests under `deploy/k8s/services` for ingestor, query-api, producer. Use Deployments + Services + ConfigMaps/Secrets placeholders. Keep images/ports/env vars aligned with spec. No Istio objects yet.

**Commit message**
- `chore(k8s): add base manifests for services`

---

## Commit 19 — Istio minimal: Gateway + VirtualService + STRICT mTLS
**Goal:** Real Istio usage.

**Cursor prompt**
> Add Istio configs under `deploy/k8s/istio`: Gateway and VirtualService to expose query-api over HTTP, PeerAuthentication STRICT for namespace, and DestinationRule stubs for subsets. Add docs on applying.

**Commit message**
- `feat(istio): expose query-api via gateway and enable strict mTLS`

---

## Commit 20 — Istio traffic split (query-api v1/v2 canary)
**Goal:** Canary demo.

**Cursor prompt**
> Add a second deployment of query-api labeled v2 and update DestinationRule + VirtualService to split traffic (e.g., 90/10). Provide a header-based routing option (e.g., x-canary: true -> v2) for deterministic testing.

**Commit message**
- `feat(istio): add canary traffic splitting for query-api`

---

# Terraform/AWS Phase

## Commit 21 — Terraform base: providers + VPC + EKS
**Goal:** Provision an EKS cluster.

**Cursor prompt**
> Under `deploy/terraform`, create Terraform for AWS providers, VPC (public/private), EKS, nodegroups. Keep variables and outputs clean. Do not add RDS/MSK yet.

**Commit message**
- `feat(terraform): provision VPC and EKS cluster`

---

## Commit 22 — Terraform: RDS Postgres
**Goal:** Managed Postgres.

**Cursor prompt**
> Add Terraform for RDS Postgres (subnet group, security groups, parameter group if needed). Output endpoint/port/db name. Document how apps get credentials (Secrets Manager or Kubernetes Secret placeholder).

**Commit message**
- `feat(terraform): add RDS Postgres`

---

## Commit 23 — Terraform: MSK Kafka (optional but recommended)
**Goal:** Managed Kafka for AWS demo.

**Cursor prompt**
> Add Terraform for MSK cluster, security groups, and outputs for bootstrap brokers. Keep it optional via a variable flag.

**Commit message**
- `feat(terraform): add optional MSK Kafka cluster`

---

## Commit 24 — Terraform: Helm installs (Istio + apps)
**Goal:** One command deploys everything.

**Cursor prompt**
> Add Terraform helm_release resources to install Istio (base, istiod, ingressgateway) and deploy app Helm charts. Create minimal Helm charts in `deploy/helm` for ingestor/query-api/producer. Wire in values for RDS/MSK endpoints.

**Commit message**
- `feat(terraform): deploy istio and services via helm`

---

## Commit 25 — AWS end-to-end docs + runbook
**Goal:** Portfolio-ready.

**Cursor prompt**
> Add `docs/runbook.md` with: local dev, deploying to AWS, verifying endpoints, canary test, dedupe test, and troubleshooting. Keep concise and aligned with the repo scripts.

**Commit message**
- `docs: add runbook for local and aws deployments`