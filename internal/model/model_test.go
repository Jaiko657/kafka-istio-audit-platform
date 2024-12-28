package model

import (
	"encoding/json"
	"testing"
)

func TestValidate_Valid(t *testing.T) {
	e := &EventEnvelope{
		Meta: Meta{
			EventId:    "5a49e7de-7d64-4b62-8e0c-4d0f08c2d314",
			TenantId:   "tnt_123",
			Service:    "orders",
			Env:        "dev",
			Schema:     "audit.v1",
			Version:    1,
			OccurredAt: "2026-02-18T10:12:03.123Z",
		},
		Action: Action{Type: "CREATE", Name: "order.created"},
	}
	if err := Validate(e); err != nil {
		t.Fatalf("expected valid: %v", err)
	}
}

func TestValidate_MissingEventId(t *testing.T) {
	e := &EventEnvelope{
		Meta: Meta{TenantId: "tnt", Service: "svc", Env: "dev", Schema: "audit.v1", Version: 1, OccurredAt: "2026-02-18T10:12:03Z"},
		Action: Action{Type: "CREATE", Name: "test"},
	}
	if err := Validate(e); err == nil {
		t.Fatal("expected error for missing event_id")
	}
}

func TestValidate_InvalidUUID(t *testing.T) {
	e := &EventEnvelope{
		Meta: Meta{
			EventId:    "not-a-uuid",
			TenantId:   "tnt",
			Service:    "svc",
			Env:        "dev",
			Schema:     "audit.v1",
			Version:    1,
			OccurredAt: "2026-02-18T10:12:03Z",
		},
		Action: Action{Type: "CREATE", Name: "test"},
	}
	if err := Validate(e); err == nil {
		t.Fatal("expected error for invalid UUID")
	}
}

func TestValidate_InvalidActionType(t *testing.T) {
	e := &EventEnvelope{
		Meta: Meta{
			EventId:    "5a49e7de-7d64-4b62-8e0c-4d0f08c2d314",
			TenantId:   "tnt",
			Service:    "svc",
			Env:        "dev",
			Schema:     "audit.v1",
			Version:    1,
			OccurredAt: "2026-02-18T10:12:03Z",
		},
		Action: Action{Type: "INVALID", Name: "test"},
	}
	if err := Validate(e); err == nil {
		t.Fatal("expected error for invalid action type")
	}
}

func TestNormalize(t *testing.T) {
	e := &EventEnvelope{
		Meta:   Meta{PublishedAt: ""},
		Action: Action{Result: ""},
	}
	Normalize(e)
	if e.Meta.PublishedAt == "" {
		t.Error("expected published_at to be set")
	}
	if e.Action.Result != "SUCCESS" {
		t.Errorf("expected result SUCCESS, got %s", e.Action.Result)
	}
}

func TestJSONMarshalUnmarshal(t *testing.T) {
	e := &EventEnvelope{
		Meta: Meta{
			EventId:    "5a49e7de-7d64-4b62-8e0c-4d0f08c2d314",
			TenantId:   "tnt_123",
			Service:    "orders",
			Env:        "dev",
			Schema:     "audit.v1",
			Version:    1,
			OccurredAt: "2026-02-18T10:12:03.123Z",
		},
		Action: Action{Type: "CREATE", Name: "order.created", Result: "SUCCESS"},
	}
	b, err := json.Marshal(e)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out EventEnvelope
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out.Meta.EventId != e.Meta.EventId {
		t.Errorf("event_id mismatch: %s != %s", out.Meta.EventId, e.Meta.EventId)
	}
}
