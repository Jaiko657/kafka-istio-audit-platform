# Event-Driven Audit Log Platform (Go + gRPC + Kafka + Istio + Postgres + Terraform/AWS)

## 1) Purpose
Build a centralized **audit trail platform** for microservices with:
- **Internal communication:** gRPC (service-to-service) inside Kubernetes (Istio mesh)
- **External interaction:** HTTP REST API with **Swagger UI** (no custom frontend)
- **Dual ingestion modes:** 
  1) **gRPC direct ingest** (low-latency, synchronous)
  2) **Kafka async ingest** (event-driven, decoupled)
- **Storage:** **Postgres only** (structured columns + raw JSONB payload)
- **Hosting:** AWS via **Terraform**, deployed to **EKS** with **Istio**

Primary outcomes to demonstrate:
- Event-driven architecture (Kafka)
- Microservices + gRPC (internal)
- Istio service mesh fundamentals (ingress, mTLS, traffic split)
- Multi-tenant SaaS patterns (tenant isolation + optional RLS)
- Postgres partitioning + keyset pagination
- Terraform-managed AWS infrastructure

---

## 2) High-Level Architecture

### 2.1 Components
- **Producer Service(s) (Go)**  
  Simulated microservices that create audit events.
  - Can send events via **gRPC** to the ingestor
  - Can publish events to **Kafka** topic

- **Audit Ingestor Service (Go)**  
  Central ingestion pipeline with two inputs, one output.
  - **gRPC server**: accepts audit events from services
  - **Kafka consumer**: reads audit events from topic(s)
  - Validates + normalizes + deduplicates + writes to Postgres

- **Audit Query API (Go)**  
  Public-facing HTTP API with Swagger UI.
  - Queries Postgres
  - Enforces tenant boundaries
  - Supports cursor pagination and filters

- **Postgres (RDS in AWS, container locally)**  
  Single source of truth for both structured and raw events.

- **Kafka (MSK in AWS, container locally)**  
  Async ingestion path; not required for internal HTTP routing.

- **Istio (EKS)**
  - Ingress Gateway for Query API (HTTP external)
  - mTLS for internal gRPC calls
  - Optional canary traffic splitting for Query API versions

### 2.2 Dataflow
**Direct (gRPC) path:**
Producer -> gRPC -> Ingestor -> Postgres -> Query API (HTTP) -> User

**Async (Kafka) path:**
Producer -> Kafka -> Ingestor consumer -> Postgres -> Query API (HTTP) -> User

Both ingestion paths call the **same internal function**:
`ProcessEvent(EventEnvelope) -> Insert/Ignore -> Commit/Ack`

---

## 3) Tenancy Model & Security

### 3.1 Tenant identity
Every audit event **must** include a `tenant_id`.  
The Query API determines tenant identity from auth (not from user input).

### 3.2 Authentication options (MVP)
Choose **one** for MVP:
- **API Key**: `X-API-Key` maps to a `tenant_id`
- **JWT**: tenant_id in claim (optional later)

MVP default:
- Use `X-API-Key`
- Maintain mapping in env/config (or table later)

### 3.3 Tenant enforcement (strong option)
Enable Postgres **Row-Level Security (RLS)**:
- Table policy: allow rows where `tenant_id = current_setting('app.tenant_id')`
- Query API sets `SET LOCAL app.tenant_id = '<tenant>'` per request.

If RLS is enabled, Query API must:
- open DB tx
- `SET LOCAL app.tenant_id = ...`
- execute queries within that tx
- commit/rollback

---

## 4) Audit Event Contract (Canonical Envelope)

### 4.1 Required fields
Required:
- `meta.event_id` (UUID string)
- `meta.tenant_id` (string)
- `meta.service` (string)
- `meta.env` (string)
- `meta.schema` (string, e.g. "audit.v1")
- `meta.version` (number, e.g. 1)
- `meta.occurred_at` (RFC3339 timestamp)
- `action.type` (enum)
- `action.name` (string)

Recommended:
- `meta.trace_id`, `meta.correlation_id`
- `actor.id` for user-driven actions

### 4.2 Canonical JSON shape
All producers must emit the same envelope:

```json
{
  "meta": {
    "event_id": "5a49e7de-7d64-4b62-8e0c-4d0f08c2d314",
    "tenant_id": "tnt_123",
    "service": "orders",
    "env": "dev",
    "schema": "audit.v1",
    "version": 1,
    "occurred_at": "2026-02-18T10:12:03.123Z",
    "published_at": "2026-02-18T10:12:03.456Z",
    "trace_id": "trace-abc",
    "span_id": "span-xyz",
    "correlation_id": "corr-001"
  },
  "actor": {
    "type": "user",
    "id": "user_9",
    "ip": "203.0.113.10",
    "user_agent": "Mozilla/5.0"
  },
  "action": {
    "type": "CREATE",
    "name": "order.created",
    "result": "SUCCESS",
    "reason": ""
  },
  "resource": {
    "type": "order",
    "id": "ord_123",
    "parent_type": "account",
    "parent_id": "acc_77"
  },
  "context": {
    "region": "eu-west-2",
    "tags": ["pci", "admin"],
    "attributes": { "amount": 1999, "currency": "GBP" }
  },
  "data": {
    "before": {},
    "after": {}
  }
}
````

### 4.3 Enums

`action.type`:

* CREATE, UPDATE, DELETE, READ, LOGIN, LOGOUT, EXPORT, PERMISSION_CHANGE

`action.result`:

* SUCCESS, FAILURE

`actor.type`:

* user, service

---

## 5) gRPC Contract (Internal)

### 5.1 Service: AuditIngestor

File: `proto/audit_ingest.proto` (source of truth)

Design goals:

* Small, stable API
* Supports single-event ingest and optional batch
* Supports idempotency by event_id

#### Methods

* `IngestEvent(EventEnvelope) -> IngestResponse`
* (Optional) `IngestBatch(BatchRequest) -> BatchResponse`

#### Response semantics

* `status = INSERTED` if stored for first time
* `status = DUPLICATE` if already present (idempotent)
* `status = REJECTED` if validation failed (and optionally DLQ’d)
* `status = ERROR` for transient server errors

#### Suggested proto (spec-level)

```proto
syntax = "proto3";

package audit.v1;

option go_package = "github.com/<org>/<repo>/proto/audit/v1;auditv1";

service AuditIngestor {
  rpc IngestEvent (EventEnvelope) returns (IngestResponse);
  rpc IngestBatch (BatchRequest) returns (BatchResponse);
}

message EventEnvelope {
  Meta meta = 1;
  Actor actor = 2;
  Action action = 3;
  Resource resource = 4;
  Context context = 5;
  Data data = 6;
}

message Meta {
  string event_id = 1;       // UUID
  string tenant_id = 2;
  string service = 3;
  string env = 4;
  string schema = 5;         // "audit.v1"
  int32 version = 6;         // 1
  string occurred_at = 7;    // RFC3339
  string published_at = 8;   // RFC3339 optional
  string trace_id = 9;
  string span_id = 10;
  string correlation_id = 11;
}

message Actor {
  string type = 1;       // user|service
  string id = 2;
  string ip = 3;
  string user_agent = 4;
}

message Action {
  string type = 1;       // CREATE|UPDATE|...
  string name = 2;       // "order.created"
  string result = 3;     // SUCCESS|FAILURE
  string reason = 4;
}

message Resource {
  string type = 1;
  string id = 2;
  string parent_type = 3;
  string parent_id = 4;
}

message Context {
  string region = 1;
  repeated string tags = 2;
  map<string,string> attributes = 3; // keep simple; can evolve to Struct
}

message Data {
  string before_json = 1; // optional JSON string
  string after_json = 2;  // optional JSON string
}

message IngestResponse {
  string event_id = 1;
  IngestStatus status = 2;
  string message = 3;
}

enum IngestStatus {
  INGEST_STATUS_UNSPECIFIED = 0;
  INSERTED = 1;
  DUPLICATE = 2;
  REJECTED = 3;
  ERROR = 4;
}

message BatchRequest {
  repeated EventEnvelope events = 1;
}

message BatchResponse {
  int32 inserted = 1;
  int32 duplicates = 2;
  int32 rejected = 3;
}
```

Notes:

* Keep `Context.attributes` as string->string for simplicity (can upgrade to google.protobuf.Struct later).
* `Data.before_json/after_json` can be strings to avoid complex nested schemas; full raw JSON is stored in Postgres `payload`.

---

## 6) Kafka Contract (Async Ingestion)

### 6.1 Topic

* Primary topic: `audit.events.v1`
* DLQ topic: `audit.events.dlq.v1`

### 6.2 Message format

* Value: JSON encoding of **the canonical envelope** (section 4)
* Key: `tenant_id` (recommended)
  Ensures per-tenant ordering within a partition.

### 6.3 Consumer behavior

* Consumer group: `audit-ingestor-v1`
* At-least-once processing
* Commit offsets **only after** successful DB write (or safe dedupe)

### 6.4 DLQ rules

Send to DLQ when:

* Missing required fields
* JSON cannot parse
* Schema/version unsupported

DLQ payload should include:

* original message
* error reason
* timestamp
* source (kafka topic/partition/offset)

---

## 7) Postgres Schema (Single Source of Truth)

### 7.1 Table: audit_events (partitioned)

Key requirements:

* Fast queries by tenant + time range
* Dedupe idempotently
* Store full event payload

#### Columns (minimum)

* `tenant_id TEXT NOT NULL`
* `event_id UUID NOT NULL`
* `occurred_at TIMESTAMPTZ NOT NULL`
* `published_at TIMESTAMPTZ NULL`
* `ingested_at TIMESTAMPTZ NOT NULL DEFAULT now()`

Structured query fields:

* `service TEXT NOT NULL`
* `env TEXT NOT NULL`
* `schema TEXT NOT NULL`
* `version INT NOT NULL`
* `action_type TEXT NOT NULL`
* `action_name TEXT NOT NULL`
* `result TEXT NOT NULL`
* `reason TEXT NULL`

Optional structured fields:

* `actor_type TEXT NULL`
* `actor_id TEXT NULL`
* `actor_ip INET NULL`
* `user_agent TEXT NULL`
* `resource_type TEXT NULL`
* `resource_id TEXT NULL`
* `parent_resource_type TEXT NULL`
* `parent_resource_id TEXT NULL`
* `trace_id TEXT NULL`
* `correlation_id TEXT NULL`

Raw:

* `payload JSONB NOT NULL`

#### Constraints

* `UNIQUE (tenant_id, event_id)`  (idempotency)
* Check constraints optional (action_type, result enums)

#### Partitioning

* Partition by RANGE on `occurred_at`
* Monthly partitions: `audit_events_YYYY_MM`

### 7.2 Indexes (minimum set)

* `(tenant_id, occurred_at DESC, event_id DESC)`  — primary query path & pagination
* `(tenant_id, resource_type, resource_id, occurred_at DESC)` — resource drilldown
* `(tenant_id, actor_type, actor_id, occurred_at DESC)` — actor drilldown
* Optional: `(tenant_id, action_name, occurred_at DESC)`

### 7.3 Suggested migration (spec-level)

Implement in `deploy/migrations/001_init.sql`:

* create parent table
* create partitions (at least current month + next month)
* create indexes
* enable RLS (optional)
* create RLS policy (optional)

### 7.4 RLS (optional but recommended)

If enabled:

* `ALTER TABLE audit_events ENABLE ROW LEVEL SECURITY;`
* Policy:

  * `USING (tenant_id = current_setting('app.tenant_id', true))`

---

## 8) Ingestor Service (Go) - Detailed Behavior

### 8.1 Inputs

* gRPC: `AuditIngestor.IngestEvent`
* Kafka consumer: reads `audit.events.v1`

### 8.2 Core pipeline: ProcessEvent

Steps:

1. Validate required fields
2. Parse timestamps
3. Normalize/derive:

   * if `published_at` missing, set to now
   * ensure `schema/version` supported
4. Insert into Postgres:

   * `INSERT ... ON CONFLICT (tenant_id,event_id) DO NOTHING`
5. Return status:

   * INSERTED if rows affected = 1
   * DUPLICATE if rows affected = 0

### 8.3 Error handling

* Validation error:

  * gRPC: return REJECTED with message
  * Kafka: publish to DLQ then commit offset
* DB transient error:

  * retry with backoff
  * Kafka: do not commit offset until success (or after max retries publish to DLQ and commit)
  * gRPC: return ERROR

### 8.4 Metrics (minimum)

Expose Prometheus metrics at `/metrics`:

* `ingestor_events_received_total{source="grpc|kafka"}`
* `ingestor_events_inserted_total`
* `ingestor_events_duplicate_total`
* `ingestor_events_rejected_total`
* `ingestor_events_failed_total`
* `ingestor_db_write_latency_ms` (histogram)

---

## 9) Query API Service (Go HTTP + Swagger) - Detailed Behavior

### 9.1 External exposure

* Exposed via Istio Ingress Gateway
* Swagger UI available (e.g., `/swagger/`)

### 9.2 Required headers

* `X-API-Key: <key>` (MVP)
  Maps to tenant_id. Tenant_id must not be accepted as a query param for authorization.

### 9.3 Endpoints

#### GET /v1/audit/events

Query params:

* `start` (RFC3339, required)
* `end` (RFC3339, required)
* Optional filters:

  * `service`
  * `action_name`
  * `action_type`
  * `result`
  * `actor_id`
  * `actor_type`
  * `resource_type`
  * `resource_id`
* Pagination:

  * `limit` (default 50, max 200)
  * `cursor` (opaque token)

Response:

```json
{
  "items": [
    {
      "tenant_id": "tnt_123",
      "event_id": "5a49e7de-7d64-4b62-8e0c-4d0f08c2d314",
      "occurred_at": "2026-02-18T10:12:03.123Z",
      "service": "orders",
      "action_name": "order.created",
      "action_type": "CREATE",
      "result": "SUCCESS",
      "actor_id": "user_9",
      "resource_type": "order",
      "resource_id": "ord_123",
      "payload": { }
    }
  ],
  "next_cursor": "..."
}
```

Pagination method:

* Keyset pagination using `(occurred_at, event_id)` descending
* Cursor encodes last seen `occurred_at` and `event_id`

#### GET /v1/audit/events/{event_id}

Returns:

* structured fields + payload
* 404 if not found (within tenant)

### 9.4 DB query rules

* Always scope by tenant_id (via RLS or explicit WHERE)
* Always bound by time range for list endpoint
* Use indexed filters where possible

---

## 10) Istio Requirements (Minimal but Real)

### 10.1 Must-have Istio features

1. **Istio Ingress Gateway** to expose Query API (HTTP)
2. **mTLS STRICT** within the namespace for internal service communication (gRPC)
3. **Observability** via Kiali/Prometheus/Grafana (optional but recommended)
4. **Traffic split** (optional but impressive) for Query API v1/v2

### 10.2 Istio objects (expected)

* `Gateway` for inbound HTTP
* `VirtualService` mapping host/path -> query-api service
* `PeerAuthentication` set to STRICT in namespace
* (Optional) `DestinationRule` for subsets (v1/v2)
* (Optional) `VirtualService` weighted routing between subsets

---

## 11) Deployment Targets

### 11.1 Local (Docker Compose)

* Kafka (and Zookeeper/KRaft)
* Postgres
* ingestor
* query-api
* producer

### 11.2 AWS (Terraform)

* VPC (public/private subnets, NAT)
* EKS cluster + node groups
* RDS Postgres
* MSK Kafka (optional but recommended for event-driven demo)
* IAM (IRSA for pods)
* Helm releases:

  * Istio
  * Observability (optional)
  * App charts for producer/ingestor/query-api

---

## 12) Service Configuration (Environment Variables)

### 12.1 Common

* `ENV` (dev/stage/prod)
* `LOG_LEVEL` (debug/info/warn/error)

### 12.2 Postgres

* `DB_HOST`
* `DB_PORT`
* `DB_NAME`
* `DB_USER`
* `DB_PASSWORD`
* `DB_SSLMODE` (disable/require)

### 12.3 Kafka (if enabled)

* `KAFKA_BROKERS` (comma-separated)
* `KAFKA_TOPIC_AUDIT` = `audit.events.v1`
* `KAFKA_TOPIC_DLQ` = `audit.events.dlq.v1`
* `KAFKA_CONSUMER_GROUP` = `audit-ingestor-v1`

### 12.4 gRPC

* `INGESTOR_GRPC_ADDR` (e.g., `:9090`)

### 12.5 Query API

* `HTTP_ADDR` (e.g., `:8080`)
* `API_KEY_MAP` (MVP simple: `key1=tnt_123,key2=tnt_999`)

  * Or `TENANT_KEYS_FILE=/etc/config/tenant_keys.json`

---

## 13) Data Validation Rules

Reject if:

* missing required fields
* timestamps not parseable
* schema/version unsupported

Normalize:

* if `published_at` missing -> set to now
* trim overly large strings (optional)
* enforce payload size limits (optional):

  * max payload JSON size: e.g. 256KB

---

## 14) Operational Concerns

### 14.1 Idempotency guarantee

* Primary dedupe is Postgres: `UNIQUE (tenant_id, event_id)`
* Ingestor must treat duplicate as success (INSERTED vs DUPLICATE status)

### 14.2 At-least-once ingestion

* Kafka consumer processes at-least-once; dedupe makes it safe.
* gRPC clients may retry; dedupe makes it safe.

### 14.3 Retention

* Partition-based retention:

  * drop old partitions after N months
* Optional: separate archived table not required (Postgres only constraint)

---

## 15) Minimal Acceptance Criteria (MVP Definition of Done)

### Ingestion

* Producer can send an event via gRPC and it appears in Postgres
* Producer can publish the same event via Kafka and it appears in Postgres
* Sending the same `event_id` twice does not create duplicates (dedupe proven)

### Query

* Query API lists events in time range for tenant
* Query API fetches by event_id
* Swagger UI is accessible and accurate

### Istio

* Query API exposed via Istio Ingress
* Namespace uses STRICT mTLS for internal traffic (gRPC)
* (Optional) traffic split demo for query-api v1/v2

### Terraform/AWS

* Terraform can provision infra (EKS + RDS + optional MSK)
* App deploys to EKS and works end-to-end

---

## 16) Repo Layout (Expected)

```
/docs/spec.md
/proto/audit_ingest.proto
/services
  /producer
  /ingestor
  /query-api
/deploy
  /docker-compose.yml
  /migrations
    001_init.sql
  /k8s
    /istio
    /services
  /terraform
/scripts
  send_event_grpc.go
  publish_event_kafka.go
```

---

## 17) Implementation Notes (Non-binding choices)

Recommended Go libs:

* gRPC: `google.golang.org/grpc`
* Kafka: `segmentio/kafka-go` or `confluent-kafka-go`
* HTTP: `chi` or `gin`
* Swagger: `swaggo/swag` (Go annotations) OR serve static OpenAPI yaml
* Postgres: `pgx` (recommended)

---

## 18) Versioning

* Event schema: `meta.schema = "audit.v1"`, `meta.version = 1`
* Kafka topic: `audit.events.v1`
* HTTP API: `/v1/...`
* gRPC package: `audit.v1`

Backward compatibility:

* Ingestor must accept v1
* v2 can be added later with new schema/topic
