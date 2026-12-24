package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// TestReferenceRepository_RegistrarLookups runs a registrar's lookup
// against the migrated test database, inside a transaction that is rolled
// back.
func TestReferenceRepository_RegistrarLookups(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	ctx := context.Background()
	repo := NewReferenceRepository(tx)
	at := time.Now().UTC().Truncate(time.Microsecond)
	const gurID = 900081

	lookup := func(at time.Time, abuse string) *entities.RegistrarLookup {
		l, err := entities.NewRegistrarLookup(gurID, "registrar.example", at, []entities.RegistrarLookupAnswer{
			{Source: entities.RegistrarLookupRegistryRDAP, Asked: "https://rdap.registry.example/domain/registrar.example", FetchedAt: at, Outcome: entities.RegistrarLookupAnswered,
				NamedGurID: gurID, Facts: &entities.RegistrarLookupFacts{Name: "An Example Registrar, LLC", AbuseEmail: abuse, AbusePhone: "+1.4805550100"}},
			{Source: entities.RegistrarLookupRegistrarRDAP, Outcome: entities.RegistrarLookupNotAsked, Detail: "IANA's list names no RDAP service for the registrar"},
			{Source: entities.RegistrarLookupRegistryWHOIS, Asked: "whois.registry.example:43", FetchedAt: at, Outcome: entities.RegistrarLookupAnswered,
				Facts: &entities.RegistrarLookupFacts{Name: "An Example Registrar, LLC", Street: []string{"1 Example Street", "Suite 2"}, City: "Çankaya", CountryCode: "TR", Phone: "+90.3125550100"}},
		})
		require.NoError(t, err)
		return l
	}

	never, err := repo.GetRegistrarLookup(ctx, gurID)
	require.NoError(t, err)
	assert.Nil(t, never, "never looked up")

	first := lookup(at, "abuse@registrar.example")
	require.NoError(t, repo.SaveRegistrarLookup(ctx, first))
	got, err := repo.GetRegistrarLookup(ctx, gurID)
	require.NoError(t, err)
	assert.Equal(t, first, got, "every answer comes back as it went in, in order")

	second := lookup(at.Add(8*24*time.Hour), "abuse@support.registrar.example")
	require.NoError(t, repo.SaveRegistrarLookup(ctx, second))
	got, err = repo.GetRegistrarLookup(ctx, gurID)
	require.NoError(t, err)
	assert.Equal(t, second, got, "the next lookup takes its place")
	var rows int64
	require.NoError(t, tx.Model(&ReferenceRegistrarLookupRecord{}).Where("gur_id = ?", gurID).Count(&rows).Error)
	assert.EqualValues(t, 1, rows)

	t.Run("the directory's entry", func(t *testing.T) {
		require.NoError(t, tx.Create(&IANARegistrar{GurID: gurID, Name: "An Example Registrar, LLC", Status: "Accredited", RdapURL: "https://rdap.registrar.example/"}).Error)
		entry, err := repo.GetIANARegistrar(ctx, gurID)
		require.NoError(t, err)
		require.NotNil(t, entry)
		assert.Equal(t, "An Example Registrar, LLC", entry.Name)
		assert.Equal(t, "https://rdap.registrar.example/", entry.RdapURL)
		assert.EqualValues(t, "Accredited", entry.Status)

		missing, err := repo.GetIANARegistrar(ctx, gurID+1)
		require.NoError(t, err)
		assert.Nil(t, missing)
	})
}
