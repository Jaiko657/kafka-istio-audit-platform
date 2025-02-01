package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func trackRequest(endpoint string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next(rec, r)
		elapsed := time.Since(start).Seconds()
		code := strconv.Itoa(rec.status)
		queryRequestsTotal.WithLabelValues(endpoint, code).Inc()
		queryDuration.WithLabelValues(endpoint).Observe(elapsed)
	}
}

// withTenantCtx opens a read-only transaction and activates the RLS policy for
// the given tenant before running fn. This ensures both the explicit WHERE
// clause and the Postgres RLS policy are in effect (defence in depth).
func withTenantCtx(ctx context.Context, pool *pgxpool.Pool, tenantID string, fn func(pgx.Tx) error) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	// set_config is the parameterised equivalent of SET LOCAL.
	// SET LOCAL does not accept $1 bind parameters in Postgres extended protocol.
	if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenantID); err != nil {
		return fmt.Errorf("set tenant context: %w", err)
	}

	return fn(tx)
}

type server struct {
	pool *pgxpool.Pool
}

func (s *server) listEvents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	if q.Get("start") == "" || q.Get("end") == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "start and end are required"})
		return
	}
	start, err := time.Parse(time.RFC3339, q.Get("start"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "start must be RFC3339"})
		return
	}
	end, err := time.Parse(time.RFC3339, q.Get("end"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "end must be RFC3339"})
		return
	}

	limit := 50
	if l := q.Get("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > 200 {
		limit = 200
	}

	tenantID := tenantIDFromCtx(r.Context())
	filters := ListEventsFilters{
		Service:      q.Get("service"),
		ActionName:   q.Get("action_name"),
		ActionType:   q.Get("action_type"),
		Result:       q.Get("result"),
		ActorID:      q.Get("actor_id"),
		ActorType:    q.Get("actor_type"),
		ResourceType: q.Get("resource_type"),
		ResourceID:   q.Get("resource_id"),
	}

	items, nextCursor, err := ListEvents(r.Context(), s.pool, tenantID, start, end, limit, q.Get("cursor"), filters)
	if err != nil {
		slog.Error("listEvents query failed", "err", err, "tenant_id", tenantID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "query failed"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items":       items,
		"next_cursor": nextCursor,
	})
}

func (s *server) getEvent(w http.ResponseWriter, r *http.Request) {
	eventID := chi.URLParam(r, "event_id")
	tenantID := tenantIDFromCtx(r.Context())

	it, err := GetEvent(r.Context(), s.pool, tenantID, eventID)
	if err != nil {
		slog.Error("getEvent query failed", "err", err, "tenant_id", tenantID, "event_id", eventID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "query failed"})
		return
	}
	if it == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}

	writeJSON(w, http.StatusOK, it)
}
