# Runbook — Event-Driven Audit Log Platform

Step-by-step guide for deploying and verifying the platform locally and on AWS (EKS + RDS + MSK).

---

## Table of Contents

1. [Prerequisites](#1-prerequisites)
2. [Local Deployment — Quick Start](#2-local-deployment--quick-start)
3. [Local Deployment — Step by Step](#3-local-deployment--step-by-step)
4. [Local Verification](#4-local-verification)
5. [AWS Deployment — From Scratch](#5-aws-deployment--from-scratch)
6. [AWS Post-Deploy Setup](#6-aws-post-deploy-setup)
7. [AWS Verification](#7-aws-verification)
8. [Canary Traffic Split Test](#8-canary-traffic-split-test)
9. [Dedupe / Idempotency Test](#9-dedupe--idempotency-test)
10. [Teardown](#10-teardown)
11. [Troubleshooting](#11-troubleshooting)

---

## 1. Prerequisites

### Local

Everything runs inside Docker containers. The Go build happens on Linux inside the official `golang:1.24-bookworm` image — no local Go installation, no C compiler, no platform-specific toolchain issues. The local environment is identical to AWS EKS.

| Tool | Min version | Notes |
|---|---|---|
| Docker Desktop | 4.x | [docker.com](https://www.docker.com/products/docker-desktop/) |
| Go | 1.21 | [go.dev/dl](https://go.dev/dl/) — only needed to edit/lint code locally |
| `buf` | latest | `go install github.com/bufbuild/buf/cmd/buf@latest` — only to regenerate protobuf |

Verify:

```powershell
docker --version
docker compose version
```

### AWS (additional)

| Tool | Install |
|---|---|
| AWS CLI v2 | [docs.aws.amazon.com/cli](https://docs.aws.amazon.com/cli/latest/userguide/install-cliv2.html) |
| Terraform | 1.6+ — [terraform.io](https://developer.hashicorp.com/terraform/install) |
| kubectl | [kubernetes.io/docs](https://kubernetes.io/docs/tasks/tools/) |
| Helm | 3.x — [helm.sh](https://helm.sh/docs/intro/install/) |

Verify:

```bash
aws --version
terraform version
kubectl version --client
helm version
```

Configure AWS credentials:

```bash
aws configure
# AWS Access Key ID:     <your key>
# AWS Secret Access Key: <your secret>
# Default region:        eu-west-2
# Default output format: json
```

---

## 2. Local Deployment — Quick Start

A single script tears down any existing run, builds all images on Linux, starts every service, sends 5 test events via gRPC, queries the API, and cleans up.

**Windows (PowerShell):**

```powershell
.\scripts\e2e_local_grpc.ps1
```

**Linux / macOS:**

```bash
bash scripts/e2e_local_grpc.sh
```

What the script does, in order:

| Step | Action |
|---|---|
| 0 | `docker compose down --volumes` — clean slate |
| 1 | `docker compose build` — Go compiles on Linux inside `golang:1.24-bookworm` |
| 2 | Start Postgres, wait for `pg_isready` health check |
| 3 | Apply `deploy/migrations/001_init.sql` via `docker exec psql` |
| 4 | Start ingestor + query-api, poll `/healthz` until both return 200 |
| 5 | Run the `producer` container 5× (gRPC mode, one event per run) |
| 6 | `GET /v1/audit/events` and print the JSON response |
| 7 | `docker compose down --volumes` — clean up |

Expected final output:

```json
{
  "items": [
    {
      "tenant_id": "tnt_e2e",
      "event_id": "...",
      "occurred_at": "2026-...",
      "action_type": "CREATE",
      "action_name": "user.created",
      "result": "SUCCESS",
      "payload": { "..." }
    }
  ],
  "next_cursor": null
}
```

5 items, no errors = gRPC path is working end-to-end.

> **First run note:** Docker will pull `golang:1.24-bookworm` and download Go modules inside the builder stage. This takes 3–5 minutes. Subsequent runs reuse the cached layer unless `go.mod` changes.

---

## 3. Local Deployment — Step by Step

Use this to bring up individual pieces for development or debugging. All services are Docker containers — the same images used in AWS EKS.

### 3.1 Build images

```powershell
docker compose -f deploy/docker-compose.yml build ingestor query-api producer
```

The multi-stage Dockerfiles in `services/<svc>/Dockerfile` compile Go on Linux. No local toolchain needed.

### 3.2 Start Postgres

```powershell
docker compose -f deploy/docker-compose.yml up -d postgres

# Check health (~10s)
docker compose -f deploy/docker-compose.yml ps
```

`postgres` should show `(healthy)`.

### 3.3 Apply database migration

```powershell
# Apply
Get-Content deploy/migrations/001_init.sql | `
  docker exec -i deploy-postgres-1 psql -U postgres -d audit

# Verify columns
docker exec -it deploy-postgres-1 psql -U postgres -d audit -c "\d audit_events"
```

Linux / macOS:

```bash
docker exec -i deploy-postgres-1 psql -U postgres -d audit \
  < deploy/migrations/001_init.sql
```

Expected columns: `tenant_id`, `event_id`, `action_type`, `action_name`, `actor_id`, `occurred_at`, `payload`, `ingested_at`.

### 3.4 Start ingestor and query-api

```powershell
docker compose -f deploy/docker-compose.yml up -d ingestor query-api

# Stream logs
docker compose -f deploy/docker-compose.yml logs -f ingestor query-api
```

Expected ingestor startup log:
```
{"level":"INFO","msg":"ingestor started","grpc_addr":":9090","healthz_addr":":9091"}
```

Health checks from host:

```powershell
curl http://localhost:9091/healthz    # 200 OK  — ingestor alive
curl http://localhost:9091/readyz     # 200 OK  — ingestor ready
curl http://localhost:9091/metrics    # Prometheus metrics
curl http://localhost:8080/healthz    # 200 OK  — query-api alive
curl http://localhost:8080/readyz     # 200 OK  — query-api ready
curl http://localhost:8080/swagger/   # Swagger UI HTML
```

### 3.5 Send events via gRPC

```powershell
# One event per run; RATE_PER_SEC=0 makes the producer exit after sending once
docker compose -f deploy/docker-compose.yml run --rm --no-deps producer
```

Expected producer log:
```
{"level":"INFO","msg":"grpc ingest","status":"INSERTED","event_id":"...","action":"user.created"}
```

### 3.6 Send events via Kafka (optional)

Start Zookeeper + Kafka first:

```powershell
docker compose -f deploy/docker-compose.yml up -d zookeeper kafka
```

Create topics:

```powershell
.\scripts\create_topics.ps1
```

Linux / macOS:

```bash
bash scripts/create_topics.sh
```

Verify topics:

```bash
docker run --rm --network deploy_default confluentinc/cp-kafka:7.5.0 \
  kafka-topics --bootstrap-server kafka:29092 --list
# Expected: audit.events.v1   audit.events.dlq.v1
```

Send a Kafka event (override MODE in a one-off run):

```powershell
docker compose -f deploy/docker-compose.yml run --rm --no-deps `
  -e MODE=kafka `
  -e KAFKA_BROKERS=kafka:29092 `
  producer
```

Expected ingestor log: `{"level":"INFO","msg":"kafka ingest","status":"INSERTED",...}`

### 3.7 Query events

```powershell
curl -H "X-API-Key: e2ekey" `
  "http://localhost:8080/v1/audit/events?start=2026-01-01T00:00:00Z&end=2030-12-31T23:59:59Z&limit=10"
```

### 3.8 Tear down

```powershell
# Stop containers, remove volumes (wipes Postgres data)
docker compose -f deploy/docker-compose.yml down --remove-orphans --volumes
```

---

## 4. Local Verification

All checks assume ingestor and query-api are running via docker compose (section 3.4).

### 4.1 Query events via HTTP

```powershell
curl -H "X-API-Key: e2ekey" `
  "http://localhost:8080/v1/audit/events?start=2026-01-01T00:00:00Z&end=2030-01-01T00:00:00Z&limit=5"
```

Expected:

```json
{
  "items": [
    {
      "tenant_id": "tnt_e2e",
      "event_id": "...",
      "occurred_at": "...",
      "action_type": "CREATE",
      "action_name": "user.created",
      "result": "SUCCESS",
      "payload": { "..." }
    }
  ],
  "next_cursor": null
}
```

Get a single event by ID:

```powershell
curl -H "X-API-Key: e2ekey" "http://localhost:8080/v1/audit/events/<event_id>"
```

### 4.2 Swagger UI

Open `http://localhost:8080/swagger/` in a browser. The Swagger UI should list `GET /v1/audit/events` and `GET /v1/audit/events/{event_id}`.

### 4.3 Prometheus metrics

```powershell
curl http://localhost:9091/metrics | Select-String "ingestor_events"
```

Expected counters after at least one event:

```
ingestor_events_received_total{source="grpc"} 1
ingestor_events_inserted_total{source="grpc"} 1
ingestor_db_write_duration_seconds_bucket{...}
```

### 4.4 Tenant isolation

```powershell
# A key that maps to a different tenant — should return 0 items if none were inserted
curl -H "X-API-Key: devkey" `
  "http://localhost:8080/v1/audit/events?start=2026-01-01T00:00:00Z&end=2030-01-01T00:00:00Z"
```

Row-level security ensures `tnt_e2e` events are never visible to `tnt_dev` and vice versa.

---

## 5. AWS Deployment — From Scratch

All AWS resources are managed by Terraform in `deploy/terraform/`.

### 5.1 Configure variables

```bash
cd deploy/terraform
cp terraform.tfvars.example terraform.tfvars
```

Edit `terraform.tfvars` (never commit this file — it is listed in `.gitignore`):

```hcl
aws_region  = "eu-west-2"
project     = "auditlog"
environment = "dev"

db_password       = "ChooseAStrongPassword123!"
query_api_key_map = "prodkey=tnt_prod,devkey=tnt_dev"

ecr_registry  = "123456789012.dkr.ecr.eu-west-2.amazonaws.com"
app_image_tag = "latest"

enable_msk = true
```

### 5.2 Build and push Docker images to ECR

```bash
# Authenticate Docker to ECR
aws ecr get-login-password --region eu-west-2 | \
  docker login --username AWS --password-stdin \
  123456789012.dkr.ecr.eu-west-2.amazonaws.com

# Create ECR repositories (one-time setup)
for svc in ingestor query-api producer; do
  aws ecr create-repository --repository-name $svc --region eu-west-2
done

# Build from workspace root — Go compiles on Linux inside the builder stage
REGISTRY=123456789012.dkr.ecr.eu-west-2.amazonaws.com
TAG=latest

for svc in ingestor query-api producer; do
  docker build -f services/$svc/Dockerfile -t $REGISTRY/$svc:$TAG .
  docker push $REGISTRY/$svc:$TAG
done
```

The same Dockerfiles used locally (`services/<svc>/Dockerfile`) produce the images deployed to EKS. Local and AWS run identical binaries.

### 5.3 (Optional) Configure remote Terraform state

For team or production use, store state in S3. Uncomment and fill in the backend block in `deploy/terraform/versions.tf`, then run `terraform init -migrate-state`. For a solo demo, local state is fine.

### 5.4 Initialise Terraform

```bash
cd deploy/terraform
terraform init
```

Downloads the AWS, Kubernetes, and Helm providers plus the VPC, EKS, and IAM modules.

### 5.5 Review the plan

```bash
terraform plan
```

Expect approximately:

- 1 VPC + 9 subnets + NAT Gateway + route tables
- 1 EKS cluster + 1 managed node group + OIDC provider
- 1 RDS Postgres instance + subnet group + parameter group + security group
- 1 MSK cluster + broker configuration + security group (if `enable_msk = true`)
- Helm releases: istio-base, istiod, istio-ingressgateway, ingestor, query-api, producer
- Kubernetes namespaces: `istio-system`, `audit`

### 5.6 Apply

```bash
terraform apply
```

Type `yes` when prompted. Total time: **20–35 minutes** (MSK is slowest at 15–20 min).

---

## 6. AWS Post-Deploy Setup

### 6.1 Configure kubectl

```bash
# Terraform prints the exact command:
terraform output configure_kubectl

# Run it:
aws eks update-kubeconfig --region eu-west-2 --name auditlog-dev-eks

# Verify
kubectl get nodes
# NAME                                         STATUS   ROLES    AGE
# ip-10-0-x-x.eu-west-2.compute.internal      Ready    <none>   5m
```

### 6.2 Apply database migration

```bash
# Get RDS endpoint
DB_HOST=$(terraform output -raw rds_endpoint | cut -d: -f1)
echo "RDS host: $DB_HOST"
```

Run migration via a Kubernetes Job (inside the VPC):

```bash
kubectl apply -f deploy/k8s/local/migration-job.yaml -n audit
kubectl get jobs -n audit -w
kubectl logs job/migration -n audit
```

Alternatively use AWS RDS Query Editor or a bastion host with `psql`.

### 6.3 Create Kafka topics (if MSK enabled)

```bash
BROKERS=$(terraform output -raw msk_bootstrap_brokers)

kubectl run kafka-admin --rm -it --restart=Never \
  --image=confluentinc/cp-kafka:7.5.0 \
  --env="BROKERS=$BROKERS" \
  -n audit -- bash -c '
    kafka-topics --bootstrap-server $BROKERS \
      --create --topic audit.events.v1 \
      --partitions 6 --replication-factor 2 --if-not-exists
    kafka-topics --bootstrap-server $BROKERS \
      --create --topic audit.events.dlq.v1 \
      --partitions 3 --replication-factor 2 --if-not-exists
    kafka-topics --bootstrap-server $BROKERS --list
  '
```

### 6.4 Verify pods

```bash
kubectl get pods -n audit
# NAME                  READY   STATUS    RESTARTS
# ingestor-xxx-xxx      2/2     Running   0    ← 2/2 = app + Istio sidecar
# query-api-xxx-xxx     2/2     Running   0
# producer-xxx-xxx      2/2     Running   0

kubectl get pods -n istio-system
# NAME                             READY   STATUS
# istiod-xxx-xxx                   1/1     Running
# istio-ingressgateway-xxx-xxx     1/1     Running
```

### 6.5 Get the ingress gateway external address

```bash
kubectl get svc istio-ingressgateway -n istio-system

GATEWAY=$(kubectl get svc istio-ingressgateway -n istio-system \
  -o jsonpath='{.status.loadBalancer.ingress[0].hostname}')
echo "Gateway: $GATEWAY"
```

---

## 7. AWS Verification

### 7.1 Health checks

```bash
curl http://$GATEWAY/healthz     # 200 OK
curl http://$GATEWAY/readyz      # 200 OK
curl http://$GATEWAY/swagger/    # Swagger UI HTML
```

> If a `Host` header is required: `curl -H "Host: audit.example.com" ...`

### 7.2 Query events

```bash
curl -H "X-API-Key: prodkey" \
  "http://$GATEWAY/v1/audit/events?start=2026-01-01T00:00:00Z&end=2030-01-01T00:00:00Z&limit=5"
```

Events appear once the producer Helm release starts generating them.

### 7.3 Check ingestor logs

```bash
kubectl logs -l app.kubernetes.io/name=ingestor -n audit --tail=20
```

Expected: structured JSON log lines with `"msg":"grpc ingest"` and `"status":"INSERTED"`.

### 7.4 Prometheus metrics

```bash
kubectl port-forward svc/ingestor -n audit 9091:9091
curl http://localhost:9091/metrics | grep ingestor_events
```

---

## 8. Canary Traffic Split Test

The Istio config routes 90% of traffic to `v1` and 10% to `v2`. The `x-canary: true` header pins a request to `v2`.

### Apply the canary VirtualService

```bash
kubectl apply -f deploy/k8s/istio/canary.yaml -n audit
```

### Force a request to v2

```bash
curl -H "X-API-Key: prodkey" \
     -H "x-canary: true" \
     "http://$GATEWAY/v1/audit/events?start=2026-01-01T00:00:00Z&end=2030-01-01T00:00:00Z"
```

### Verify the split in Kiali (optional)

```bash
kubectl port-forward svc/kiali -n istio-system 20001:20001
# Open http://localhost:20001
```

The service graph should show traffic flowing to both v1 and v2.

### Revert to 100% v1

```bash
kubectl apply -f deploy/k8s/istio/gateway.yaml
```
(Gateway is in `istio-system`; the file’s namespace is used. To revert routing to v1-only, re-apply the query-api VirtualService in canary.yaml with 100% v1 instead of 90/10.)

---

## 9. Dedupe / Idempotency Test

Sends the same `event_id` via both gRPC and Kafka, then confirms exactly one row exists in Postgres.

### Locally (via Docker)

With ingestor running and Kafka active (section 3.6):

```powershell
# Send the same event via gRPC
docker compose -f deploy/docker-compose.yml run --rm --no-deps `
  -e TENANT_ID=tnt_dedupe -e SERVICE_NAME=dedupe-test `
  producer

# Send the same payload via Kafka (override MODE)
docker compose -f deploy/docker-compose.yml run --rm --no-deps `
  -e MODE=kafka -e KAFKA_BROKERS=kafka:29092 `
  -e TENANT_ID=tnt_dedupe -e SERVICE_NAME=dedupe-test `
  producer

# Check the database — should be exactly 1 row for that tenant
docker exec -it deploy-postgres-1 psql -U postgres -d audit \
  -c "SELECT COUNT(*) FROM audit_events WHERE tenant_id = 'tnt_dedupe';"
```

Expected count: `1` — the second insert was silently ignored by `ON CONFLICT DO NOTHING`.

### On AWS (via a temporary pod)

```bash
kubectl run dedupe-test --rm -it --restart=Never \
  --image=<your-ecr>/producer:latest \
  -n audit \
  --env="INGESTOR_GRPC_ADDR=ingestor.audit.svc.cluster.local:9090" \
  --env="KAFKA_BROKERS=$(terraform output -raw msk_bootstrap_brokers)" \
  --env="TENANT_ID=tnt_dedupe" \
  -- /producer
```

### Manual SQL check

```sql
-- Run via RDS Query Editor or kubectl port-forward
SELECT COUNT(*)
FROM audit_events
WHERE event_id = '<the-test-event-id>'
  AND tenant_id = 'tnt_dedupe';
-- Expected: 1
```

---

## 10. Teardown

### Local

```powershell
# Stop containers only (keeps volumes / Postgres data)
docker compose -f deploy/docker-compose.yml stop

# Stop containers AND delete all volumes (wipes Postgres data)
docker compose -f deploy/docker-compose.yml down --remove-orphans --volumes
```

### AWS

```bash
cd deploy/terraform

# Destroys ALL AWS resources — irreversible
terraform destroy
```

> MSK and RDS take ~15 min each to delete. EKS and load balancers are removed last.

**Before destroying:**
1. Ensure no `deletion_protection = true` overrides are set on RDS in production.
2. If you used a remote S3 backend, keep the bucket until you no longer need the state file.

---

## 11. Troubleshooting

### `ingestor` or `producer` container exits immediately

```powershell
docker compose -f deploy/docker-compose.yml logs ingestor
docker compose -f deploy/docker-compose.yml logs producer
```

Common causes:
- Postgres not yet healthy — the container started before `service_healthy` was confirmed. Wait a few seconds and `docker compose up -d ingestor` again.
- `DB_HOST` set to `localhost` instead of `postgres` — inside the Docker network, services reach Postgres via its service name `postgres`, not `localhost`.

### Docker build fails: `go: module lookup disabled`

The builder image can't reach the internet to download Go modules (corporate proxy or firewall).

```powershell
docker compose -f deploy/docker-compose.yml build `
  --build-arg HTTPS_PROXY=$env:HTTPS_PROXY `
  --build-arg HTTP_PROXY=$env:HTTP_PROXY `
  ingestor query-api producer
```

### Docker build fails: `permission denied` on Windows

Docker Desktop is not running, or the workspace drive is not shared. Go to Docker Desktop → Settings → Resources → File Sharing and add the drive.

### `docker exec` container name not found

Container names are prefixed with the folder the compose file lives in. Verify with:

```bash
docker ps --format "{{.Names}}"
```

The postgres container is named `deploy-postgres-1` when docker compose is run from any directory using `-f deploy/docker-compose.yml`.

### Kafka consumer not starting in ingestor

`KAFKA_BROKERS` is empty or unreachable. The ingestor silently skips the Kafka consumer when `KAFKA_BROKERS` is unset (gRPC still works). To enable Kafka, pass the env var:

```powershell
docker compose -f deploy/docker-compose.yml run --rm --no-deps `
  -e KAFKA_BROKERS=kafka:29092 `
  ingestor
# Look for: {"level":"INFO","msg":"kafka consumer started","brokers":"kafka:29092"}
```

### `401 Unauthorized` from query-api

The `X-API-Key` header must match a key in `API_KEY_MAP`. Locally this is set to `e2ekey=tnt_e2e` in `docker-compose.yml`. On AWS it is set via `query_api_key_map` in `terraform.tfvars`. Verify:

```bash
# AWS
kubectl exec -it deploy/query-api -n audit -- env | grep API_KEY_MAP
```

### `{"error":"query failed"}` from query-api

Check query-api logs for the actual Postgres error:

```powershell
docker compose -f deploy/docker-compose.yml logs query-api
```

Most common cause: the schema migration has not been applied — run section 3.3.

### `terraform apply` fails: `no nodes available`

The EKS node group was not ready when Helm releases ran. Re-run `terraform apply` — it is idempotent.

### Pods stuck in `Pending`

```bash
kubectl describe pod <pod-name> -n audit
```

Common cause: node group not yet scaled up, or the selected instance type is unavailable in the chosen AZ. Increase `eks_node_desired_size` or change `eks_node_instance_types` in `terraform.tfvars`.

### RDS connection refused from pods

Verify the security group allows inbound port 5432 from the EKS node security group:

```bash
aws ec2 describe-security-groups \
  --group-ids $(terraform output -json | jq -r '.rds_sg_id.value') \
  --query 'SecurityGroups[*].IpPermissions'
```

### Canary: all traffic still goes to v1

The `v1` and `v2` DestinationRule subsets must be applied first:

```bash
kubectl apply -f deploy/k8s/istio/destination-rules.yaml -n audit
kubectl apply -f deploy/k8s/istio/canary.yaml -n audit
```
