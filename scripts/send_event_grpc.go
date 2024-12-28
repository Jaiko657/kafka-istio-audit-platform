package main

import (
	"context"
	"log"
	"os"

	auditv1 "github.com/auditlogvisibility/platform/proto/audit/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	addr := getEnv("INGESTOR_GRPC_ADDR", "localhost:9090")
	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()
	client := auditv1.NewAuditIngestorClient(conn)
	req := &auditv1.EventEnvelope{
		Meta: &auditv1.Meta{
			EventId:    "5a49e7de-7d64-4b62-8e0c-4d0f08c2d314",
			TenantId:   "tnt_123",
			Service:    "orders",
			Env:        "dev",
			Schema:     "audit.v1",
			Version:    1,
			OccurredAt: "2026-02-18T10:12:03.123Z",
		},
		Action: &auditv1.Action{
			Type:   "CREATE",
			Name:   "order.created",
			Result: "SUCCESS",
		},
	}
	resp, err := client.IngestEvent(context.Background(), req)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("status=%s event_id=%s", resp.Status, resp.EventId)
}

func getEnv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
