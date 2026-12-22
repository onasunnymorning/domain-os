// Package public is the adapter of Explore's public binary (ADR 0029, "The
// public read service"): six read-only routes under /public/v1/explore,
// served without a token. It is not part of the admin API and shares
// nothing with it: no middleware, no listener, no route group.
package public

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/internal/config"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/tlsconfig"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// Prefix is where every route is served.
const Prefix = "/public/v1/explore"

// RateLimiter takes tokens from several buckets at once, or from none. The
// shared limiter (internal/infrastructure/ratelimit) is one, failing open
// to the node when Redis cannot answer (ADR 0022).
type RateLimiter interface {
	Take(ctx context.Context, buckets []entities.EPPRateBucket, cost int, maxWait time.Duration) (entities.EPPRateTake, error)
}

// Options are what the server is built from.
type Options struct {
	Config config.Explore
	// Explore reads the reference data. Required.
	Explore interfaces.ExploreService
	Logger  *slog.Logger
	// Limiter limits clients by network. Nil limits no one: local
	// development and tests only.
	Limiter RateLimiter
}

// Server is Explore's public HTTP server, with health, readiness and
// metrics on a separate ops handler.
type Server struct {
	cfg     config.Explore
	explore interfaces.ExploreService
	logger  *slog.Logger
	metrics *metrics
	limiter RateLimiter
	origins map[string]bool
	http    *http.Server

	startOnce sync.Once
	serving   atomic.Bool
	draining  atomic.Bool
}

// NewServer builds a server.
func NewServer(opts Options) (*Server, error) {
	if opts.Explore == nil {
		return nil, errors.New("explore: the Explore service is required")
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	s := &Server{
		cfg: opts.Config, explore: opts.Explore, logger: opts.Logger, metrics: newMetrics(), limiter: opts.Limiter,
		origins: make(map[string]bool, len(opts.Config.AllowedOrigins)),
	}
	for _, origin := range opts.Config.AllowedOrigins {
		s.origins[origin] = true
	}
	s.http = &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: s.cfg.Timeouts.Read,
		ReadTimeout:       s.cfg.Timeouts.Read,
		WriteTimeout:      s.cfg.Timeouts.Write,
		IdleTimeout:       s.cfg.Timeouts.Idle,
		MaxHeaderBytes:    16 << 10,
		// Malformed requests from the internet are routine; they are not
		// errors of this server.
		ErrorLog: slog.NewLogLogger(s.logger.Handler(), slog.LevelDebug),
	}
	return s, nil
}

// Serve answers on l until Shutdown. With PROXY protocol enabled, l must
// be the listener the load balancer connects to.
func (s *Server) Serve(l net.Listener) error {
	started := false
	s.startOnce.Do(func() { started = true })
	if !started {
		return errors.New("explore: Serve called more than once")
	}
	if s.cfg.Proxy.Enabled {
		pl, err := tlsconfig.ProxyListener(l, s.cfg.Proxy.TrustedCIDRs, s.cfg.Timeouts.Read)
		if err != nil {
			return fmt.Errorf("explore PROXY protocol listener: %w", err)
		}
		l = pl
	}
	s.logger.Info("Explore server listening", "addr", l.Addr().String(), "proxy_protocol", s.cfg.Proxy.Enabled, "rate_limited", s.limiter != nil)
	if s.limiter == nil {
		s.logger.Warn("Explore server has no rate limiter; clients are not limited (local development only)")
	}
	s.serving.Store(true)
	err := s.http.Serve(l)
	s.serving.Store(false)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Shutdown drains the server: readiness turns 503 so the load balancer
// stops sending, and requests in flight finish until ctx is done.
func (s *Server) Shutdown(ctx context.Context) error {
	s.draining.Store(true)
	s.metrics.draining.Set(1)
	return s.http.Shutdown(ctx)
}

// Ready reports whether the node should receive traffic.
func (s *Server) Ready() bool {
	return s.serving.Load() && !s.draining.Load()
}

// OpsHandler serves /healthz, /readyz and /metrics. It belongs on a port
// that is never exposed publicly.
func (s *Server) OpsHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		if !s.Ready() {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ready\n"))
	})
	mux.Handle("/metrics", promhttp.HandlerFor(s.metrics.registry, promhttp.HandlerOpts{}))
	return mux
}

// ReportRatesDegraded records whether the limiter has fallen back to the
// node's own buckets because Redis cannot answer.
func (s *Server) ReportRatesDegraded(degraded bool) {
	v := 0.0
	if degraded {
		v = 1
	}
	s.metrics.ratesDegraded.Set(v)
}

// endpoint answers one route: the body of a 200, or an error.
type endpoint func(r *http.Request) (any, error)

// Handler is the public API: the six routes, and a 404 for anything else.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle(Prefix+"/search", s.route(routeSearch, s.search))
	mux.Handle(Prefix+"/applications/{id}", s.route(routeApplication, s.application))
	mux.Handle(Prefix+"/tlds/{name}", s.route(routeTLD, s.tld))
	mux.Handle(Prefix+"/organisations/{slug}", s.route(routeOrganisation, s.organisation))
	mux.Handle(Prefix+"/registrars/{ianaId}", s.route(routeRegistrar, s.registrar))
	mux.Handle(Prefix+"/comparison", s.route(routeComparison, s.comparison))
	mux.Handle("/", s.route(routeUnknown, func(*http.Request) (any, error) {
		return nil, fmt.Errorf("%w: no such route", entities.ErrExploreNotFound)
	}))
	return mux
}

// route wraps an endpoint with everything every request gets: the rate
// limit, the method check, a deadline, the headers, the metrics and the one
// log line. name is one of a fixed set, so a request can never mint a
// metric series.
//
// The log line and the metrics carry the route's name, the status and the
// time taken, and nothing of the request itself: not its path, not its
// query, not the client's address. What a visitor searched for is
// therefore in no log, metric or trace of this process (ADR 0029).
func (s *Server) route(name string, serve endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			took := time.Since(start)
			s.metrics.requests.WithLabelValues(name, strconv.Itoa(rec.status)).Inc()
			s.metrics.requestDuration.WithLabelValues(name).Observe(took.Seconds())
			s.logger.Info("explore request", "route", name, "method", safeMethod(r.Method), "status", rec.status, "duration_ms", took.Milliseconds())
		}()

		h := rec.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		// The answer differs by Origin whenever any origin is allowed, and
		// it says so on every response, with or without the header: a
		// shared cache that kept an answer to a request without one would
		// otherwise serve it, without the CORS header, to a browser.
		if len(s.origins) > 0 {
			h.Add("Vary", "Origin")
			if origin := r.Header.Get("Origin"); s.origins[origin] {
				h.Set("Access-Control-Allow-Origin", origin)
			}
		}
		// The limit comes before everything else, so that a refused method
		// costs a network its tokens as an answered request does.
		if !s.admit(rec, r) {
			return
		}
		switch r.Method {
		case http.MethodGet, http.MethodHead:
		case http.MethodOptions:
			h.Set("Access-Control-Allow-Methods", "GET, HEAD")
			h.Set("Access-Control-Max-Age", "600")
			rec.WriteHeader(http.StatusNoContent)
			return
		default:
			h.Set("Allow", "GET, HEAD")
			s.fail(rec, http.StatusMethodNotAllowed, "method_not_allowed", "Explore is read-only: only GET and HEAD are served")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), s.deadline())
		defer cancel()
		body, err := serve(r.WithContext(ctx))
		if err != nil {
			s.failWith(rec, name, err)
			return
		}
		// A search is in the URL, so its answer is cached nowhere: a
		// shared cache would keep what was typed as its key.
		if name == routeSearch {
			h.Set("Cache-Control", "no-store")
		} else {
			h.Set("Cache-Control", "public, max-age="+strconv.Itoa(int(s.cfg.CacheMaxAge.Seconds())))
		}
		writeJSON(rec, http.StatusOK, body)
	})
}

// safeMethod is the request's method if it is one this server knows, so
// that nothing a client sends is logged as it came.
func safeMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return method
	}
	return "OTHER"
}

// deadline is how long a request's reads may take: three quarters of the
// write timeout, leaving the rest to answer.
func (s *Server) deadline() time.Duration {
	if d := s.cfg.Timeouts.Write; d > 0 {
		return d * 3 / 4
	}
	return 10 * time.Second
}

// failWith answers an error from the service.
func (s *Server) failWith(w http.ResponseWriter, route string, err error) {
	switch {
	case errors.Is(err, entities.ErrExploreNotFound):
		s.fail(w, http.StatusNotFound, "not_found", "Explore has nothing by that identifier")
	case errors.Is(err, entities.ErrExploreSearchInvalid):
		s.fail(w, http.StatusBadRequest, "invalid_search", fmt.Sprintf("a search has %d to %d characters", entities.ExploreSearchMinRunes, entities.ExploreSearchMaxRunes))
	case errors.Is(err, entities.ErrExploreSelectionInvalid):
		s.fail(w, http.StatusBadRequest, "invalid_selection", fmt.Sprintf("tlds names one to %d TLDs, separated by commas", entities.ExploreSelectionMax))
	case errors.Is(err, entities.ErrReportMonthInvalid):
		s.fail(w, http.StatusBadRequest, "invalid_month", "month is written YYYY-MM")
	case errors.Is(err, errBadRequest):
		s.fail(w, http.StatusBadRequest, "invalid_request", strings.TrimPrefix(err.Error(), errBadRequest.Error()+": "))
	case errors.Is(err, context.Canceled):
		// The client went away; nobody reads this, and it is no failure
		// of the node.
		s.fail(w, http.StatusGatewayTimeout, "timeout", "the request was abandoned")
	case errors.Is(err, context.DeadlineExceeded):
		s.metrics.failures.WithLabelValues(route).Inc()
		s.fail(w, http.StatusGatewayTimeout, "timeout", "the answer took too long")
	default:
		s.metrics.failures.WithLabelValues(route).Inc()
		// The error of a search may quote what was searched for (a
		// database error can repeat a value), so it is not logged.
		if route == routeSearch {
			s.logger.Error("explore request failed", "route", route)
		} else {
			s.logger.Error("explore request failed", "route", route, "error", err)
		}
		s.fail(w, http.StatusInternalServerError, "internal", "the request could not be answered")
	}
}

// fail writes an error. An error is never cached.
func (s *Server) fail(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, status, errorResponse{Error: errorDTO{Code: code, Message: message}})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// Scopes of a refusal, for the metric and the message.
const (
	scopeAddress   = "address"
	scopeAggregate = "aggregate"
)

// clientAddr is the request's client address: the peer, or, behind a load
// balancer with PROXY protocol, the client it names.
func clientAddr(r *http.Request) (netip.Addr, bool) {
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}, false
	}
	return ap.Addr().Unmap(), true
}

// admit takes the request's token from its network's buckets (ADR 0022
// decision 3: IPv4 by /32 and /24, IPv6 by /64 and /48). It answers 429
// with Retry-After, never 503, and returns false when the client is over a
// limit. A limiter that cannot answer admits: the shared limiter has
// already fallen back to the node's own buckets by then.
func (s *Server) admit(w http.ResponseWriter, r *http.Request) bool {
	if s.limiter == nil {
		return true
	}
	addr, known := clientAddr(r)
	if !known {
		return true
	}
	address, aggregate := entities.RDAPAddressBuckets(addr)
	rates := s.cfg.Rates
	buckets := []entities.EPPRateBucket{
		{Key: "addr:" + address.String(), Rate: entities.EPPRate{PerSecond: rates.PerAddress.PerSecond, Burst: rates.PerAddress.Burst}},
		{Key: "agg:" + aggregate.String(), Rate: entities.EPPRate{PerSecond: rates.PerAggregate.PerSecond, Burst: rates.PerAggregate.Burst}},
	}
	// A client that disconnects must not look like a Redis outage to the
	// fail-open breaker, so the call does not inherit the request's
	// cancellation; the shared limiter bounds it with its own timeout.
	res, err := s.limiter.Take(context.WithoutCancel(r.Context()), buckets, 1, 0)
	if err != nil || res.Taken {
		return true
	}
	scope := scopeAddress
	if res.Limiting == 1 {
		scope = scopeAggregate
	}
	s.metrics.limited.WithLabelValues(scope).Inc()
	retry := max(int(math.Ceil(res.Wait.Seconds())), 1)
	w.Header().Set("Retry-After", strconv.Itoa(retry))
	s.fail(w, http.StatusTooManyRequests, "rate_limited", fmt.Sprintf("rate limit exceeded; retry after %ds", retry))
	return false
}

// statusRecorder keeps the status a handler wrote, for metrics and the log.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}
