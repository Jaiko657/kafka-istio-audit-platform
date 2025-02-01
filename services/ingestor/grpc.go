package main

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/auditlogvisibility/platform/internal/model"
	auditv1 "github.com/auditlogvisibility/platform/proto/audit/v1"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ingestServer struct {
	auditv1.UnimplementedAuditIngestorServer
	pool *pgxpool.Pool
}

func (s *ingestServer) IngestEvent(ctx context.Context, req *auditv1.EventEnvelope) (*auditv1.IngestResponse, error) {
	e, err := protoToModel(req)
	if err != nil {
		return &auditv1.IngestResponse{
			EventId: req.GetMeta().GetEventId(),
			Status:  auditv1.IngestStatus_REJECTED,
			Message: err.Error(),
		}, nil
	}

	st, err := ProcessEvent(ctx, s.pool, e, "grpc")
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	slog.Info("grpc ingest", "status", ingestStatusString(st), "event_id", e.Meta.EventId)

	resp := &auditv1.IngestResponse{EventId: e.Meta.EventId}
	switch st {
	case StatusInserted:
		resp.Status = auditv1.IngestStatus_INSERTED
	case StatusDuplicate:
		resp.Status = auditv1.IngestStatus_DUPLICATE
	case StatusRejected:
		resp.Status = auditv1.IngestStatus_REJECTED
	}
	return resp, nil
}

func (s *ingestServer) IngestBatch(ctx context.Context, req *auditv1.BatchRequest) (*auditv1.BatchResponse, error) {
	var inserted, duplicates, rejected int32
	for _, p := range req.GetEvents() {
		e, err := protoToModel(p)
		if err != nil {
			rejected++
			continue
		}
		st, err := ProcessEvent(ctx, s.pool, e, "grpc")
		if err != nil {
			rejected++
			continue
		}
		switch st {
		case StatusInserted:
			inserted++
		case StatusDuplicate:
			duplicates++
		case StatusRejected:
			rejected++
		}
	}
	slog.Info("grpc batch", "inserted", inserted, "duplicates", duplicates, "rejected", rejected)
	return &auditv1.BatchResponse{
		Inserted:   inserted,
		Duplicates: duplicates,
		Rejected:   rejected,
	}, nil
}

func protoToModel(p *auditv1.EventEnvelope) (*model.EventEnvelope, error) {
	if p == nil || p.Meta == nil || p.Action == nil {
		return nil, status.Error(codes.InvalidArgument, "missing required fields")
	}
	m := &model.EventEnvelope{
		Meta: model.Meta{
			EventId:       p.Meta.EventId,
			TenantId:      p.Meta.TenantId,
			Service:       p.Meta.Service,
			Env:           p.Meta.Env,
			Schema:        p.Meta.Schema,
			Version:       int(p.Meta.Version),
			OccurredAt:    p.Meta.OccurredAt,
			PublishedAt:   p.Meta.PublishedAt,
			TraceId:       p.Meta.TraceId,
			SpanId:        p.Meta.SpanId,
			CorrelationId: p.Meta.CorrelationId,
		},
		Action: model.Action{
			Type:   p.Action.Type,
			Name:   p.Action.Name,
			Result: p.Action.Result,
			Reason: p.Action.Reason,
		},
	}
	if p.Actor != nil {
		m.Actor = model.Actor{
			Type:      p.Actor.Type,
			Id:        p.Actor.Id,
			Ip:        p.Actor.Ip,
			UserAgent: p.Actor.UserAgent,
		}
	}
	if p.Resource != nil {
		m.Resource = model.Resource{
			Type:       p.Resource.Type,
			Id:         p.Resource.Id,
			ParentType: p.Resource.ParentType,
			ParentId:   p.Resource.ParentId,
		}
	}
	if p.Context != nil {
		m.Context = model.Context{
			Region:     p.Context.Region,
			Tags:       p.Context.Tags,
			Attributes: p.Context.Attributes,
		}
	}
	if p.Data != nil {
		var before, after map[string]interface{}
		if p.Data.BeforeJson != "" {
			json.Unmarshal([]byte(p.Data.BeforeJson), &before)
		}
		if p.Data.AfterJson != "" {
			json.Unmarshal([]byte(p.Data.AfterJson), &after)
		}
		m.Data = model.Data{Before: before, After: after}
	}
	return m, nil
}
