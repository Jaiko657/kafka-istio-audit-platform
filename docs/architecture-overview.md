# Architecture overview

High-level view of services, connection points, auth, and how HTTP vs gRPC are used. See [spec.md](spec.md) for contracts and [README.md](../README.md) for runbooks.

---

## 1. Component diagram

```
                    ┌─────────────────────────────────────────────────────────────────┐
                    │                        Kubernetes / Docker                        │
                    │  ┌─────────────────────────────────────────────────────────────┐ │
                    │  │                    Istio mesh (mTLS)                          │ │
                    │  │                                                               │ │
                    │  │   ┌──────────────┐     HTTP      ┌─────────────┐              │ │
                    │  │   │   Ingress    │──────────────▶│ Query API   │ :8080        │ │
                    │  │   │   Gateway    │               │   (v1/v2)   │              │ │
                    │  │   │   :80        │               └──────┬──────┘              │ │
                    │  │   └──────┬───────┘                      │                      │ │
                    │  │          │ HTTP                         │ gRPC :9092           │ │
                    │  │          │ /v1/summary                  │ (GetSummary)         │ │
                    │  │          ▼                              │                      │ │
                    │  │   ┌──────────────┐     gRPC             │                      │ │
                    │  │   │   Audit      │─────────────────────┘                      │ │
                    │  │   │   Summary    │                                            │ │
                    │  │   └──────────────┘                                            │ │
                    │  │          │                                                    │ │
                    │  │          │ gRPC (mTLS)                                        │ │
                    │  │          ▼                                                    │ │
                    │  │   ┌──────────────┐     gRPC      ┌─────────────┐               │ │
                    │  │   │  Producer    │──────────────▶│  Ingestor   │ :9090        │ │
                    │  │   └──────────────┘               └──────┬──────┘               │ │
                    │  │          │ Kafka                       │                      │ │
                    │  │          └────────────────────────────┼──────────────────────┼─┼──▶ Kafka
                    │  │                                        │ SQL                  │ │
                    │  └────────────────────────────────────────┼──────────────────────┼─┘
                    │                                             ▼                    │
                    └────────────────────────────────────────────┼────────────────────┘
                                                                  ▼
                                                    ┌─────────────────────┐
                                                    │      Postgres       │
                                                    │  audit_events       │
                                                    │  (partitioned)      │
                                                    └─────────────────────┘
```

---

## 2. Service overview

| Service       | Role | Ports | Auth | Calls / Called by |
|---------------|------|-------|------|-------------------|
| **Producer**  | Generates audit events. Runs in namespace `audit` with Istio sidecar injection (inside the mesh). | — | None (trusted in mesh). | Calls Ingestor (gRPC), optionally Kafka. |
| **Ingestor**  | Single ingestion pipeline: gRPC server + Kafka consumer → validate, dedupe, write Postgres. | gRPC :9090, HTTP :9091 (health/metrics) | None on gRPC (mesh mTLS). | Called by Producer (gRPC). Reads Kafka. Writes Postgres. |
| **Query API** | Read API for audit events. | HTTP :8080 (external), gRPC :9092 (inter-service) | HTTP: `X-API-Key` → tenant. gRPC: `tenant_id` in request (caller trusted in mesh). | Called by clients (HTTP via Gateway), Audit Summary (gRPC). Reads Postgres. |
| **Audit Summary** | Aggregates event counts (by service, total) for a tenant. | HTTP :8082 | None on its HTTP (backend service; tenant from config). | Called by clients (HTTP via Gateway). Calls Query API (gRPC). |
| **Postgres**  | Single source of truth. Partitioned `audit_events`, optional RLS. | 5432 | DB user/password. RLS enforces tenant. | Written by Ingestor. Read by Query API. Archive job drops old partitions. |

---

## 3. Query API: HTTP vs gRPC (v1 and v2)

**Current behaviour**

- **gRPC-native with HTTP adapter:**
  - **Shared service layer** (`services/query-api/query_service.go`): `ListEvents`, `GetEvent` (and gRPC `GetSummary` uses the same pool and `withTenantCtx`). One place for tenant scoping, RLS, and cursor logic.
  - **gRPC (port 9092):** `AuditQuery.ListEvents`, `AuditQuery.GetEvent`, `AuditQuery.GetSummary`. Tenant in request; used by Audit Summary and any in-mesh callers.
  - **HTTP (port 8080):** `GET /v1/audit/events`, `GET /v1/audit/events/{id}`. Auth via `X-API-Key` → tenant in context. Handlers call the same service layer and return JSON.

- **v1 and v2:** Same binary (query-api); v2 is a separate deployment (canary) with the same HTTP + gRPC. Traffic split (90/10 or `x-canary: true`) is at the Istio VirtualService.

---

## 4. Auth and tenant handling

| Surface | Mechanism | Notes |
|---------|-----------|------|
| **Query API HTTP** | `X-API-Key` header → tenant_id via `authMiddleware` (keyMap from config). Tenant stored in request context; all queries use `tenantIDFromCtx` + `withTenantCtx` (RLS). | Unauthenticated: /healthz, /readyz, /metrics, /openapi.yaml, /swagger/. |
| **Query API gRPC** | No auth check. `tenant_id` is taken from the request. Caller is in-mesh (Audit Summary); trust boundary is mesh mTLS. | For stricter enterprise use, could validate caller identity (e.g. from mTLS or gRPC metadata). |
| **Ingestor gRPC** | No application-level auth. Trust boundary is mesh mTLS. | Producer (and any future callers) are in-mesh. |
| **Audit Summary HTTP** | No end-user auth. Tenant for the summary is fixed per deployment (`QUERY_API_TENANT_ID`). | Suitable as a backend-only endpoint; if exposed to end users, add auth or pass-through of identity. |
| **Postgres** | Connection credentials (config/secret). RLS policy: `tenant_id = current_setting('app.tenant_id', true)`. Query API sets this per request in a read-only tx. | Defence in depth: app always filters by tenant; RLS enforces it at DB level. |

**Gaps / improvements**

- gRPC GetSummary: no verification that the caller is allowed to see the requested `tenant_id`; today we rely on mesh and deployment config.
- Audit Summary: single tenant per instance; multi-tenant would need tenant in request (and possibly auth).

---

## 5. Connection matrix and enterprise-style properties

| From → To       | Protocol | Port | mTLS | Auth / identity |
|-----------------|----------|------|------|------------------|
| Client → Ingress | HTTP     | 80   | —    | None (Gateway); app auth on Query API (X-API-Key). |
| Ingress → Query API | HTTP   | 8080 | Yes (mesh) | Tenant from X-API-Key. |
| Ingress → Audit Summary | HTTP | 8082 | Yes (mesh) | None (backend). |
| Audit Summary → Query API | gRPC | 9092 | Yes (mesh) | Tenant in request; caller in mesh. |
| Producer → Ingestor | gRPC    | 9090 | Yes (mesh) | None; mesh identity. |
| Producer → Kafka | Kafka    | 9092/9093 | As configured | None. |
| Ingestor → Postgres | SQL    | 5432 | Optional (TLS) | DB user; no per-tenant DB user. |
| Query API → Postgres | SQL    | 5432 | Optional (TLS) | DB user; RLS + app.tenant_id. |
| Archive job → Postgres | SQL   | 5432 | Optional (TLS) | DB user (same as app). |

**Enterprise-style aspects**

- **Inter-service:** gRPC only (Producer→Ingestor, Audit Summary→Query API); HTTP only at edge (Ingress→Query API, Ingress→Audit Summary).
- **mTLS:** STRICT in mesh (PeerAuthentication); all service-to-service is encrypted and mutually authenticated at the proxy.
- **Tenant isolation:** Query API enforces tenant via API key and RLS; Ingestor writes with tenant in row; no cross-tenant reads.
- **Idempotency:** Dedupe by `(tenant_id, event_id, occurred_at)`; INSERT ... ON CONFLICT DO NOTHING.
- **Observability:** Prometheus, Grafana, Kiali; metrics and health on standard paths.

---

## 6. Postgres and retention (“archive”)

- **Schema:** Partitioned table `audit_events` by `occurred_at` (e.g. monthly partitions `audit_events_YYYY_MM`). RLS enabled; policy on `app.tenant_id`.
- **Size-based retention (primary):** The **Ingestor** runs a background retention loop. When the total size of `audit_events` (sum of all partition sizes) exceeds **RETENTION_MAX_BYTES** (default 500MB), it **drops the oldest partitions** until the size is below half (~250MB). Config: `RETENTION_MAX_BYTES` (default 524288000), `RETENTION_CHECK_SECS` (default 600 = 10 minutes). This keeps disk usage bounded without time-based rules.
- **Time-based archive (optional):** A Kubernetes CronJob (`deploy/k8s/local/archive-cronjob.yaml`) can still run to drop partitions older than `RETENTION_MONTHS`. Use it if you prefer time-based retention in addition to or instead of size-based; otherwise the Ingestor size-based retention is sufficient.

---

## 7. Ingestor and retention

- **Ingestor** runs **size-based retention**: a goroutine checks `audit_events` total size every `RETENTION_CHECK_SECS`; if over `RETENTION_MAX_BYTES` it drops oldest partitions until under half. It also: accepts gRPC/Kafka, validates, dedupes, inserts.

---

## 8. Summary

- **Services:** Producer, Ingestor, Query API (v1/v2), Audit Summary, Postgres; Ingress Gateway in front of HTTP.
- **Inter-service:** gRPC only (and Kafka for async). HTTP only at edge.
- **Query API:** gRPC-native (ListEvents, GetEvent, GetSummary) with a shared service layer; HTTP is a thin adapter over that layer.
- **Auth:** HTTP Query API uses X-API-Key → tenant; gRPC uses tenant in request and mesh trust; RLS and app logic enforce tenant isolation.
- **Postgres:** Partitioned table; retention implemented by a separate archive (CronJob) that drops old partitions.
