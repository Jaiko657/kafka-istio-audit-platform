# Commit History / Work Log

Tracks implementation progress against [commit_plan.md](commit_plan.md).


| #   | Commit                                                                    | Status  | Notes                                                                        |
| --- | ------------------------------------------------------------------------- | ------- | ---------------------------------------------------------------------------- |
| 1   | chore: scaffold repo structure, go module, and Makefile                   | done    | go.mod, Makefile, README, service stubs                                      |
| 2   | feat(proto): define audit ingestor gRPC contract                          | done    | proto/audit/v1/audit_ingest.proto, buf.yaml, buf.gen.yaml (local plugins)    |
| 3   | chore(proto): generate Go stubs for gRPC                                  | done    | buf generate → proto/audit/v1/*.pb.go                                        |
| 4   | feat(db): add audit_events schema with partitioning and indexes           | done    | UNIQUE includes occurred_at (Postgres partition key requirement)             |
| 5   | chore(local): add docker-compose for postgres and kafka                   | done    | deploy/docker-compose.yml, scripts/create_topics                             |
| 6   | feat(model): add event envelope types and validation                      | done    | internal/model                                                               |
| 7   | chore(db): add pgx connection helpers                                     | done    | internal/db                                                                  |
| 8   | feat(ingestor): add core ProcessEvent with idempotent inserts             | done    | INSERTED/DUPLICATE verified live                                             |
| 9   | feat(ingestor): expose ProcessEvent via gRPC                              | done    | E2E: INSERTED + DUPLICATE confirmed                                          |
| 10  | feat(query-api): add chi server skeleton and Swagger scaffolding          | done    | chi router, auth middleware, /swagger/ + openapi.yaml, stub handlers         |
| 11  | feat(query-api): implement audit query endpoints with pagination and auth | done    | real SQL, keyset pagination, tenant scoping — verified live against Postgres |
| 12  | feat(producer): add gRPC event producer                                   | done    | single-shot + loop mode, random events via gRPC                              |
| 13  | chore(e2e): add local end-to-end script for gRPC ingestion                | done    | e2e_local_grpc.ps1 + .sh                                                     |
| 14  | feat(ingestor): add confluent-kafka consumer ingestion with DLQ           | done    | consumer, DLQ, manual offset commit — verified INSERTED via Kafka            |
| 15  | feat(producer): add kafka publish mode using confluent client             | done    | MODE=grpc/kafka/both; kafka.go publisher; generateModelEvent added           |
| 16  | test: demonstrate dedupe across grpc and kafka ingestion                  | pending |                                                                              |
| 17  | feat(obs): add prometheus metrics to ingestor and query-api               | pending |                                                                              |
| 18  | chore(k8s): add base manifests for services                               | pending |                                                                              |
| 19  | feat(istio): expose query-api via gateway and enable strict mTLS          | pending |                                                                              |
| 20  | feat(istio): add canary traffic splitting for query-api                   | pending |                                                                              |
| 21  | feat(terraform): provision VPC and EKS cluster                            | pending |                                                                              |
| 22  | feat(terraform): add RDS Postgres                                         | pending |                                                                              |
| 23  | feat(terraform): add optional MSK Kafka cluster                           | pending |                                                                              |
| 24  | feat(terraform): deploy istio and services via helm                       | pending |                                                                              |
| 25  | docs: add runbook for local and aws deployments                           | pending |                                                                              |
