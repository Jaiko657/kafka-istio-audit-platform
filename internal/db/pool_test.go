package db

import (
	"context"
	"strings"
	"testing"
)

func TestNewPoolFromEnv(t *testing.T) {
	ctx := context.Background()
	_, err := NewPoolFromEnv(ctx)
	if err != nil {
		msg := err.Error()
		if !strings.Contains(msg, "connection refused") && !strings.Contains(msg, "connect") {
			t.Errorf("unexpected error: %v", err)
		}
	}
}
