package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// TestReferenceRepository runs the repository against the migrated test
// database, inside a transaction that is rolled back.
func TestReferenceRepository(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	ctx := context.Background()
	repo := NewReferenceRepository(tx)
	now := time.Now().UTC().Truncate(time.Microsecond)
	gen := now.Add(-20 * time.Hour)
	day := func(s string) *time.Time {
		d, err := time.Parse("2006-01-02", s)
		require.NoError(t, err)
		return &d
	}
	yes, no := true, false
	contracts := []entities.GTLDContract{
		{Name: "com", RegistryOperator: "VeriSign, Inc.", ContractSignedOn: day("2012-12-01"), DelegatedOn: day("1985-01-01"), Specification13: &no, ThirdOrLowerLevelRegistration: &no},
		{Name: "net", RegistryOperator: "VeriSign, Inc.", DelegatedOn: day("1985-01-01")},
		{Name: "google", RegistryOperator: "Charleston Road Registry Inc.", ApplicationID: "1-1099-35758", DelegatedOn: day("2014-09-15"), Specification13: &yes},
		{Name: "xn--3ds443g", ULabel: "在线", RegistryOperator: "Beijing TLD Registry Technology Limited", DelegatedOn: day("2014-01-02")},
		{Name: "abarth", ContractTerminated: true, DelegatedOn: day("2016-08-04"), RemovedOn: day("2023-06-05")},
		{Name: "hotel", RegistryOperator: "HOTEL Top-Level-Domain S.a.r.l"},
		{Name: "odd", RegistryOperator: "100%_Registry", DelegatedOn: day("2020-01-01")},
	}
	set := func(generatedAt, fetchedAt time.Time, cs []entities.GTLDContract) *entities.GTLDContractSet {
		s, err := entities.NewGTLDContractSet(cs, 0, generatedAt, "https://www.icann.org/gtlds.json", fetchedAt)
		require.NoError(t, err)
		return s
	}

	t.Run("nothing fetched yet", func(t *testing.T) {
		statuses, err := repo.Status(ctx)
		require.NoError(t, err)
		assert.Empty(t, statuses)
		status, err := repo.SourceStatus(ctx, entities.ReferenceSourceICANNGTLDs)
		require.NoError(t, err)
		assert.Nil(t, status)
		c, err := repo.GetGTLDContract(ctx, "com")
		require.NoError(t, err)
		assert.Nil(t, c)
		ops, err := repo.ListGTLDOperators(ctx, queries.ListReferenceOperatorsQuery{PageSize: 10})
		require.NoError(t, err)
		assert.Empty(t, ops)
		require.NoError(t, repo.MarkFetched(ctx, entities.ReferenceSourceICANNGTLDs, now), "a source never stored is left alone")
	})

	t.Run("first store", func(t *testing.T) {
		require.NoError(t, repo.ReplaceGTLDContracts(ctx, set(gen, now, contracts)))
		status, err := repo.SourceStatus(ctx, entities.ReferenceSourceICANNGTLDs)
		require.NoError(t, err)
		require.NotNil(t, status)
		assert.Equal(t, entities.ReferenceSetStatus{Source: entities.ReferenceSourceICANNGTLDs, GeneratedAt: gen, FetchedAt: now, URL: "https://www.icann.org/gtlds.json", Entries: len(contracts)}, *status)
		statuses, err := repo.Status(ctx)
		require.NoError(t, err)
		assert.Len(t, statuses, 1)
	})

	t.Run("read back", func(t *testing.T) {
		com, err := repo.GetGTLDContract(ctx, " COM ")
		require.NoError(t, err)
		require.NotNil(t, com)
		assert.Equal(t, "VeriSign, Inc.", com.RegistryOperator)
		assert.Equal(t, "2012-12-01", com.ContractSignedOn.Format("2006-01-02"))
		require.NotNil(t, com.Specification13)
		assert.False(t, *com.Specification13)
		assert.True(t, com.Active())

		net, err := repo.GetGTLDContract(ctx, "net")
		require.NoError(t, err)
		assert.Nil(t, net.Specification13, "what ICANN does not say stays unsaid")

		idn, err := repo.GetGTLDContract(ctx, "xn--3ds443g")
		require.NoError(t, err)
		assert.Equal(t, "在线", idn.ULabel)

		abarth, err := repo.GetGTLDContract(ctx, "abarth")
		require.NoError(t, err)
		assert.True(t, abarth.ContractTerminated)
		assert.False(t, abarth.Active())

		missing, err := repo.GetGTLDContract(ctx, "be")
		require.NoError(t, err)
		assert.Nil(t, missing)
	})

	t.Run("operators", func(t *testing.T) {
		names := func(ops []entities.ReferenceOperator) []string {
			out := make([]string, len(ops))
			for i, o := range ops {
				out[i] = o.Name
			}
			return out
		}
		all, err := repo.ListGTLDOperators(ctx, queries.ListReferenceOperatorsQuery{})
		require.NoError(t, err)
		assert.Equal(t, []string{"100%_Registry", "Beijing TLD Registry Technology Limited", "Charleston Road Registry Inc.", "HOTEL Top-Level-Domain S.a.r.l", "VeriSign, Inc."}, names(all),
			"by name; a terminated agreement has no operator to offer, one signed and not yet delegated does")
		require.Len(t, all[3].TLDs, 1)
		assert.Equal(t, "hotel", all[3].TLDs[0].Name)
		assert.Nil(t, all[3].TLDs[0].DelegatedOn)
		verisign := all[4]
		require.Len(t, verisign.TLDs, 2)
		assert.Equal(t, "com", verisign.TLDs[0].Name)
		assert.Equal(t, "net", verisign.TLDs[1].Name)

		found, err := repo.ListGTLDOperators(ctx, queries.ListReferenceOperatorsQuery{Search: "verisign", PageSize: 10})
		require.NoError(t, err)
		assert.Equal(t, []string{"VeriSign, Inc."}, names(found), "case-insensitive, anywhere in the name")

		literal, err := repo.ListGTLDOperators(ctx, queries.ListReferenceOperatorsQuery{Search: "%_", PageSize: 10})
		require.NoError(t, err)
		assert.Equal(t, []string{"100%_Registry"}, names(literal), "a pattern character is searched for, not interpreted")

		first, err := repo.ListGTLDOperators(ctx, queries.ListReferenceOperatorsQuery{PageSize: 2})
		require.NoError(t, err)
		assert.Len(t, first, 3, "one past the page size says there is a next page")
		next, err := repo.ListGTLDOperators(ctx, queries.ListReferenceOperatorsQuery{PageSize: 2, PageCursor: first[1].Name})
		require.NoError(t, err)
		assert.Equal(t, []string{"Charleston Road Registry Inc.", "HOTEL Top-Level-Domain S.a.r.l", "VeriSign, Inc."}, names(next), "the second page, and one past it")
		last, err := repo.ListGTLDOperators(ctx, queries.ListReferenceOperatorsQuery{PageSize: 2, PageCursor: next[1].Name})
		require.NoError(t, err)
		assert.Equal(t, []string{"VeriSign, Inc."}, names(last))
	})

	t.Run("the same generation again only records the fetch", func(t *testing.T) {
		later := now.Add(time.Hour)
		err := repo.ReplaceGTLDContracts(ctx, set(gen, later, contracts[:1]))
		assert.ErrorIs(t, err, entities.ErrReferenceStale)
		status, err := repo.SourceStatus(ctx, entities.ReferenceSourceICANNGTLDs)
		require.NoError(t, err)
		assert.Equal(t, later, status.FetchedAt)
		assert.Equal(t, gen, status.GeneratedAt)
		assert.Equal(t, len(contracts), status.Entries, "the stored entries stand")
		net, err := repo.GetGTLDContract(ctx, "net")
		require.NoError(t, err)
		assert.NotNil(t, net)
	})

	t.Run("an older generation never replaces a newer one", func(t *testing.T) {
		err := repo.ReplaceGTLDContracts(ctx, set(gen.Add(-24*time.Hour), now.Add(2*time.Hour), contracts[:1]))
		assert.ErrorIs(t, err, entities.ErrReferenceStale)
		net, err := repo.GetGTLDContract(ctx, "net")
		require.NoError(t, err)
		assert.NotNil(t, net)
	})

	t.Run("mark fetched", func(t *testing.T) {
		at := now.Add(3 * time.Hour)
		require.NoError(t, repo.MarkFetched(ctx, entities.ReferenceSourceICANNGTLDs, at))
		status, err := repo.SourceStatus(ctx, entities.ReferenceSourceICANNGTLDs)
		require.NoError(t, err)
		assert.Equal(t, at, status.FetchedAt)
	})

	t.Run("a newer generation replaces the whole set", func(t *testing.T) {
		newer := gen.Add(24 * time.Hour)
		require.NoError(t, repo.ReplaceGTLDContracts(ctx, set(newer, now.Add(4*time.Hour), contracts[:2])))
		status, err := repo.SourceStatus(ctx, entities.ReferenceSourceICANNGTLDs)
		require.NoError(t, err)
		assert.Equal(t, newer, status.GeneratedAt)
		assert.Equal(t, 2, status.Entries)
		google, err := repo.GetGTLDContract(ctx, "google")
		require.NoError(t, err)
		assert.Nil(t, google, "an entry the publisher dropped is gone")
	})
}
