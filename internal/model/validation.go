package model

import (
	"fmt"
	"net"
	"regexp"
	"time"
)

var uuidRegex = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func Validate(e *EventEnvelope) error {
	if e == nil {
		return fmt.Errorf("envelope is nil")
	}
	if e.Meta.EventId == "" {
		return fmt.Errorf("meta.event_id required")
	}
	if !uuidRegex.MatchString(e.Meta.EventId) {
		return fmt.Errorf("meta.event_id must be valid UUID")
	}
	if e.Meta.TenantId == "" {
		return fmt.Errorf("meta.tenant_id required")
	}
	if e.Meta.Service == "" {
		return fmt.Errorf("meta.service required")
	}
	if e.Meta.Env == "" {
		return fmt.Errorf("meta.env required")
	}
	if e.Meta.Schema == "" {
		return fmt.Errorf("meta.schema required")
	}
	if e.Meta.Version < 1 {
		return fmt.Errorf("meta.version required")
	}
	if e.Meta.Schema != "audit.v1" || e.Meta.Version != 1 {
		return fmt.Errorf("unsupported schema/version: %s v%d", e.Meta.Schema, e.Meta.Version)
	}
	if e.Meta.OccurredAt == "" {
		return fmt.Errorf("meta.occurred_at required")
	}
	if _, err := time.Parse(time.RFC3339Nano, e.Meta.OccurredAt); err != nil {
		if _, err := time.Parse(time.RFC3339, e.Meta.OccurredAt); err != nil {
			return fmt.Errorf("meta.occurred_at must be RFC3339: %w", err)
		}
	}
	if e.Action.Type == "" {
		return fmt.Errorf("action.type required")
	}
	if !ActionTypes[e.Action.Type] {
		return fmt.Errorf("invalid action.type: %s", e.Action.Type)
	}
	if e.Action.Name == "" {
		return fmt.Errorf("action.name required")
	}
	if e.Actor.Type != "" && !ActorTypes[e.Actor.Type] {
		return fmt.Errorf("invalid actor.type: %s", e.Actor.Type)
	}
	if e.Action.Result != "" && !ActionResults[e.Action.Result] {
		return fmt.Errorf("invalid action.result: %s", e.Action.Result)
	}
	if e.Actor.Ip != "" {
		if net.ParseIP(e.Actor.Ip) == nil {
			return fmt.Errorf("actor.ip must be valid IP")
		}
	}
	return nil
}

func Normalize(e *EventEnvelope) {
	if e.Meta.PublishedAt == "" {
		e.Meta.PublishedAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if e.Action.Result == "" {
		e.Action.Result = "SUCCESS"
	}
}
