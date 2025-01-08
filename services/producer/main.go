package main

import (
	"context"
	"log"
	"os"
	"strconv"
	"time"

	auditv1 "github.com/auditlogvisibility/platform/proto/audit/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	addr := getEnv("INGESTOR_GRPC_ADDR", "localhost:9090")
	tenantID := getEnv("TENANT_ID", "tnt_dev")
	serviceName := getEnv("SERVICE_NAME", "producer")
	env := getEnv("ENV", "dev")
	rate, _ := strconv.Atoi(getEnv("RATE_PER_SEC", "0"))

	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()
	client := auditv1.NewAuditIngestorClient(conn)

	if rate <= 0 {
		sendOne(client, tenantID, serviceName, env)
		return
	}

	interval := time.Second / time.Duration(rate)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	log.Printf("producer running at %d event(s)/sec → %s (tenant=%s)", rate, addr, tenantID)
	for range ticker.C {
		sendOne(client, tenantID, serviceName, env)
	}
}

func sendOne(client auditv1.AuditIngestorClient, tenantID, serviceName, env string) {
	evt := generateEvent(tenantID, serviceName, env)
	resp, err := client.IngestEvent(context.Background(), evt)
	if err != nil {
		log.Printf("send error: %v", err)
		return
	}
	log.Printf("status=%-10s event_id=%s action=%s", resp.Status, resp.EventId, evt.Action.Name)
}

func getEnv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
