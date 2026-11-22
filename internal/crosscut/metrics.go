package crosscut

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// CaseCreated tracks the total number of cases created.
	CaseCreated = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "b221_cases_created_total",
			Help: "Total number of investigation cases created",
		},
		[]string{"tenant", "state"},
	)

	// CaseStateTransitions tracks case state changes.
	CaseStateTransitions = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "b221_case_state_transitions_total",
			Help: "Total number of case state transitions",
		},
		[]string{"tenant", "from_state", "to_state"},
	)

	// AlertsProcessed tracks alerts ingested.
	AlertsProcessed = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "b221_alerts_processed_total",
			Help: "Total number of alerts processed",
		},
		[]string{"tenant", "source", "outcome"},
	)

	// TraceDuration measures time spent tracing funds.
	TraceDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "b221_trace_duration_seconds",
			Help:    "Time spent tracing transaction flows",
			Buckets: prometheus.ExponentialBuckets(0.1, 2, 10), // 0.1s to ~100s
		},
		[]string{"tenant", "hops"},
	)

	// GraphQueryDuration measures graph query performance.
	GraphQueryDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "b221_graph_query_duration_seconds",
			Help:    "Time spent executing graph queries",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"tenant", "query_type"},
	)

	// DatabaseQueryDuration tracks database query performance.
	DatabaseQueryDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "b221_db_query_duration_seconds",
			Help:    "Database query execution time",
			Buckets: prometheus.ExponentialBuckets(0.001, 2, 10), // 1ms to ~1s
		},
		[]string{"operation"},
	)

	// AgentRunsActive tracks active agent executions.
	AgentRunsActive = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "b221_agent_runs_active",
			Help: "Number of active agent runs",
		},
		[]string{"tenant", "agent_kind"},
	)

	// EventStoreSize tracks audit event count per case.
	EventStoreSize = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "b221_event_store_size",
			Help:    "Number of audit events per case",
			Buckets: prometheus.ExponentialBuckets(10, 2, 8), // 10 to ~1280
		},
		[]string{"tenant"},
	)

	// HTTPRequestDuration tracks HTTP request latency.
	HTTPRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "b221_http_request_duration_seconds",
			Help:    "HTTP request latency",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "path", "status"},
	)

	// GRPCRequestDuration tracks gRPC request latency.
	GRPCRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "b221_grpc_request_duration_seconds",
			Help:    "gRPC request latency",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"service", "method", "status"},
	)
)

// RecordCaseCreated increments the case created counter.
func RecordCaseCreated(tenant, state string) {
	CaseCreated.WithLabelValues(tenant, state).Inc()
}

// RecordCaseTransition records a case state change.
func RecordCaseTransition(tenant, fromState, toState string) {
	CaseStateTransitions.WithLabelValues(tenant, fromState, toState).Inc()
}

// RecordAlertProcessed records an alert processing outcome.
func RecordAlertProcessed(tenant, source, outcome string) {
	AlertsProcessed.WithLabelValues(tenant, source, outcome).Inc()
}

// ObserveTraceDuration records a trace execution time.
func ObserveTraceDuration(tenant string, hops int, duration float64) {
	TraceDuration.WithLabelValues(tenant, string(rune(hops+'0'))).Observe(duration)
}

// ObserveGraphQuery records a graph query execution time.
func ObserveGraphQuery(tenant, queryType string, duration float64) {
	GraphQueryDuration.WithLabelValues(tenant, queryType).Observe(duration)
}

// ObserveDatabaseQuery records a database query execution time.
func ObserveDatabaseQuery(operation string, duration float64) {
	DatabaseQueryDuration.WithLabelValues(operation).Observe(duration)
}
