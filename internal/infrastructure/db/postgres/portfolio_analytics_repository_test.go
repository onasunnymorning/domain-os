package postgres

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// TestPortfolioAnalyticsRepository runs the analytics queries against the
// migrated test database, inside a transaction that is rolled back.
//
// The window is March 2026. Operator A has a growing TLD and a declining one;
// operator B has a TLD of its own that A must never see.
func TestPortfolioAnalyticsRepository(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	ctx := context.Background()

	const (
		opA, opB        = "anaOpA", "anaOpB"
		grow, decline   = "anagrow", "anadecline"
		other           = "anaother"
		rar1, rar2      = "ana-rar-1", "ana-rar-2"
		insertDomain    = `INSERT INTO domains (name, tld_name, cl_id, created_at, expiry_date) VALUES (?, ?, ?, ?, ?)`
		insertTombstone = `INSERT INTO domain_tombstones (ro_id, name, tld_name, registrar_cl_id, registered_at, purged_at) VALUES (?, ?, ?, ?, ?, ?)`
	)
	at := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 12, 0, 0, 0, time.UTC) }

	ros := NewGORMRegistryOperatorRepository(tx)
	tlds := NewGormTLDRepo(tx)
	for _, op := range []string{opA, opB} {
		ro, err := entities.NewRegistryOperator(op, op, op+"@example.com")
		require.NoError(t, err)
		_, err = ros.Create(ctx, ro)
		require.NoError(t, err)
	}
	for name, op := range map[string]string{grow: opA, decline: opA, other: opB} {
		tld, err := entities.NewTLD(name, op)
		require.NoError(t, err)
		require.NoError(t, tlds.Create(ctx, tld))
	}
	rars := NewGormRegistrarRepository(tx)
	for i, clid := range []string{rar1, rar2} {
		rar, err := entities.NewRegistrar(clid, clid+"-name", clid+"@example.com", 8810+i, getValidRegistrarPostalInfoArr())
		require.NoError(t, err)
		_, err = rars.Create(ctx, rar)
		require.NoError(t, err)
	}

	n := 0
	live := func(tld, clid string, created time.Time) {
		n++
		require.NoError(t, tx.Exec(insertDomain, fmt.Sprintf("live%d.%s", n, tld), tld, clid, created, created.AddDate(1, 0, 0)).Error)
	}
	purged := func(tld, clid string, registered, purgedAt time.Time) {
		n++
		require.NoError(t, tx.Exec(insertTombstone, fmt.Sprintf("ana-tomb-%d", n), fmt.Sprintf("gone%d.%s", n, tld), tld, clid, registered, purgedAt).Error)
	}

	// The growing TLD.
	live(grow, rar1, at(2, 10))             // there before the window
	live(grow, rar1, at(3, 5))              // registered in it
	live(grow, rar2, at(3, 20))             // registered in it
	live(grow, rar1, at(4, 2))              // registered after it: not seen
	purged(grow, rar2, at(3, 3), at(3, 25)) // registered and purged in it
	// The declining TLD.
	live(decline, rar1, at(1, 15))             // there before the window
	purged(decline, rar2, at(1, 5), at(3, 10)) // purged in it
	purged(decline, rar2, at(1, 6), at(3, 10)) // purged in it, same day
	purged(decline, rar2, at(2, 1), at(4, 5))  // purged after it: still there at its end
	purged(decline, rar1, at(1, 1), at(2, 1))  // gone before it opened: not seen
	// Another operator's TLD.
	live(other, rar1, at(3, 7))

	repo := NewPortfolioAnalyticsRepository(tx)
	scopeA := entities.OperatorRegistryScope(entities.OperatorID(opA))
	scopeB := entities.OperatorRegistryScope(entities.OperatorID(opB))
	platform := entities.PlatformRegistryScope(entities.NewPlatformScope())

	march := func(tld string, bucket entities.AnalyticsBucket) queries.PortfolioAnalyticsQuery {
		q, err := queries.NewPortfolioAnalyticsQuery(tld, time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC), bucket)
		require.NoError(t, err)
		return q
	}
	row := func(tld, clid string, regs, dels, dum int64) entities.RegistrarMovement {
		return entities.RegistrarMovement{TLD: tld, RegistrarClID: clid, Movement: entities.Movement{
			Registrations: regs, Deletions: dels, DomainsUnderManagement: dum,
		}}
	}
	day := func(d int) time.Time { return time.Date(2026, 3, d, 0, 0, 0, 0, time.UTC) }

	t.Run("an operator sees the movement of its own TLDs", func(t *testing.T) {
		got, err := repo.PortfolioMovements(ctx, scopeA, march("", entities.AnalyticsBucketDay))
		require.NoError(t, err)
		require.Equal(t, []entities.RegistrarMovement{
			row(decline, rar1, 0, 0, 1),
			row(decline, rar2, 0, 2, 1),
			row(grow, rar1, 1, 0, 2),
			row(grow, rar2, 2, 1, 1),
		}, got)
	})

	t.Run("and nothing of another operator's", func(t *testing.T) {
		got, err := repo.PortfolioMovements(ctx, scopeB, march("", entities.AnalyticsBucketDay))
		require.NoError(t, err)
		require.Equal(t, []entities.RegistrarMovement{row(other, rar1, 1, 0, 1)}, got)

		got, err = repo.PortfolioMovements(ctx, scopeB, march(grow, entities.AnalyticsBucketDay))
		require.NoError(t, err)
		require.Empty(t, got, "naming a TLD does not reach past the scope")

		series, err := repo.PortfolioSeries(ctx, scopeB, march(grow, entities.AnalyticsBucketDay))
		require.NoError(t, err)
		require.Empty(t, series)
	})

	t.Run("a TLD narrows the answer", func(t *testing.T) {
		got, err := repo.PortfolioMovements(ctx, scopeA, march(decline, entities.AnalyticsBucketDay))
		require.NoError(t, err)
		require.Equal(t, []entities.RegistrarMovement{
			row(decline, rar1, 0, 0, 1),
			row(decline, rar2, 0, 2, 1),
		}, got)
	})

	t.Run("the platform sees every operator's TLDs", func(t *testing.T) {
		got, err := repo.PortfolioMovements(ctx, platform, march(other, entities.AnalyticsBucketDay))
		require.NoError(t, err)
		require.Equal(t, []entities.RegistrarMovement{row(other, rar1, 1, 0, 1)}, got)
	})

	t.Run("the series has a point for each day something happened", func(t *testing.T) {
		got, err := repo.PortfolioSeries(ctx, scopeA, march("", entities.AnalyticsBucketDay))
		require.NoError(t, err)
		require.Equal(t, []entities.MovementBucket{
			{Start: day(3), Movement: entities.Movement{Registrations: 1}},
			{Start: day(5), Movement: entities.Movement{Registrations: 1}},
			{Start: day(10), Movement: entities.Movement{Deletions: 2}},
			{Start: day(20), Movement: entities.Movement{Registrations: 1}},
			{Start: day(25), Movement: entities.Movement{Deletions: 1}},
		}, got)
	})

	t.Run("by month it is one point, and agrees with the movements", func(t *testing.T) {
		got, err := repo.PortfolioSeries(ctx, scopeA, march("", entities.AnalyticsBucketMonth))
		require.NoError(t, err)
		require.Equal(t, []entities.MovementBucket{
			{Start: day(1), Movement: entities.Movement{Registrations: 3, Deletions: 3}},
		}, got)
	})

	t.Run("the end of the window is not part of it", func(t *testing.T) {
		// A window that closes at the instant a domain was created does not
		// count it; one that opens at that instant does.
		created := at(3, 5)
		before, err := queries.NewPortfolioAnalyticsQuery(grow, created.AddDate(0, 0, -1), created, entities.AnalyticsBucketDay)
		require.NoError(t, err)
		got, err := repo.PortfolioMovements(ctx, scopeA, before)
		require.NoError(t, err)
		var regs int64
		for _, r := range got {
			regs += r.Registrations
		}
		require.Zero(t, regs)

		from, err := queries.NewPortfolioAnalyticsQuery(grow, created, created.AddDate(0, 0, 1), entities.AnalyticsBucketDay)
		require.NoError(t, err)
		got, err = repo.PortfolioMovements(ctx, scopeA, from)
		require.NoError(t, err)
		regs = 0
		for _, r := range got {
			regs += r.Registrations
		}
		require.Equal(t, int64(1), regs)
	})

	t.Run("no scope is refused", func(t *testing.T) {
		_, err := repo.PortfolioMovements(ctx, entities.RegistryScope{}, march("", entities.AnalyticsBucketDay))
		require.ErrorIs(t, err, entities.ErrInvalidRegistryScope)
		_, err = repo.PortfolioSeries(ctx, entities.RegistryScope{}, march("", entities.AnalyticsBucketDay))
		require.ErrorIs(t, err, entities.ErrInvalidRegistryScope)
	})
}
