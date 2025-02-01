package main

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// EventItem is the shared event shape used by both gRPC and HTTP.
type EventItem struct {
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

// ListEventsFilters holds optional filters for ListEvents.
type ListEventsFilters struct {
	Service      string
	ActionName   string
	ActionType   string
	Result       string
	ActorID      string
	ActorType    string
	ResourceType string
	ResourceID   string
}

// ListEvents runs a tenant-scoped list query and returns items plus an optional next_cursor.
func ListEvents(ctx context.Context, pool *pgxpool.Pool, tenantID string, start, end time.Time, limit int, cursor string, filters ListEventsFilters) ([]EventItem, *string, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	args := []any{tenantID, start, end}
	where := "WHERE tenant_id = $1 AND occurred_at >= $2 AND occurred_at <= $3"

	for _, f := range []struct{ col, val string }{
		{"service", filters.Service},
		{"action_name", filters.ActionName},
		{"action_type", filters.ActionType},
		{"result", filters.Result},
		{"actor_id", filters.ActorID},
		{"actor_type", filters.ActorType},
		{"resource_type", filters.ResourceType},
		{"resource_id", filters.ResourceID},
	} {
		if f.val != "" {
			args = append(args, f.val)
			where += fmt.Sprintf(" AND %s = $%d", f.col, len(args))
		}
	}

	if cursor != "" {
		c, err := decodeCursor(cursor)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid cursor: %w", err)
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

	var items []EventItem
	err := withTenantCtx(ctx, pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, sql, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		items = make([]EventItem, 0)
		for rows.Next() {
			var it EventItem
			if err := rows.Scan(
				&it.TenantID, &it.EventID, &it.OccurredAt, &it.Service,
				&it.ActionName, &it.ActionType, &it.Result,
				&it.ActorID, &it.ResourceType, &it.ResourceID, &it.Payload,
			); err != nil {
				return err
			}
			items = append(items, it)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, nil, err
	}

	var nextCursor *string
	if len(items) > limit {
		items = items[:limit]
		last := items[len(items)-1]
		enc := encodeCursor(cursorVal{OccurredAt: last.OccurredAt, EventID: last.EventID})
		nextCursor = &enc
	}
	return items, nextCursor, nil
}

// GetEvent fetches a single event by tenant and event_id.
func GetEvent(ctx context.Context, pool *pgxpool.Pool, tenantID, eventID string) (*EventItem, error) {
	var it EventItem
	err := withTenantCtx(ctx, pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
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
	})
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &it, nil
}
