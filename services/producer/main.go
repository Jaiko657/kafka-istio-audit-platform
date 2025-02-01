package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/auditlogvisibility/platform/internal/config"
	"github.com/auditlogvisibility/platform/internal/logger"
	auditv1 "github.com/auditlogvisibility/platform/proto/audit/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	cfg := config.Load()
	slog.SetDefault(logger.New(cfg.LogLevel))

	var grpcClient auditv1.AuditIngestorClient
	var kp *kafkaPublisher

	switch cfg.Mode {
	case "grpc", "both":
		conn, err := grpc.NewClient(
			cfg.IngestorGRPCAddr,
			grpc.WithTransportCredentials(insecure.NewCredentials()),
		)
		if err != nil {
			slog.Error("grpc connect failed", "err", err)
			os.Exit(1)
		}
		defer conn.Close()
		grpcClient = auditv1.NewAuditIngestorClient(conn)
	}

	switch cfg.Mode {
	case "kafka", "both":
		var err error
		kp, err = newKafkaPublisher(cfg.KafkaBrokers, cfg.KafkaTopicAudit)
		if err != nil {
			slog.Error("kafka publisher init failed", "err", err)
			os.Exit(1)
		}
		defer kp.close()
	}

	if cfg.Mode != "grpc" && cfg.Mode != "kafka" && cfg.Mode != "both" {
		slog.Error("unknown MODE, use grpc, kafka, or both", "mode", cfg.Mode)
		os.Exit(1)
	}

	sendFn := func() {
		if grpcClient != nil {
			sendOneGRPC(grpcClient, cfg.TenantID, cfg.ServiceName, cfg.Env)
		}
		if kp != nil {
			sendOneKafka(kp, cfg.TenantID, cfg.ServiceName, cfg.Env)
		}
	}

	if cfg.RatePerSec <= 0 {
		sendFn()
		return
	}

	interval := time.Second / time.Duration(cfg.RatePerSec)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	slog.Info("producer started", "mode", cfg.Mode, "rate", cfg.RatePerSec, "tenant", cfg.TenantID)
	for range ticker.C {
		sendFn()
	}
}

func sendOneGRPC(client auditv1.AuditIngestorClient, tenantID, serviceName, env string) {
	evt := generateEvent(tenantID, serviceName, env)
	resp, err := client.IngestEvent(context.Background(), evt)
	if err != nil {
		slog.Error("grpc ingest failed", "err", err)
		return
	}
	slog.Info("grpc ingest", "status", resp.Status.String(), "event_id", resp.EventId, "action", evt.Action.Name)
}

func sendOneKafka(kp *kafkaPublisher, tenantID, serviceName, env string) {
	evt := generateModelEvent(tenantID, serviceName, env)
	if err := kp.publishOne(evt); err != nil {
		slog.Error("kafka publish failed", "err", err)
		return
	}
	slog.Info("kafka published", "event_id", evt.Meta.EventId, "action", evt.Action.Name)
}
