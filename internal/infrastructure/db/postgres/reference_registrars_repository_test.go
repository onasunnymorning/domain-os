package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// TestReferenceRepository_AccreditedRegistrars runs ICANN's list of
// accredited registrars against the migrated test database, inside a
// transaction that is rolled back.
func TestReferenceRepository_AccreditedRegistrars(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	ctx := context.Background()
	repo := NewReferenceRepository(tx)
	now := time.Now().UTC().Truncate(time.Microsecond)
	const (
		source = entities.ReferenceSourceICANNRegistrars
		url    = "https://www.icann.org/list/csvdownload"
	)
	entry := func(a entities.AccreditedRegistrar) entities.AccreditedRegistrar {
		e, err := entities.NewAccreditedRegistrar(a)
		require.NoError(t, err)
		return *e
	}
	set := func(fetched time.Time, rejected int, registrars ...entities.AccreditedRegistrar) *entities.AccreditedRegistrarSet {
		s, err := entities.NewAccreditedRegistrarSet(registrars, rejected, url, fetched)
		require.NoError(t, err)
		return s
	}
	full := entry(entities.AccreditedRegistrar{
		GurID: 900146, Name: "An Example Registrar, LLC", Country: "United States of America",
		ContactName: "Legal Department", ContactPhone: "+1 4805550100", ContactEmail: "legal@registrar.example", URL: "https://www.registrar.example",
	})
	bare := entry(entities.AccreditedRegistrar{GurID: 900995, Name: "Çizgi Telekomunikasyon A.Ş."})
	other := entry(entities.AccreditedRegistrar{GurID: 900002, Name: "Another Registrar", Country: "Hong Kong, China"})

	t.Run("nothing fetched yet", func(t *testing.T) {
		status, err := repo.SourceStatus(ctx, source)
		require.NoError(t, err)
		assert.Nil(t, status)
		got, err := repo.GetAccreditedRegistrar(ctx, full.GurID)
		require.NoError(t, err)
		assert.Nil(t, got)
	})

	first := now.Add(-24 * time.Hour)
	require.NoError(t, repo.ReplaceAccreditedRegistrars(ctx, set(first, 1, full, bare)))

	t.Run("stored whole, with its freshness", func(t *testing.T) {
		status, err := repo.SourceStatus(ctx, source)
		require.NoError(t, err)
		require.NotNil(t, status)
		assert.Equal(t, entities.ReferenceSetStatus{Source: source, GeneratedAt: first, FetchedAt: first, URL: url, Entries: 2, Rejected: 1}, *status)

		got, err := repo.GetAccreditedRegistrar(ctx, full.GurID)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, full, *got)
		assert.Equal(t, "US", got.CountryCode)

		got, err = repo.GetAccreditedRegistrar(ctx, bare.GurID)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, bare, *got, "what ICANN does not have stays empty, and the name keeps its letters")
	})

	t.Run("a later list replaces every entry", func(t *testing.T) {
		changed := full
		changed.URL = "https://registrar.example"
		require.NoError(t, repo.ReplaceAccreditedRegistrars(ctx, set(now, 0, changed, other)))

		got, err := repo.GetAccreditedRegistrar(ctx, full.GurID)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, "https://registrar.example", got.URL)

		got, err = repo.GetAccreditedRegistrar(ctx, other.GurID)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, "HK", got.CountryCode)

		got, err = repo.GetAccreditedRegistrar(ctx, bare.GurID)
		require.NoError(t, err)
		assert.Nil(t, got, "a registrar no longer on the list is gone")

		status, err := repo.SourceStatus(ctx, source)
		require.NoError(t, err)
		assert.Equal(t, now, status.GeneratedAt)
		assert.Equal(t, 2, status.Entries)
		assert.Zero(t, status.Rejected)
	})

	t.Run("a list fetched before the stored one never replaces it", func(t *testing.T) {
		err := repo.ReplaceAccreditedRegistrars(ctx, set(first, 0, bare))
		require.ErrorIs(t, err, entities.ErrReferenceStale)
		got, err := repo.GetAccreditedRegistrar(ctx, other.GurID)
		require.NoError(t, err)
		assert.NotNil(t, got)
		got, err = repo.GetAccreditedRegistrar(ctx, bare.GurID)
		require.NoError(t, err)
		assert.Nil(t, got)
	})

	t.Run("the directory and the registry's registrars are not touched", func(t *testing.T) {
		var directory, registrars int64
		require.NoError(t, tx.Table("iana_registrars").Where("gur_id IN ?", []int{full.GurID, other.GurID}).Count(&directory).Error)
		require.NoError(t, tx.Table("registrars").Where("gur_id IN ?", []int{full.GurID, other.GurID}).Count(&registrars).Error)
		assert.Zero(t, directory)
		assert.Zero(t, registrars)
	})
}
