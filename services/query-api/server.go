package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type server struct {
	pool *pgxpool.Pool
}

type eventItem struct {
	TenantID     string          `json:"tenant_id"`
	EventID      string          `json:"event_id"`
	OccurredAt   time.Time       `json:"occurred_at"`
	Service      string          `json:"service"`
	ActionName   string          `json:"action_name"`
	ActionType   string          `json:"action_type"`
	Result       string          `json:"result"`
	ActorID      string          `json:"actor_id,omitempty"`
	ResourceType string          `json:"resource_type,omitempty"`
	ResourceID   string          `json:"resource_id,omitempty"`
	Payload      json.RawMessage `json:"payload"`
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
	args := []any{tenantID, start, end}
	where := "WHERE tenant_id = $1 AND occurred_at >= $2 AND occurred_at <= $3"

	for _, f := range []struct{ col, param string }{
		{"service", "service"},
		{"action_name", "action_name"},
		{"action_type", "action_type"},
		{"result", "result"},
		{"actor_id", "actor_id"},
		{"actor_type", "actor_type"},
		{"resource_type", "resource_type"},
		{"resource_id", "resource_id"},
	} {
		if v := q.Get(f.param); v != "" {
			args = append(args, v)
			where += fmt.Sprintf(" AND %s = $%d", f.col, len(args))
		}
	}

	if cur := q.Get("cursor"); cur != "" {
		c, err := decodeCursor(cur)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid cursor"})
			return
		}
		n := len(args) + 1
		args = append(args, c.OccurredAt, c.EventID)
		where += fmt.Sprintf(
			" AND (occurred_at < $%d OR (occurred_at = $%d AND event_id < $%d::uuid))",
			n, n, n+1,
		)
	}

	args = append(args, limit+1)
	sql := `SELECT tenant_id, event_id::text, occurred_at, service, action_name, action_type,
		result, COALESCE(actor_id,''), COALESCE(resource_type,''), COALESCE(resource_id,''), payload
		FROM audit_events ` + where +
		fmt.Sprintf(" ORDER BY occurred_at DESC, event_id DESC LIMIT $%d", len(args))

	rows, err := s.pool.Query(r.Context(), sql, args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "query failed"})
		return
	}
	defer rows.Close()

	items := make([]eventItem, 0)
	for rows.Next() {
		var it eventItem
		if err := rows.Scan(
			&it.TenantID, &it.EventID, &it.OccurredAt, &it.Service,
			&it.ActionName, &it.ActionType, &it.Result,
			&it.ActorID, &it.ResourceType, &it.ResourceID, &it.Payload,
		); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "scan failed"})
			return
		}
		items = append(items, it)
	}

	var nextCursor *string
	if len(items) > limit {
		items = items[:limit]
		last := items[len(items)-1]
		enc := encodeCursor(cursorVal{OccurredAt: last.OccurredAt, EventID: last.EventID})
		nextCursor = &enc
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items":       items,
		"next_cursor": nextCursor,
	})
}

func (s *server) getEvent(w http.ResponseWriter, r *http.Request) {
	eventID := chi.URLParam(r, "event_id")
	tenantID := tenantIDFromCtx(r.Context())

	var it eventItem
	err := s.pool.QueryRow(r.Context(), `
		SELECT tenant_id, event_id::text, occurred_at, service, action_name, action_type,
			result, COALESCE(actor_id,''), COALESCE(resource_type,''), COALESCE(resource_id,''), payload
		FROM audit_events
		WHERE tenant_id = $1 AND event_id = $2::uuid
		LIMIT 1`,
		tenantID, eventID,
	).Scan(
		&it.TenantID, &it.EventID, &it.OccurredAt, &it.Service,
		&it.ActionName, &it.ActionType, &it.Result,
		&it.ActorID, &it.ResourceType, &it.ResourceID, &it.Payload,
	)
	if err == pgx.ErrNoRows {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "query failed"})
		return
	}

	writeJSON(w, http.StatusOK, it)
}
