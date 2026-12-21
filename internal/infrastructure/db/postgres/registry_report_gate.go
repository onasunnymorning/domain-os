package postgres

import (
	"context"
	"database/sql/driver"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// registryReportFetchLock names the session-level advisory lock a worker
// holds while it asks ICANN for a registry report and for the crawl delay
// after it.
const registryReportFetchLock = "reference:registry-report-fetch"

// RegistryReportFetchGate lets one worker at a time ask ICANN for a
// registry report (ADR 0029 decision 8). The fetcher holds it through a
// request and the spacing after it, so the workers of one installation
// together keep the spacing each of them keeps alone. It is a session-level
// advisory lock on a connection of its own: a worker that dies gives it
// back when its connection goes.
type RegistryReportFetchGate struct{ db *gorm.DB }

// NewRegistryReportFetchGate returns the gate on db's pool.
func NewRegistryReportFetchGate(db *gorm.DB) *RegistryReportFetchGate {
	return &RegistryReportFetchGate{db: db}
}

// Acquire waits for the lock on a connection taken out of the pool, and
// returns what unlocks it and gives the connection back.
func (g *RegistryReportFetchGate) Acquire(ctx context.Context) (func(), error) {
	pool, err := g.db.DB()
	if err != nil {
		return nil, fmt.Errorf("registry report fetch gate: %w", err)
	}
	conn, err := pool.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("registry report fetch gate: %w", err)
	}
	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock(hashtext($1))", registryReportFetchLock); err != nil {
		// A caller who gave up just as the lock was granted may leave the
		// session holding it. The connection is discarded, not pooled:
		// ending the session gives back whatever it holds.
		_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		_ = conn.Close()
		return nil, fmt.Errorf("registry report fetch gate: %w", err)
	}
	return func() {
		// The caller's context may be over by now; the unlock has its own.
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := conn.ExecContext(unlockCtx, "SELECT pg_advisory_unlock(hashtext($1))", registryReportFetchLock); err != nil {
			// A session that could not unlock must not go back to the pool
			// holding the lock: discarding the connection ends the session,
			// and the lock with it.
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
		_ = conn.Close()
	}, nil
}
