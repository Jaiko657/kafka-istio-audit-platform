package main

import (
	"encoding/base64"
	"fmt"
	"strings"
	"time"
)

type cursorVal struct {
	OccurredAt time.Time
	EventID    string
}

func encodeCursor(c cursorVal) string {
	s := c.OccurredAt.UTC().Format(time.RFC3339Nano) + "|" + c.EventID
	return base64.StdEncoding.EncodeToString([]byte(s))
}

func decodeCursor(s string) (*cursorVal, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	parts := strings.SplitN(string(b), "|", 2)
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid cursor")
	}
	t, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return nil, fmt.Errorf("invalid cursor timestamp: %w", err)
	}
	return &cursorVal{OccurredAt: t, EventID: parts[1]}, nil
}
