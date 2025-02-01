package main

import (
	"context"
	"encoding/json"
	"time"

	"github.com/auditlogvisibility/platform/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type IngestStatus int

const (
	StatusInserted IngestStatus = iota
	StatusDuplicate
	StatusRejected
)

func ProcessEvent(ctx context.Context, pool *pgxpool.Pool, e *model.EventEnvelope, source string) (IngestStatus, error) {
	eventsReceivedTotal.WithLabelValues(source).Inc()

	if err := model.Validate(e); err != nil {
		eventsRejectedTotal.WithLabelValues(source).Inc()
		return StatusRejected, err
	}
	model.Normalize(e)

	payload, err := json.Marshal(e)
	if err != nil {
		eventsRejectedTotal.WithLabelValues(source).Inc()
		return StatusRejected, err
	}

	start := time.Now()
	var ok int
	err = pool.QueryRow(ctx, `
		INSERT INTO audit_events (
			tenant_id, event_id, occurred_at, published_at,
			service, env, "schema", version, action_type, action_name, result, reason,
			actor_type, actor_id, actor_ip, user_agent,
			resource_type, resource_id, parent_resource_type, parent_resource_id,
			trace_id, correlation_id, payload
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23)
		ON CONFLICT (tenant_id, event_id, occurred_at) DO NOTHING
		RETURNING 1
	`,
		e.Meta.TenantId, e.Meta.EventId, e.Meta.OccurredAt, e.Meta.PublishedAt,
		e.Meta.Service, e.Meta.Env, e.Meta.Schema, e.Meta.Version,
		e.Action.Type, e.Action.Name, e.Action.Result, e.Action.Reason,
		e.Actor.Type, e.Actor.Id, nullIfEmpty(e.Actor.Ip), e.Actor.UserAgent,
		e.Resource.Type, e.Resource.Id, e.Resource.ParentType, e.Resource.ParentId,
		e.Meta.TraceId, e.Meta.CorrelationId, payload,
	).Scan(&ok)

	dbWriteDuration.WithLabelValues(source).Observe(time.Since(start).Seconds())

	if err == pgx.ErrNoRows {
		eventsDuplicateTotal.WithLabelValues(source).Inc()
		return StatusDuplicate, nil
	}
	if err != nil {
		eventsFailedTotal.WithLabelValues(source).Inc()
		return StatusRejected, err
	}

	eventsInsertedTotal.WithLabelValues(source).Inc()
	return StatusInserted, nil
}

func nullIfEmpty(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}
