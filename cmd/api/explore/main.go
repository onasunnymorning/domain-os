// Command explore runs Explore's public, read-only API (ADR 0029, "The
// public read service"). It is the composition root only: configuration is
// read here (INV-17) and everything else lives in
// internal/interface/rest/public. It takes no token, writes nothing, and
// is not the admin API: none of that API's routes are served here.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/onasunnymorning/domain-os/internal/application/services"
	"github.com/onasunnymorning/domain-os/internal/buildinfo"
	"github.com/onasunnymorning/domain-os/internal/config"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/ratelimit"
	"github.com/onasunnymorning/domain-os/internal/interface/rest/public"
)

func main() {
	cfg, err := config.LoadExplore()
	if err != nil {
		slog.Error("Explore server configuration is invalid", "error", err)
		os.Exit(1)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	logger.Info("Explore server starting", "version", buildinfo.Version, "git_sha", buildinfo.GitSHA)

	if err := run(cfg, logger); err != nil {
		logger.Error("Explore server stopped", "error", err)
		os.Exit(1)
	}
}

func run(cfg config.Explore, logger *slog.Logger) error {
	// Read-only: an existing database, never created or migrated here, on
	// credentials that need SELECT on the reference tables and nothing
	// else. A bounded pool, so a flood of requests cannot crowd out the
	// API, EPP and the workers.
	db, err := postgres.OpenExisting(postgres.Config{
		User: cfg.DB.User, Pass: cfg.DB.Pass, Host: cfg.DB.Host, Port: cfg.DB.Port,
		DBName: cfg.DB.Name, SSLmode: cfg.DB.SSLMode, MaxOpenConns: cfg.DB.MaxOpenConns,
	})
	if err != nil {
		return fmt.Errorf("connect to the database at %s:%s: %w", cfg.DB.Host, cfg.DB.Port, err)
	}
	schemaLog := func(format string, args ...any) { logger.Info(fmt.Sprintf(format, args...)) }
	if err := postgres.EnforceSchemaGuard(db, buildinfo.Version, postgres.SchemaGuardModeFromEnv(), schemaLog); err != nil {
		return err
	}
	logger.Info("Connected to the database", "host", cfg.DB.Host, "name", cfg.DB.Name)

	redisClient := redis.NewClient(&redis.Options{
		Addr:     cfg.Redis.Addr(),
		Password: cfg.Redis.Password,
		// The limiter bounds each call and falls back to the node when
		// Redis does not answer in time; without this the client ignores
		// that deadline on an open connection.
		ContextTimeoutEnabled: true,
	})
	// The limiter fails open without Redis (ADR 0022), so an unreachable
	// Redis is a warning; explore_ratelimit_degraded shows it.
	if err := redisClient.Ping(context.Background()).Err(); err != nil {
		logger.Warn("Redis unreachable at start; clients are limited per node until it answers", "addr", cfg.Redis.Addr(), "error", err)
	} else {
		logger.Info("Connected to Redis", "addr", cfg.Redis.Addr())
	}

	// From here on no statement is logged: a search reads through
	// repositories that would otherwise print what was typed.
	db = postgres.WithoutStatementLog(db)
	reference := postgres.NewReferenceRepository(db)
	explore, err := services.NewExploreService(services.ExploreServiceDeps{
		Explore:    postgres.NewExploreRepository(db),
		Reference:  reference,
		Registrars: postgres.NewIANARegistrarRepository(db),
		Reports:    postgres.NewRegistryReportRepository(db),
		Peers:      postgres.NewPeerLinkRepository(db),
	})
	if err != nil {
		return err
	}
	// srv reports the limiter's health once it exists.
	var srv *public.Server
	limiter := ratelimit.NewFailOpen(ratelimit.NewRedisFor(redisClient, "explore"), ratelimit.NewMemory(), func(degraded bool) {
		if srv != nil {
			srv.ReportRatesDegraded(degraded)
		}
	})
	srv, err = public.NewServer(public.Options{Config: cfg, Explore: explore, Logger: logger, Limiter: limiter})
	if err != nil {
		return err
	}

	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.Port))
	if err != nil {
		return fmt.Errorf("listen on port %d: %w", cfg.Port, err)
	}

	ops := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.OpsPort),
		Handler:           srv.OpsHandler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	opsErr := make(chan error, 1)
	go func() {
		logger.Info("Explore ops endpoint listening", "addr", ops.Addr)
		if err := ops.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			opsErr <- fmt.Errorf("ops endpoint: %w", err)
		}
	}()

	served := make(chan error, 1)
	go func() { served <- srv.Serve(listener) }()

	stop, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()

	var runErr error
	select {
	case <-stop.Done():
		logger.Info("Explore server received shutdown signal", "drain_timeout", cfg.Timeouts.Drain.String())
	case runErr = <-served:
		served = nil
	case runErr = <-opsErr:
	}

	drainCtx, cancelDrain := context.WithTimeout(context.Background(), cfg.Timeouts.Drain)
	defer cancelDrain()
	if err := srv.Shutdown(drainCtx); err != nil {
		logger.Warn("Explore drain did not finish cleanly", "error", err)
	}
	if served != nil {
		if err := <-served; err != nil && runErr == nil {
			runErr = err
		}
	}

	opsCtx, cancelOps := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelOps()
	_ = ops.Shutdown(opsCtx)
	return runErr
}
