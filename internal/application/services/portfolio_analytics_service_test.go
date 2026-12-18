package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	"github.com/stretchr/testify/require"
)

type fakePortfolioAnalyticsRepo struct {
	movements []entities.RegistrarMovement
	series    []entities.MovementBucket
	err       error
	gotScope  entities.RegistryScope
}

func (f *fakePortfolioAnalyticsRepo) PortfolioMovements(_ context.Context, scope entities.RegistryScope, _ queries.PortfolioAnalyticsQuery) ([]entities.RegistrarMovement, error) {
	f.gotScope = scope
	return f.movements, f.err
}

func (f *fakePortfolioAnalyticsRepo) PortfolioSeries(_ context.Context, _ entities.RegistryScope, _ queries.PortfolioAnalyticsQuery) ([]entities.MovementBucket, error) {
	return f.series, f.err
}

func movement(tld, clid string, regs, dels, dum int64) entities.RegistrarMovement {
	return entities.RegistrarMovement{TLD: tld, RegistrarClID: clid, Movement: entities.Movement{
		Registrations: regs, Deletions: dels, DomainsUnderManagement: dum,
	}}
}

func TestPortfolioAnalyticsService(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 3, d, 0, 0, 0, 0, time.UTC) }
	platform := entities.PlatformRegistryScope(entities.NewPlatformScope())

	// A growing TLD and a declining one: the portfolio as a whole is up by
	// one, which is exactly the picture that hides the decline.
	repo := &fakePortfolioAnalyticsRepo{
		movements: []entities.RegistrarMovement{
			movement("grow", "rar-b", 2, 1, 1),
			movement("grow", "rar-a", 4, 0, 10),
			movement("decline", "rar-b", 0, 4, 0),
			movement("decline", "rar-a", 1, 1, 5),
		},
		series: []entities.MovementBucket{
			{Start: day(2), Movement: entities.Movement{Registrations: 7}},
			{Start: day(4), Movement: entities.Movement{Deletions: 6}},
		},
	}
	svc := NewPortfolioAnalyticsService(repo)

	q, err := queries.NewPortfolioAnalyticsQuery("", day(1), day(6), entities.AnalyticsBucketDay)
	require.NoError(t, err)

	got, err := svc.PortfolioAnalytics(context.Background(), platform, q)
	require.NoError(t, err)
	require.True(t, repo.gotScope.IsPlatform())

	require.Equal(t, entities.Movement{Registrations: 7, Deletions: 6, NetAdds: 1, DomainsUnderManagement: 16}, got.Totals)

	require.Len(t, got.TLDs, 2)
	require.Equal(t, "decline", got.TLDs[0].TLD)
	require.Equal(t, entities.Movement{Registrations: 1, Deletions: 5, NetAdds: -4, DomainsUnderManagement: 5}, got.TLDs[0].Movement)
	require.Equal(t, 1, got.TLDs[0].ActiveRegistrars, "rar-b holds nothing in the declining TLD any more")
	require.Equal(t, "grow", got.TLDs[1].TLD)
	require.Equal(t, entities.Movement{Registrations: 6, Deletions: 1, NetAdds: 5, DomainsUnderManagement: 11}, got.TLDs[1].Movement)
	require.Equal(t, 2, got.TLDs[1].ActiveRegistrars)

	require.Equal(t, 2, got.ActiveRegistrars, "a registrar active in two TLDs is counted once")

	require.Len(t, got.Registrars, 4)
	require.Equal(t, "decline", got.Registrars[0].TLD)
	require.Equal(t, "rar-a", got.Registrars[0].RegistrarClID)
	require.Equal(t, int64(-4), got.Registrars[1].NetAdds, "the registrar that drove the decline")

	// Five days, two with events: the quiet days are points, and domains
	// under management walks from 15 (16 at the end, less the net add of 1).
	require.Len(t, got.Series, 5)
	wantDUM := []int64{15, 22, 22, 16, 16}
	for i, b := range got.Series {
		require.Equal(t, day(i+1), b.Start)
		require.Equal(t, wantDUM[i], b.DomainsUnderManagement, "day %d", i+1)
	}
	require.Equal(t, int64(7), got.Series[1].NetAdds)
	require.Equal(t, int64(-6), got.Series[3].NetAdds)
	require.Equal(t, got.Totals.DomainsUnderManagement, got.Series[4].DomainsUnderManagement)
}

func TestPortfolioAnalyticsServiceEmpty(t *testing.T) {
	svc := NewPortfolioAnalyticsService(&fakePortfolioAnalyticsRepo{})
	from := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	q, err := queries.NewPortfolioAnalyticsQuery("quiet", from, from.AddDate(0, 0, 3), entities.AnalyticsBucketDay)
	require.NoError(t, err)

	got, err := svc.PortfolioAnalytics(context.Background(), entities.PlatformRegistryScope(entities.NewPlatformScope()), q)
	require.NoError(t, err)
	require.Equal(t, "quiet", got.TLD)
	require.Equal(t, entities.Movement{}, got.Totals)
	require.NotNil(t, got.TLDs, "empty lists serialise as [], not null")
	require.NotNil(t, got.Registrars)
	require.Len(t, got.Series, 3)
}

func TestPortfolioAnalyticsServiceRefusals(t *testing.T) {
	from := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	platform := entities.PlatformRegistryScope(entities.NewPlatformScope())
	valid, err := queries.NewPortfolioAnalyticsQuery("", from, from.AddDate(0, 0, 3), entities.AnalyticsBucketDay)
	require.NoError(t, err)

	t.Run("no scope", func(t *testing.T) {
		_, err := NewPortfolioAnalyticsService(&fakePortfolioAnalyticsRepo{}).PortfolioAnalytics(context.Background(), entities.RegistryScope{}, valid)
		require.ErrorIs(t, err, entities.ErrInvalidRegistryScope)
	})

	t.Run("a query that was never validated", func(t *testing.T) {
		_, err := NewPortfolioAnalyticsService(&fakePortfolioAnalyticsRepo{}).PortfolioAnalytics(context.Background(), platform, queries.PortfolioAnalyticsQuery{From: from, To: from.AddDate(2, 0, 0), Bucket: entities.AnalyticsBucketDay})
		require.ErrorIs(t, err, entities.ErrAnalyticsWindowTooLong)
	})

	t.Run("the repository fails", func(t *testing.T) {
		boom := errors.New("boom")
		_, err := NewPortfolioAnalyticsService(&fakePortfolioAnalyticsRepo{err: boom}).PortfolioAnalytics(context.Background(), platform, valid)
		require.ErrorIs(t, err, boom)
	})
}
