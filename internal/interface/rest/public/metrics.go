package public

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

// Routes, for the route label and the log. A fixed set, so a request can
// never mint a new series, and so that nothing of a request's path or
// query is ever a label.
const (
	routeSearch       = "search"
	routeApplication  = "application"
	routeTLD          = "tld"
	routeOrganisation = "organisation"
	routeRegistrar    = "registrar"
	routeComparison   = "comparison"
	routeUnknown      = "unknown"
)

// metrics are the Explore server's Prometheus series, on their own
// registry, served on the ops port as RDAP's are.
type metrics struct {
	registry *prometheus.Registry

	requests        *prometheus.CounterVec
	requestDuration *prometheus.HistogramVec
	failures        *prometheus.CounterVec
	limited         *prometheus.CounterVec
	ratesDegraded   prometheus.Gauge
	draining        prometheus.Gauge
}

func newMetrics() *metrics {
	m := &metrics{
		registry: prometheus.NewRegistry(),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "explore_requests_total",
			Help: "Requests by route and HTTP status code.",
		}, []string{"route", "code"}),
		requestDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "explore_request_duration_seconds",
			Help:    "Time from request read to response written, by route.",
			Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.2, 0.4, 0.8, 1.6, 3.2, 6.4},
		}, []string{"route"}),
		failures: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "explore_request_failures_total",
			Help: "Requests that failed reading the reference data (answered 500 or 504), by route.",
		}, []string{"route"}),
		limited: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "explore_rate_limited_total",
			Help: "Requests refused (429) because the client's network was over its rate, by the scope that refused: address or aggregate.",
		}, []string{"scope"}),
		ratesDegraded: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "explore_ratelimit_degraded",
			Help: "1 while Redis cannot answer and the node limits clients with its own buckets (fail open).",
		}),
		draining: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "explore_draining",
			Help: "1 while the node is draining for shutdown.",
		}),
	}
	m.registry.MustRegister(
		m.requests, m.requestDuration, m.failures, m.limited, m.ratesDegraded, m.draining,
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	// The series alerts take increase() of start at zero.
	for _, route := range []string{routeSearch, routeApplication, routeTLD, routeOrganisation, routeRegistrar, routeComparison} {
		m.failures.WithLabelValues(route)
	}
	for _, scope := range []string{scopeAddress, scopeAggregate} {
		m.limited.WithLabelValues(scope)
	}
	return m
}
