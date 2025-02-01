package main

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	eventsReceivedTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ingestor_events_received_total",
		Help: "Total events received by the ingestor.",
	}, []string{"source"})

	eventsInsertedTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ingestor_events_inserted_total",
		Help: "Total events successfully inserted into Postgres.",
	}, []string{"source"})

	eventsDuplicateTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ingestor_events_duplicate_total",
		Help: "Total duplicate events deduplicated.",
	}, []string{"source"})

	eventsRejectedTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ingestor_events_rejected_total",
		Help: "Total events rejected due to validation failure.",
	}, []string{"source"})

	eventsFailedTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ingestor_events_failed_total",
		Help: "Total events that failed due to transient errors.",
	}, []string{"source"})

	dbWriteDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "ingestor_db_write_duration_seconds",
		Help:    "Latency of DB writes for audit event inserts.",
		Buckets: []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1},
	}, []string{"source"})
)
