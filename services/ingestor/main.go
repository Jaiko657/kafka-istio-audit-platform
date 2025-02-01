package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/auditlogvisibility/platform/internal/config"
	"github.com/auditlogvisibility/platform/internal/db"
	"github.com/auditlogvisibility/platform/internal/logger"
	auditv1 "github.com/auditlogvisibility/platform/proto/audit/v1"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"google.golang.org/grpc"
)

func main() {
	cfg := config.Load()
	slog.SetDefault(logger.New(cfg.LogLevel))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pool, err := db.NewPool(ctx, cfg.DSN())
	if err != nil {
		slog.Error("db pool init failed", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	if cfg.KafkaBrokers != "" {
		kc, err := newKafkaConsumer(
			pool,
			cfg.KafkaBrokers,
			cfg.KafkaConsumerGroup,
			cfg.KafkaTopicAudit,
			cfg.KafkaTopicDLQ,
		)
		if err != nil {
			slog.Warn("kafka consumer init failed, continuing without", "err", err)
		} else {
			go kc.run(ctx)
			slog.Info("kafka consumer started", "brokers", cfg.KafkaBrokers, "topic", cfg.KafkaTopicAudit)
		}
	}

	lis, err := net.Listen("tcp", cfg.IngestorGRPCAddr)
	if err != nil {
		slog.Error("grpc listen failed", "err", err)
		os.Exit(1)
	}
	srv := grpc.NewServer()
	auditv1.RegisterAuditIngestorServer(srv, &ingestServer{pool: pool})

	go func() {
		if err := srv.Serve(lis); err != nil {
			slog.Error("grpc serve failed", "err", err)
		}
	}()

	go serveObservability(cfg.HealthzAddr)

	if cfg.RetentionMaxBytes > 0 && cfg.RetentionCheckSecs > 0 {
		go runRetention(ctx, pool, cfg.RetentionMaxBytes, cfg.RetentionCheckSecs)
		slog.Info("retention started", "max_bytes", cfg.RetentionMaxBytes, "check_secs", cfg.RetentionCheckSecs)
	}

	slog.Info("ingestor started", "grpc_addr", cfg.IngestorGRPCAddr, "healthz_addr", cfg.HealthzAddr)

	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch

	slog.Info("shutting down ingestor")
	cancel()
	srv.GracefulStop()
}

func serveObservability(addr string) {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("/metrics", promhttp.Handler())
	if err := http.ListenAndServe(addr, mux); err != nil {
		slog.Error("observability server failed", "err", err)
	}
}
