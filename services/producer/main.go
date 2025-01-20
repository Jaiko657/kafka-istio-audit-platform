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
	tenantID := getEnv("TENANT_ID", "tnt_dev")
	serviceName := getEnv("SERVICE_NAME", "producer")
	env := getEnv("ENV", "dev")
	rate, _ := strconv.Atoi(getEnv("RATE_PER_SEC", "0"))
	mode := getEnv("MODE", "grpc")

	var grpcClient auditv1.AuditIngestorClient
	var kp *kafkaPublisher

	if mode == "grpc" || mode == "both" {
		conn, err := grpc.Dial(getEnv("INGESTOR_GRPC_ADDR", "localhost:9090"),
			grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			log.Fatal(err)
		}
		defer conn.Close()
		grpcClient = auditv1.NewAuditIngestorClient(conn)
	}

	if mode == "kafka" || mode == "both" {
		var err error
		kp, err = newKafkaPublisher(
			getEnv("KAFKA_BROKERS", "localhost:9092"),
			getEnv("KAFKA_TOPIC_AUDIT", "audit.events.v1"),
		)
		if err != nil {
			log.Fatal(err)
		}
		defer kp.close()
	}

	if mode != "grpc" && mode != "kafka" && mode != "both" {
		log.Fatalf("unknown MODE %q: use grpc, kafka, or both", mode)
	}

	sendFn := func() {
		if grpcClient != nil {
			sendOneGRPC(grpcClient, tenantID, serviceName, env)
		}
		if kp != nil {
			sendOneKafka(kp, tenantID, serviceName, env)
		}
	}

	if rate <= 0 {
		sendFn()
		return
	}

	interval := time.Second / time.Duration(rate)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	log.Printf("producer mode=%s rate=%d/sec tenant=%s", mode, rate, tenantID)
	for range ticker.C {
		sendFn()
	}
}

func sendOneGRPC(client auditv1.AuditIngestorClient, tenantID, serviceName, env string) {
	evt := generateEvent(tenantID, serviceName, env)
	resp, err := client.IngestEvent(context.Background(), evt)
	if err != nil {
		log.Printf("grpc error: %v", err)
		return
	}
	log.Printf("grpc  status=%-10s event_id=%s action=%s", resp.Status, resp.EventId, evt.Action.Name)
}

func sendOneKafka(kp *kafkaPublisher, tenantID, serviceName, env string) {
	evt := generateModelEvent(tenantID, serviceName, env)
	if err := kp.publishOne(evt); err != nil {
		log.Printf("kafka error: %v", err)
		return
	}
	log.Printf("kafka published  event_id=%s action=%s", evt.Meta.EventId, evt.Action.Name)
}

func getEnv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
