package main

import (
	"context"
	"os"
	"testing"

	"github.com/auditlogvisibility/platform/internal/db"
	"github.com/auditlogvisibility/platform/internal/model"
)

func TestProcessEvent_Integration(t *testing.T) {
	if os.Getenv("DB_HOST") == "" && os.Getenv("CI") == "" {
		t.Skip("DB_HOST not set, skipping integration test")
	}
	ctx := context.Background()
	pool, err := db.NewPoolFromEnv(ctx)
	if err != nil {
		t.Skipf("cannot connect to postgres: %v", err)
	}
	defer pool.Close()
	e := &model.EventEnvelope{
		Meta: model.Meta{
			EventId:    "5a49e7de-7d64-4b62-8e0c-4d0f08c2d314",
			TenantId:   "tnt_test",
			Service:    "test",
			Env:        "dev",
			Schema:     "audit.v1",
			Version:    1,
			OccurredAt: "2026-02-18T10:12:03.123Z",
		},
		Action: model.Action{Type: "CREATE", Name: "test.created"},
	}
	st, err := ProcessEvent(ctx, pool, e, "test")
	if err != nil {
		t.Fatalf("ProcessEvent: %v", err)
	}
	if st != StatusInserted {
		t.Fatalf("expected inserted, got %v", st)
	}
	st2, err := ProcessEvent(ctx, pool, e, "test")
	if err != nil {
		t.Fatalf("ProcessEvent duplicate: %v", err)
	}
	if st2 != StatusDuplicate {
		t.Fatalf("expected duplicate, got %v", st2)
	}
}
