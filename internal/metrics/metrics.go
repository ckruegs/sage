// Package metrics defines Prometheus metrics for the Sage server.
// All metrics are registered automatically via promauto on package import —
// no explicit Init or Register call is needed.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// HTTPRequestsTotal counts all HTTP requests by method, path, and status code.
	HTTPRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "sage_http_requests_total",
			Help: "Total number of HTTP requests",
		},
		[]string{"method", "path", "status"},
	)

	// HTTPRequestDuration tracks HTTP request latency by method and path.
	HTTPRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "sage_http_request_duration_seconds",
			Help:    "HTTP request duration in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "path"},
	)

	// ScansTotal counts completed certificate scans by org and status (success/failed).
	ScansTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "sage_scans_total",
			Help: "Total number of certificate scans",
		},
		[]string{"org_id", "status"},
	)

	// ScanDuration tracks how long individual certificate scans take.
	ScanDuration = promauto.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "sage_scan_duration_seconds",
			Help:    "Certificate scan duration in seconds",
			Buckets: prometheus.DefBuckets,
		},
	)

	// CertificatesExpired is a gauge of the current number of expired certificates.
	CertificatesExpired = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "sage_certificates_expired_total",
			Help: "Total number of expired certificates",
		},
	)

	// CertificatesExpiringSoon is a gauge of certificates expiring within 30 days.
	CertificatesExpiringSoon = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "sage_certificates_expiring_soon_total",
			Help: "Total number of certificates expiring within 30 days",
		},
	)

	// WebSocketConnections is a gauge of currently active WebSocket connections.
	WebSocketConnections = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "sage_websocket_connections_active",
			Help: "Number of active WebSocket connections",
		},
	)

	// LoginAttemptsTotal counts login attempts by status (success/failed).
	LoginAttemptsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "sage_login_attempts_total",
			Help: "Total number of login attempts",
		},
		[]string{"status"},
	)
)