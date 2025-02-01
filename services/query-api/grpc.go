package main

import (
	"context"
	"log/slog"
	"time"

	auditv1 "github.com/auditlogvisibility/platform/proto/audit/v1"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type queryServer struct {
	auditv1.UnimplementedAuditQueryServer
	pool *pgxpool.Pool
}

func eventItemToProto(it *EventItem) *auditv1.EventItem {
	if it == nil {
		return nil
	}
	return &auditv1.EventItem{
		TenantId:     it.TenantID,
		EventId:      it.EventID,
		OccurredAt:   it.OccurredAt.UTC().Format(time.RFC3339),
		Service:      it.Service,
		ActionName:   it.ActionName,
		ActionType:   it.ActionType,
		Result:       it.Result,
		ActorId:      it.ActorID,
		ResourceType: it.ResourceType,
		ResourceId:   it.ResourceID,
		Payload:      it.Payload,
	}
}

func (s *queryServer) ListEvents(ctx context.Context, req *auditv1.ListEventsRequest) (*auditv1.ListEventsResponse, error) {
	if req.GetTenantId() == "" || req.GetStart() == "" || req.GetEnd() == "" {
		return nil, status.Error(codes.InvalidArgument, "tenant_id, start, and end are required")
	}
	start, err := time.Parse(time.RFC3339, req.GetStart())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "start must be RFC3339")
	}
	end, err := time.Parse(time.RFC3339, req.GetEnd())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "end must be RFC3339")
	}

	limit := int(req.GetLimit())
	if limit <= 0 {
		limit = 50
	}

	filters := ListEventsFilters{
		Service:      req.GetService(),
		ActionName:   req.GetActionName(),
		ActionType:   req.GetActionType(),
		Result:       req.GetResult(),
		ActorID:      req.GetActorId(),
		ActorType:    req.GetActorType(),
		ResourceType: req.GetResourceType(),
		ResourceID:   req.GetResourceId(),
	}

	items, nextCursor, err := ListEvents(ctx, s.pool, req.GetTenantId(), start, end, limit, req.GetCursor(), filters)
	if err != nil {
		slog.Error("ListEvents query failed", "err", err, "tenant_id", req.GetTenantId())
		return nil, status.Error(codes.Internal, "query failed")
	}

	out := make([]*auditv1.EventItem, 0, len(items))
	for i := range items {
		out = append(out, eventItemToProto(&items[i]))
	}
	resp := &auditv1.ListEventsResponse{Items: out}
	if nextCursor != nil {
		resp.NextCursor = *nextCursor
	}
	return resp, nil
}

func (s *queryServer) GetEvent(ctx context.Context, req *auditv1.GetEventRequest) (*auditv1.GetEventResponse, error) {
	if req.GetTenantId() == "" || req.GetEventId() == "" {
		return nil, status.Error(codes.InvalidArgument, "tenant_id and event_id are required")
	}
	it, err := GetEvent(ctx, s.pool, req.GetTenantId(), req.GetEventId())
	if err != nil {
		slog.Error("GetEvent query failed", "err", err, "tenant_id", req.GetTenantId(), "event_id", req.GetEventId())
		return nil, status.Error(codes.Internal, "query failed")
	}
	if it == nil {
		return nil, status.Error(codes.NotFound, "event not found")
	}
	return &auditv1.GetEventResponse{Event: eventItemToProto(it)}, nil
}

func (s *queryServer) GetSummary(ctx context.Context, req *auditv1.GetSummaryRequest) (*auditv1.GetSummaryResponse, error) {
	if req.GetTenantId() == "" || req.GetStart() == "" || req.GetEnd() == "" {
		return nil, status.Error(codes.InvalidArgument, "tenant_id, start, and end are required")
	}
	start, err := time.Parse(time.RFC3339, req.GetStart())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "start must be RFC3339")
	}
	end, err := time.Parse(time.RFC3339, req.GetEnd())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "end must be RFC3339")
	}

	tenantID := req.GetTenantId()
	var total int32
	byService := make(map[string]int32)

	err = withTenantCtx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx,
			`SELECT COUNT(*) FROM audit_events WHERE tenant_id = $1 AND occurred_at >= $2 AND occurred_at <= $3`,
			tenantID, start, end,
		).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx,
			`SELECT service, COUNT(*) FROM audit_events WHERE tenant_id = $1 AND occurred_at >= $2 AND occurred_at <= $3 GROUP BY service`,
			tenantID, start, end,
		)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var svc string
			var n int32
			if err := rows.Scan(&svc, &n); err != nil {
				return err
			}
			if svc == "" {
				svc = "_unknown"
			}
			byService[svc] = n
		}
		return rows.Err()
	})
	if err != nil {
		slog.Error("GetSummary query failed", "err", err, "tenant_id", tenantID)
		return nil, status.Error(codes.Internal, "query failed")
	}

	return &auditv1.GetSummaryResponse{
		TotalEvents: total,
		ByService:   byService,
		Start:       req.GetStart(),
		End:         req.GetEnd(),
	}, nil
}
