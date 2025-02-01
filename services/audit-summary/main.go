package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	auditv1 "github.com/auditlogvisibility/platform/proto/audit/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	cfg := loadConfig()
	slog.SetDefault(slog.Default())

	conn, err := grpc.NewClient(cfg.QueryAPIGRPCAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		slog.Error("grpc dial failed", "err", err, "addr", cfg.QueryAPIGRPCAddr)
		os.Exit(1)
	}
	defer conn.Close()

	client := auditv1.NewAuditQueryClient(conn)

	r := chi.NewRouter()
	r.Use(chimiddleware.RealIP)
	r.Use(chimiddleware.Logger)
	r.Use(chimiddleware.Recoverer)
	r.Use(chimiddleware.Timeout(30 * time.Second))

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.Handle("/metrics", promhttp.Handler())
	r.Get("/v1/summary", handleSummary(client, cfg.QueryAPITenantID))

	srv := &http.Server{
		Addr:         cfg.HTTPAddr,
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 35 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		slog.Info("audit-summary started", "addr", cfg.HTTPAddr, "query_api_grpc", cfg.QueryAPIGRPCAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("http server failed", "err", err)
			os.Exit(1)
		}
	}()

	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
	slog.Info("shutting down audit-summary")
	ctx, cancel := signalCtx(10 * time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

type config struct {
	HTTPAddr          string
	QueryAPIGRPCAddr  string
	QueryAPITenantID  string
}

func loadConfig() config {
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8082"
	}
	grpcAddr := os.Getenv("QUERY_API_GRPC_ADDR")
	if grpcAddr == "" {
		grpcAddr = "query-api.audit.svc.cluster.local:9092"
	}
	tenantID := os.Getenv("QUERY_API_TENANT_ID")
	if tenantID == "" {
		tenantID = "tnt_123"
	}
	return config{HTTPAddr: addr, QueryAPIGRPCAddr: grpcAddr, QueryAPITenantID: tenantID}
}

func signalCtx(d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), d)
}

func handleSummary(client auditv1.AuditQueryClient, tenantID string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		end := time.Now().UTC()
		start := end.Add(-24 * time.Hour)
		if s := r.URL.Query().Get("start"); s != "" {
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				start = t
			}
		}
		if e := r.URL.Query().Get("end"); e != "" {
			if t, err := time.Parse(time.RFC3339, e); err == nil {
				end = t
			}
		}

		resp, err := client.GetSummary(r.Context(), &auditv1.GetSummaryRequest{
			TenantId: tenantID,
			Start:    start.Format(time.RFC3339),
			End:      end.Format(time.RFC3339),
		})
		if err != nil {
			slog.Warn("summary gRPC failed", "err", err)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadGateway)
			json.NewEncoder(w).Encode(map[string]string{"error": "failed to call query-api (gRPC)"})
			return
		}

		byService := make(map[string]int)
		for k, v := range resp.ByService {
			byService[k] = int(v)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"total_events": resp.TotalEvents,
			"by_service":   byService,
			"start":        resp.Start,
			"end":          resp.End,
		})
	}
}
