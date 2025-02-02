# Event‑Driven Audit Log Platform

Centralized **audit trail platform** for microservices with:

- **gRPC + Kafka ingestion** into Postgres
- **HTTP Query API + Swagger UI**
- **Istio service mesh** with mTLS + canary routing
- **Terraform** AWS deployment (EKS + RDS + optional MSK)

This README is the **practical operator guide**: how to run it locally with Docker, with Kubernetes + Istio, and in AWS.

---

## Architecture (high level)

```mermaid
flowchart TD
  users[Clients]

  subgraph k8s [Kubernetes Docker Desktop]
    subgraph mesh [Istio mesh]
      gw[Istio IngressGateway]
      summary[Audit Summary API]
      qa_v1[Query API v1]
      qa_v2[Query API v2 canary]
      ing[Ingestor]
      prod[Producer]
    end
  end

  subgraph infra [Infra]
    pg[Postgres]
    kfk[Kafka]
  end

  users -->|"HTTP v1/audit"| gw
  users -->|"HTTP v1/summary"| gw
  gw -->|"mTLS, retries"| summary
  gw -->|"mTLS, retries"| qa_v1
  gw -->|"mTLS canary, retries"| qa_v2
  summary -->|"mTLS gRPC, retries"| qa_v1
  qa_v2 -.->|"outlier: fallback"| qa_v1

  prod -->|gRPC| ing
  prod -->|Kafka| kfk
  kfk -->|Consumer| ing

  ing -->|SQL| pg
  qa_v1 -->|SQL| pg
  qa_v2 -->|SQL| pg
```

---

## Prerequisites

- **OS**: Windows, macOS, or Linux
- **Docker** (Docker Desktop or Docker Engine) — sufficient for **Option 1 (Docker only)**
- **Go 1.21+** — for local dev, building images, or running scripts

For **Option 2 (Kubernetes + Istio)** you also need:

- Docker Desktop with **Kubernetes** enabled
- **kubectl**, **istioctl** (and optionally Helm)

Quick check (Docker only):

```powershell
docker --version
docker compose version
```

Dependencies: Go 1.21+, pgx, chi, gRPC/Protobuf, Confluent Kafka (optional).

---

## Option 1 – Docker only (no Kubernetes)

Run the full platform locally with **Docker only**. No `kubectl`, Istio, or cluster required.

**Prerequisites:** Docker (Docker Desktop on Windows/macOS or Docker Engine on Linux).

### 1. Start the stack

From the **repo root**:

```powershell
docker compose -f deploy/docker-compose.yml up -d --build
```

This starts:

| Service        | Purpose                          | Host ports              |
|----------------|-----------------------------------|-------------------------|
| **postgres**   | Audit data store                  | 5432                    |
| **zookeeper**  | Kafka coordination                | 2181                    |
| **kafka**      | Optional async ingestion          | 9092, 29092, 9093       |
| **ingestor**   | gRPC + Kafka → Postgres           | 9090 (gRPC), 9091 (health) |
| **query-api**  | HTTP API + Swagger, gRPC for summary | 8080 (HTTP), 9094 (gRPC) |
| **audit-summary** | Summary API (calls query-api via gRPC) | 8082                 |
| **producer**   | One-shot event sender (run on demand) | —                    |

### 2. Run migrations (one-time)

After Postgres is healthy, apply the schema:

**PowerShell (repo root):**

```powershell
Get-Content deploy/migrations/001_init.sql | docker compose -f deploy/docker-compose.yml exec -T postgres psql -U postgres -d audit
```

**Bash (repo root):**

```bash
docker compose -f deploy/docker-compose.yml exec -T postgres psql -U postgres -d audit < deploy/migrations/001_init.sql
```

### 3. Send events and query

**Send a few events** (tenant `tnt_e2e`):

```powershell
docker compose -f deploy/docker-compose.yml run --rm --no-deps producer
```

Run that multiple times for more events.

**Query API** (default API key `e2ekey` → tenant `tnt_e2e`):

```powershell
curl.exe -s -H "X-API-Key: e2ekey" "http://localhost:8080/v1/audit/events?start=2020-01-01T00:00:00Z&end=2030-12-31T23:59:59Z&limit=10"
```

**Swagger UI:** open [http://localhost:8080/swagger/](http://localhost:8080/swagger/) in a browser.

**Summary API** (aggregate counts for tenant `tnt_e2e`):

```powershell
curl.exe -s "http://localhost:8082/v1/summary"
```

### 4. Tear down

```powershell
docker compose -f deploy/docker-compose.yml down
```

Add `--volumes` to remove Postgres data.

### 5. Optional: E2E script

For a full automated run (build, Postgres, migrate, ingestor, query-api, producer, query, then tear down):

**Windows:** `.\scripts\e2e_local_grpc.ps1`  
**Linux/macOS:** `bash scripts/e2e_local_grpc.sh`

### 6. Optional: Dedupe demo (idempotency)

To prove “same event via gRPC and Kafka → one row”, run the ingestor and `scripts/dedupe_demo.go` locally with Kafka; see the script for env vars (`KAFKA_BROKERS`, `DB_HOST`, etc.).

---

## Option 2 – Local Kubernetes + Istio + observability

This is the **full mesh demo**: STRICT mTLS, canary routing, Prometheus, Grafana, and Kiali.

Assumes:

- Docker Desktop Kubernetes is enabled and healthy (`kubectl cluster-info` works).
- `kubectl config current-context` is `docker-desktop`.

### 2.1 Start infra (Postgres + Kafka) via Docker

```powershell
cd deploy
docker compose up -d postgres zookeeper kafka
cd ..
```

### 2.2 Install Istio (default profile, sidecar mesh)

```powershell
istioctl install --set profile=default -y
kubectl get pods -n istio-system
```

Wait for:

- `istiod-...` → Running
- `istio-ingressgateway-...` → Running

### 2.3 Build service images

```powershell
# From repo root
docker build -t auditlogvisibility/query-api:local   -f services/query-api/Dockerfile .
docker build -t auditlogvisibility/ingestor:local    -f services/ingestor/Dockerfile .
docker build -t auditlogvisibility/producer:local      -f services/producer/Dockerfile .
docker build -t auditlogvisibility/audit-summary:local -f services/audit-summary/Dockerfile .
```

Docker Desktop’s K8s uses the same daemon, so no extra image load step is needed. **Inter-service communication is gRPC only:** the **Audit Summary** service calls the Query API over gRPC (mTLS). Hitting `/v1/summary` through the gateway shows a second hop in Kiali (Ingress → audit-summary → query-api).

### 2.4 Deploy namespace, config, DB migration, services, Istio

```powershell
# Namespace
kubectl apply -f deploy/k8s/namespace.yaml

# Local config
kubectl apply -f deploy/k8s/local/configmap.yaml
kubectl apply -f deploy/k8s/local/secret.yaml

# DB migration
kubectl apply -f deploy/k8s/local/migration-job.yaml
kubectl wait --for=condition=complete job/db-migrate -n audit --timeout=180s

# Istio resources (Gateway is in istio-system; istioctl install creates that namespace)
kubectl apply -f deploy/k8s/istio/gateway.yaml
kubectl apply -f deploy/k8s/istio/peer-auth.yaml
kubectl apply -f deploy/k8s/istio/destination-rules.yaml

# Services
kubectl apply -f deploy/k8s/services/ingestor.yaml
kubectl apply -f deploy/k8s/services/query-api.yaml
kubectl apply -f deploy/k8s/services/producer.yaml
kubectl apply -f deploy/k8s/services/audit-summary.yaml

# Query-api VirtualService (consolidated, incl. canary) + audit-summary VirtualService
kubectl apply -f deploy/k8s/istio/canary.yaml
kubectl apply -f deploy/k8s/istio/virtualservice-audit-summary.yaml

# AuthorizationPolicies (allow-list: who can call query-api, audit-summary, ingestor)
kubectl apply -f deploy/k8s/istio/authorization-policy-query-api.yaml
kubectl apply -f deploy/k8s/istio/authorization-policy-audit-summary.yaml
kubectl apply -f deploy/k8s/istio/authorization-policy-ingestor.yaml
```

### 2.5 Enable sidecar injection + STRICT mTLS

```powershell
kubectl label namespace audit istio-injection=enabled --overwrite

kubectl rollout restart deployment/ingestor -n audit
kubectl rollout restart deployment/query-api -n audit
kubectl rollout restart deployment/producer -n audit
kubectl rollout restart deployment/query-api-v2 -n audit
kubectl rollout restart deployment/audit-summary -n audit

kubectl get pods -n audit
```

All app pods should reach `READY 2/2` (app + Envoy). With `peer-auth.yaml`, internal traffic is now mTLS in `audit`.

**Retention:** The **Ingestor** runs size-based retention: when `audit_events` exceeds **RETENTION_MAX_BYTES** (default 500MB), it drops the oldest partitions until size is below half. Set `RETENTION_MAX_BYTES` and `RETENTION_CHECK_SECS` (default 600) in the Ingestor deployment. Optionally, a CronJob can also drop partitions by age: `kubectl apply -f deploy/k8s/local/archive-cronjob.yaml`.

### 2.6 Install observability addons (Prometheus, Grafana, Kiali)

Assuming Istio **1.29.0**:

```powershell
kubectl apply -f https://raw.githubusercontent.com/istio/istio/1.29.0/samples/addons/prometheus.yaml
kubectl apply -f https://raw.githubusercontent.com/istio/istio/1.29.0/samples/addons/grafana.yaml
kubectl apply -f https://raw.githubusercontent.com/istio/istio/1.29.0/samples/addons/kiali.yaml
```

If Grafana pod crashes with `exec /run.sh: exec format error` on Docker Desktop, pin it to a known‑good amd64 image:

```powershell
kubectl -n istio-system set image deployment/grafana grafana=docker.io/grafana/grafana:10.2.2
```

Check:

```powershell
kubectl get pods -n istio-system
```

You should see `istiod`, `istio-ingressgateway`, `prometheus`, `grafana`, and `kiali` all `Running`.

### 2.7 Expose ingress + UIs locally

Ingress for Query API:

```powershell
kubectl -n istio-system port-forward svc/istio-ingressgateway 8888:80
```

Then in another terminal:

```powershell
curl.exe -v -H "Host: audit.example.com" http://localhost:8888/healthz
```

UIs:

```powershell
# Prometheus
kubectl -n istio-system port-forward svc/prometheus 9090:9090

# Grafana
kubectl -n istio-system port-forward svc/grafana 3000:3000

# Kiali
kubectl -n istio-system port-forward svc/kiali 20001:20001
```

Then:

- Prometheus: `http://localhost:9090`
- Grafana: `http://localhost:3000` (Istio dashboards preloaded)
- Kiali: `http://localhost:20001`

### 2.8 See the canary split (v1 vs v2)

Generate some traffic via the gateway:

```powershell
# Default traffic (will be ~90% v1 / 10% v2)
for ($i = 0; $i -lt 100; $i++) {
  curl.exe -s -o NUL -H "Host: audit.example.com" http://localhost:8888/healthz
}

# Canary header (100% v2)
for ($i = 0; $i -lt 50; $i++) {
  curl.exe -s -o NUL `
    -H "Host: audit.example.com" `
    -H "x-canary: true" `
    http://localhost:8888/healthz
}
```

In **Kiali** (`http://localhost:20001`):

- Select **Namespace** = `audit`
- Graph type: **Versioned app graph**
- Turn on edge labels for **Requests percentage**

You should see:

- `istio-ingressgateway` → `query-api` v1 and v2
- Edges showing ~90/10 split by default and 100% v2 when `x-canary: true` is present.

### 2.9 Service-to-service: Audit Summary (gRPC mesh hop)

The **Audit Summary** service demonstrates **in-mesh gRPC**: it calls the Query API's gRPC `GetSummary` over mTLS. Through the gateway:

```powershell
curl.exe -H "Host: audit.example.com" http://localhost:8888/v1/summary
```

You get JSON with `total_events` and `by_service` for the last 24 hours. In **Kiali**, select namespace `audit` and you’ll see: **istio-ingressgateway → audit-summary → query-api** (two hops; audit-summary → query-api is gRPC over mTLS).

---

## Option 3 – AWS deployment (Terraform + EKS)

This path provisions AWS infra and deploys the app via Helm. You must **build/push images to ECR** and **initialize the DB schema** once.

### 3.1 Prerequisites

- **AWS account** + IAM user/role with permissions for VPC, EC2, EKS, RDS, (optionally MSK), IAM, ECR, CloudWatch
- **AWS CLI v2** configured (`aws sts get-caller-identity` succeeds)
- **Terraform**
- **Docker**
- **kubectl**

### 3.2 Build + push images to ECR

```powershell
$AWS_REGION = "eu-west-2"
$AWS_ACCOUNT_ID = (aws sts get-caller-identity --query Account --output text)
$ECR_REGISTRY = "$AWS_ACCOUNT_ID.dkr.ecr.$AWS_REGION.amazonaws.com"

# Create repos (no-op if they exist)
aws ecr create-repository --repository-name ingestor   | Out-Null
aws ecr create-repository --repository-name query-api  | Out-Null
aws ecr create-repository --repository-name producer   | Out-Null

# Login
aws ecr get-login-password --region $AWS_REGION | docker login --username AWS --password-stdin $ECR_REGISTRY

# Build + push (update tag if you change app_image_tag)
docker build -t $ECR_REGISTRY/ingestor:latest  -f services/ingestor/Dockerfile .
docker build -t $ECR_REGISTRY/query-api:latest -f services/query-api/Dockerfile .
docker build -t $ECR_REGISTRY/producer:latest  -f services/producer/Dockerfile .

docker push $ECR_REGISTRY/ingestor:latest
docker push $ECR_REGISTRY/query-api:latest
docker push $ECR_REGISTRY/producer:latest
```

### 3.3 Configure Terraform

From `deploy/terraform`:

```powershell
cp terraform.tfvars.example terraform.tfvars
# Edit terraform.tfvars:
# - aws_region
# - ecr_registry (use $ECR_REGISTRY above)
# - app_image_tag (e.g. "latest")
# - db_password
# - query_api_key_map (e.g. "prodkey=tnt_prod")
# - enable_msk (true recommended)
```

### 3.4 Provision AWS infra + apps

```powershell
cd deploy/terraform
terraform init
terraform plan
terraform apply
```

### 3.5 Configure kubectl for the cluster

```powershell
terraform output -raw configure_kubectl
```

Run the command that prints.

### 3.6 Istio Gateway (created by Terraform)

Terraform creates the **Gateway** (in `istio-system`), **DestinationRules** (circuit breaker / outlier detection), and **AuthorizationPolicies** (allow-list for query-api, audit-summary, ingestor) in `deploy/terraform/istio-resources.tf`. No manual Gateway apply is needed after `terraform apply`.

If you deploy without Terraform (e.g. only Istio + Helm), create the Gateway manually:

```powershell
kubectl apply -f deploy/k8s/istio/gateway.yaml
```

(The repo Gateway uses `audit.example.com` for local; Terraform applies a Gateway with `hosts: ["*"]` for AWS.)

### 3.7 Initialize the database schema (one‑time)

```powershell
# Start a temporary pod with DB creds from Terraform
kubectl -n audit run db-migrate --image=postgres:16-alpine --restart=Never --env-from=secret/db-credentials --command -- sleep 3600

# Apply schema from repo
Get-Content deploy/migrations/001_init.sql |
  kubectl -n audit exec -i db-migrate -- sh -c 'psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$DB_NAME" -v ON_ERROR_STOP=1'

# Clean up
kubectl -n audit delete pod db-migrate --ignore-not-found
```

### 3.8 Verify

```powershell
kubectl -n istio-system get svc istio-ingressgateway
```

Grab the `EXTERNAL-IP` and hit the Query API:

```powershell
curl.exe "http://<EXTERNAL-IP>/healthz"
curl.exe -H "X-API-Key: <your-key>" "http://<EXTERNAL-IP>/v1/audit/events?start=2020-01-01T00:00:00Z&end=2030-12-31T23:59:59Z&limit=10"
```

If you want a fixed DNS name, point it to the ingress load balancer and update the Istio Gateway hosts accordingly.

### 3.9 STRICT mTLS, DestinationRules, AuthorizationPolicies

Terraform applies **PeerAuthentication** (STRICT mTLS in `audit`), **DestinationRules** (query-api and ingestor, with outlier detection and connection limits), and **AuthorizationPolicies** (allow-list for query-api, audit-summary, ingestor). After first apply or when adding these later, restart app deployments so they get Envoy sidecars with STRICT:

```powershell
kubectl -n audit rollout restart deployment/ingestor deployment/query-api deployment/producer
```

Wait for pods to be `2/2` Ready (app + Envoy sidecar).

---

**Spec status:** With the steps above (including schema init and STRICT mTLS), the [MVP definition of done](docs/spec.md#15-minimal-acceptance-criteria-mvp-definition-of-done) in `docs/spec.md` is satisfied and matches the spec exactly: ingestion (gRPC + Kafka), query API + Swagger, Istio ingress, and STRICT mTLS in the audit namespace. Audit-summary and canary (v1/v2) are local/K8s demos only and are not part of the AWS Terraform deploy.
