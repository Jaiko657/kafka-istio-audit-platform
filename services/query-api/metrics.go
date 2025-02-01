package main

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	queryRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "query_api_requests_total",
		Help: "Total HTTP requests handled by the query API.",
	}, []string{"endpoint", "status_code"})

	queryDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "query_api_request_duration_seconds",
		Help:    "Query API request duration in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{"endpoint"})
)
