package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// runRetention runs a loop that, when audit_events total size exceeds maxBytes,
// drops the oldest partitions until size is below maxBytes/2.
func runRetention(ctx context.Context, pool *pgxpool.Pool, maxBytes int64, checkIntervalSec int) {
	if maxBytes <= 0 || checkIntervalSec <= 0 {
		return
	}
	targetBytes := maxBytes / 2
	ticker := time.NewTicker(time.Duration(checkIntervalSec) * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := retentionPass(ctx, pool, maxBytes, targetBytes); err != nil {
				slog.Error("retention pass failed", "err", err)
			}
		}
	}
}

func retentionPass(ctx context.Context, pool *pgxpool.Pool, maxBytes, targetBytes int64) error {
	// List partitions (child tables of audit_events) ordered by name ASC = oldest first.
	rows, err := pool.Query(ctx, `
		SELECT c.relname, pg_total_relation_size(c.oid) AS size
		FROM pg_inherits i
		JOIN pg_class p ON p.oid = i.inhparent
		JOIN pg_class c ON c.oid = i.inhrelid
		WHERE p.relname = 'audit_events'
		ORDER BY c.relname ASC
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	var total int64
	type part struct{ name string; size int64 }
	var parts []part
	for rows.Next() {
		var p part
		if err := rows.Scan(&p.name, &p.size); err != nil {
			return err
		}
		parts = append(parts, p)
		total += p.size
	}
	if err := rows.Err(); err != nil {
		return err
	}

	if total <= maxBytes {
		return nil
	}

	for _, p := range parts {
		if total <= targetBytes {
			break
		}
		// DROP TABLE partition_name
		q := `DROP TABLE IF EXISTS "` + p.name + `"`
		if _, err := pool.Exec(ctx, q); err != nil {
			return err
		}
		slog.Info("retention dropped partition", "partition", p.name, "size_bytes", p.size, "remaining_bytes", total-p.size)
		total -= p.size
	}
	return nil
}
