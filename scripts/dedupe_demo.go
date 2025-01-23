package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/auditlogvisibility/platform/internal/model"
	auditv1 "github.com/auditlogvisibility/platform/proto/audit/v1"
	"github.com/confluentinc/confluent-kafka-go/v2/kafka"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const (
	demoEventID    = "d3de0000-0000-4000-8000-000000000001"
	demoOccurredAt = "2026-02-19T12:00:00.000000Z"
	demoTenantID   = "tnt_123"
)

func main() {
	fmt.Println("=== Dedupe Demo: same event via gRPC + Kafka → exactly 1 row ===")
	fmt.Println()

	grpcAddr := getEnv("INGESTOR_GRPC_ADDR", "localhost:9090")
	brokers := getEnv("KAFKA_BROKERS", "localhost:9092")
	topic := getEnv("KAFKA_TOPIC_AUDIT", "audit.events.v1")
	dsn := buildDSN()

	conn, err := grpc.Dial(grpcAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("grpc dial: %v", err)
	}
	defer conn.Close()
	client := auditv1.NewAuditIngestorClient(conn)

	req := &auditv1.EventEnvelope{
		Meta: &auditv1.Meta{
			EventId:    demoEventID,
			TenantId:   demoTenantID,
			Service:    "dedupe-demo",
			Env:        "dev",
			Schema:     "audit.v1",
			Version:    1,
			OccurredAt: demoOccurredAt,
		},
		Action: &auditv1.Action{
			Type:   "CREATE",
			Name:   "demo.created",
			Result: "SUCCESS",
		},
	}

	fmt.Println("[1] Sending via gRPC (expect INSERTED)...")
	resp, err := client.IngestEvent(context.Background(), req)
	if err != nil {
		log.Fatalf("grpc ingest: %v", err)
	}
	fmt.Printf("    → status=%s event_id=%s\n\n", resp.Status, resp.EventId)

	fmt.Println("[2] Sending same event via gRPC again (expect DUPLICATE)...")
	resp2, err := client.IngestEvent(context.Background(), req)
	if err != nil {
		log.Fatalf("grpc ingest 2: %v", err)
	}
	fmt.Printf("    → status=%s event_id=%s\n\n", resp2.Status, resp2.EventId)

	fmt.Println("[3] Publishing same event via Kafka...")
	env := &model.EventEnvelope{
		Meta: model.Meta{
			EventId:     demoEventID,
			TenantId:    demoTenantID,
			Service:     "dedupe-demo",
			Env:         "dev",
			Schema:      "audit.v1",
			Version:     1,
			OccurredAt:  demoOccurredAt,
			PublishedAt: time.Now().UTC().Format(time.RFC3339Nano),
		},
		Action: model.Action{
			Type:   "CREATE",
			Name:   "demo.created",
			Result: "SUCCESS",
		},
	}
	payload, _ := json.Marshal(env)

	p, err := kafka.NewProducer(&kafka.ConfigMap{"bootstrap.servers": brokers})
	if err != nil {
		log.Fatalf("kafka producer: %v", err)
	}
	if err := p.Produce(&kafka.Message{
		TopicPartition: kafka.TopicPartition{Topic: &topic, Partition: kafka.PartitionAny},
		Key:            []byte(demoTenantID),
		Value:          payload,
	}, nil); err != nil {
		log.Fatalf("kafka produce: %v", err)
	}
	p.Flush(3000)
	p.Close()
	fmt.Printf("    → published event_id=%s\n\n", demoEventID)

	fmt.Println("[4] Waiting 5s for Kafka consumer to process...")
	time.Sleep(5 * time.Second)

	fmt.Println("[5] Querying Postgres for row count with this event_id+occurred_at...")
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer pool.Close()

	var count int
	err = pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM audit_events WHERE tenant_id=$1 AND event_id=$2 AND occurred_at=$3`,
		demoTenantID, demoEventID, demoOccurredAt,
	).Scan(&count)
	if err != nil {
		log.Fatalf("db query: %v", err)
	}

	fmt.Printf("    → row count = %d\n\n", count)

	if count == 1 {
		fmt.Println("✓ PASS: exactly 1 row — idempotency confirmed across gRPC and Kafka")
	} else {
		fmt.Printf("✗ FAIL: expected 1 row, got %d\n", count)
		os.Exit(1)
	}
}

func buildDSN() string {
	host := getEnv("DB_HOST", "localhost")
	port := getEnv("DB_PORT", "5432")
	user := getEnv("DB_USER", "postgres")
	pass := getEnv("DB_PASSWORD", "postgres")
	name := getEnv("DB_NAME", "audit")
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s", user, pass, host, port, name)
}

func getEnv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
