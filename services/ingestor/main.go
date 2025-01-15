package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/auditlogvisibility/platform/internal/db"
	auditv1 "github.com/auditlogvisibility/platform/proto/audit/v1"
	"google.golang.org/grpc"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pool, err := db.NewPoolFromEnv(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	brokers := getEnv("KAFKA_BROKERS", "")
	if brokers != "" {
		kc, err := newKafkaConsumer(
			pool,
			brokers,
			getEnv("KAFKA_CONSUMER_GROUP", "audit-ingestor-v1"),
			getEnv("KAFKA_TOPIC_AUDIT", "audit.events.v1"),
			getEnv("KAFKA_TOPIC_DLQ", "audit.events.dlq.v1"),
		)
		if err != nil {
			log.Printf("kafka consumer init failed (continuing without): %v", err)
		} else {
			go kc.run(ctx)
			log.Printf("kafka consumer started on %s", brokers)
		}
	}

	addr := getEnv("INGESTOR_GRPC_ADDR", ":9090")
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal(err)
	}
	srv := grpc.NewServer()
	auditv1.RegisterAuditIngestorServer(srv, &ingestServer{pool: pool})
	go func() {
		if err := srv.Serve(lis); err != nil {
			log.Fatal(err)
		}
	}()
	go serveHealthz()
	log.Printf("ingestor listening on %s", addr)

	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
	cancel()
	srv.GracefulStop()
}

func serveHealthz() {
	addr := getEnv("HEALTHZ_ADDR", ":9091")
	http.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	http.ListenAndServe(addr, nil)
}

func getEnv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
