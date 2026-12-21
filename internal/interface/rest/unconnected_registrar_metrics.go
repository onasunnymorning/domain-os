package rest

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
)

// UnconnectedRegistrarCollector serves, as Prometheus metrics on the admin
// API, where the registrars that are not connected stand (ADR 0028,
// decision 5): which are held, and how deep their poll queues are. Each
// scrape reads the database, so the metrics say what is stored and not
// what one process last did. They are for monitoring only (INV-01): the
// record of a hold or a warning is its event. The alerts in
// prometheus/rules/registrar.rules.yml are on these.
type UnconnectedRegistrarCollector struct {
	svc     interfaces.UnconnectedRegistrarService
	timeout time.Duration

	held       *prometheus.Desc
	heldDoms   *prometheus.Desc
	pollDepth  *prometheus.Desc
	pollWarn   *prometheus.Desc
	readErrors *prometheus.Desc
	errs       atomic.Int64
}

// NewUnconnectedRegistrarCollector builds the collector; register it on
// the registry the admin API serves.
func NewUnconnectedRegistrarCollector(svc interfaces.UnconnectedRegistrarService) *UnconnectedRegistrarCollector {
	return &UnconnectedRegistrarCollector{
		svc:     svc,
		timeout: 5 * time.Second,
		held: prometheus.NewDesc("registrar_auto_renew_held",
			"1 for a registrar that is not connected and has passed an auto-renew bound: its domains are neither renewed nor expired. No series for a registrar that is not held.", []string{"clid"}, nil),
		heldDoms: prometheus.NewDesc("registrar_auto_renew_held_domains",
			"Domains past their expiry date that wait on a held registrar. No series for a registrar that is not held.", []string{"clid"}, nil),
		pollDepth: prometheus.NewDesc("registrar_unconnected_poll_queue_depth",
			"Poll messages waiting for a registrar that is not connected. No series for a registrar with none.", []string{"clid"}, nil),
		pollWarn: prometheus.NewDesc("registrar_unconnected_poll_queue_warning_threshold",
			"The number of waiting poll messages at which a registrar that is not connected is reported.", nil, nil),
		readErrors: prometheus.NewDesc("registrar_unconnected_read_errors_total",
			"Scrapes on which the standing of registrars that are not connected could not be read.", nil, nil),
	}
}

// Describe implements prometheus.Collector.
func (c *UnconnectedRegistrarCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.held
	ch <- c.heldDoms
	ch <- c.pollDepth
	ch <- c.pollWarn
	ch <- c.readErrors
}

// Collect implements prometheus.Collector.
func (c *UnconnectedRegistrarCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	standing, err := c.svc.Standing(ctx)
	if err != nil {
		// The series are left out rather than read as "nothing held":
		// they go stale, and the error counter says why.
		ch <- prometheus.MustNewConstMetric(c.readErrors, prometheus.CounterValue, float64(c.errs.Add(1)))
		return
	}
	ch <- prometheus.MustNewConstMetric(c.readErrors, prometheus.CounterValue, float64(c.errs.Load()))
	ch <- prometheus.MustNewConstMetric(c.pollWarn, prometheus.GaugeValue, float64(standing.PollQueueWarning))
	for _, h := range standing.Held {
		ch <- prometheus.MustNewConstMetric(c.held, prometheus.GaugeValue, 1, h.ClID)
		ch <- prometheus.MustNewConstMetric(c.heldDoms, prometheus.GaugeValue, float64(h.ExpiredDomains), h.ClID)
	}
	for _, q := range standing.PollQueues {
		ch <- prometheus.MustNewConstMetric(c.pollDepth, prometheus.GaugeValue, float64(q.Depth), q.ClID)
	}
}
