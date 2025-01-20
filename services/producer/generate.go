package main

import (
	"crypto/rand"
	"fmt"
	mathrand "math/rand"
	"time"

	"github.com/auditlogvisibility/platform/internal/model"
	auditv1 "github.com/auditlogvisibility/platform/proto/audit/v1"
)

var actionTypes = []string{
	"CREATE", "UPDATE", "DELETE", "READ",
	"LOGIN", "LOGOUT", "EXPORT", "PERMISSION_CHANGE",
}

var actionSuffix = map[string]string{
	"CREATE":            "created",
	"UPDATE":            "updated",
	"DELETE":            "deleted",
	"READ":              "read",
	"LOGIN":             "login",
	"LOGOUT":            "logout",
	"EXPORT":            "exported",
	"PERMISSION_CHANGE": "permission_changed",
}

var resourceTypes = []string{"order", "user", "account", "invoice", "product"}

func generateEvent(tenantID, serviceName, env string) *auditv1.EventEnvelope {
	actionType := actionTypes[mathrand.Intn(len(actionTypes))]
	resource := resourceTypes[mathrand.Intn(len(resourceTypes))]

	return &auditv1.EventEnvelope{
		Meta: &auditv1.Meta{
			EventId:    newUUID(),
			TenantId:   tenantID,
			Service:    serviceName,
			Env:        env,
			Schema:     "audit.v1",
			Version:    1,
			OccurredAt: time.Now().UTC().Format(time.RFC3339Nano),
		},
		Actor: &auditv1.Actor{
			Type: "service",
			Id:   serviceName,
		},
		Action: &auditv1.Action{
			Type:   actionType,
			Name:   fmt.Sprintf("%s.%s", resource, actionSuffix[actionType]),
			Result: "SUCCESS",
		},
		Resource: &auditv1.Resource{
			Type: resource,
			Id:   newUUID(),
		},
	}
}

func generateModelEvent(tenantID, serviceName, envName string) *model.EventEnvelope {
	actionType := actionTypes[mathrand.Intn(len(actionTypes))]
	resource := resourceTypes[mathrand.Intn(len(resourceTypes))]
	now := time.Now().UTC().Format(time.RFC3339Nano)
	return &model.EventEnvelope{
		Meta: model.Meta{
			EventId:     newUUID(),
			TenantId:    tenantID,
			Service:     serviceName,
			Env:         envName,
			Schema:      "audit.v1",
			Version:     1,
			OccurredAt:  now,
			PublishedAt: now,
		},
		Actor: model.Actor{
			Type: "service",
			Id:   serviceName,
		},
		Action: model.Action{
			Type:   actionType,
			Name:   fmt.Sprintf("%s.%s", resource, actionSuffix[actionType]),
			Result: "SUCCESS",
		},
		Resource: model.Resource{
			Type: resource,
			Id:   newUUID(),
		},
	}
}

func newUUID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
