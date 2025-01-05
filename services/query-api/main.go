package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/auditlogvisibility/platform/internal/db"
	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
)

func main() {
	ctx := context.Background()
	pool, err := db.NewPoolFromEnv(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	keyMap := parseKeyMap(getEnv("API_KEY_MAP", "devkey=tnt_dev"))
	srv := &server{pool: pool}

	r := chi.NewRouter()
	r.Use(chimiddleware.RealIP)
	r.Use(chimiddleware.Logger)
	r.Use(chimiddleware.Recoverer)

	r.Get("/healthz", handleHealthz)
	r.Get("/openapi.yaml", handleOpenAPISpec)
	r.Get("/swagger/", handleSwaggerUI)

	r.Group(func(r chi.Router) {
		r.Use(authMiddleware(keyMap))
		r.Get("/v1/audit/events", srv.listEvents)
		r.Get("/v1/audit/events/{event_id}", srv.getEvent)
	})

	addr := getEnv("HTTP_ADDR", ":8080")
	httpSrv := &http.Server{Addr: addr, Handler: r}

	go func() {
		log.Printf("query-api listening on %s", addr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
	httpSrv.Shutdown(context.Background())
}

func parseKeyMap(s string) map[string]string {
	m := make(map[string]string)
	for _, pair := range strings.Split(s, ",") {
		parts := strings.SplitN(strings.TrimSpace(pair), "=", 2)
		if len(parts) == 2 {
			m[strings.TrimSpace(parts[0])] = strings.TrimSpace(parts[1])
		}
	}
	return m
}

func getEnv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
