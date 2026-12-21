package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// TestReferenceRepository_PublicSuffixes runs the Public Suffix List against
// the migrated test database, inside a transaction that is rolled back.
func TestReferenceRepository_PublicSuffixes(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	ctx := context.Background()
	repo := NewReferenceRepository(tx)
	now := time.Now().UTC().Truncate(time.Microsecond)
	version := now.Add(-48 * time.Hour)
	const (
		source = entities.ReferenceSourcePublicSuffixList
		url    = "https://publicsuffix.org/list/public_suffix_list.dat"
	)

	rules := func(heading string, listed ...string) []entities.PublicSuffix {
		out := []entities.PublicSuffix{}
		for _, r := range listed {
			p, err := entities.NewPublicSuffix(r, []string{heading})
			require.NoError(t, err)
			out = append(out, *p)
		}
		return out
	}
	set := func(generated, fetched time.Time, etag string, suffixes ...[]entities.PublicSuffix) *entities.PublicSuffixSet {
		all := []entities.PublicSuffix{}
		for _, s := range suffixes {
			all = append(all, s...)
		}
		s, err := entities.NewPublicSuffixSet(all, 0, generated, url, etag, fetched)
		require.NoError(t, err)
		return s
	}
	uk := rules("uk : https://www.iana.org/domains/root/db/uk.html", "uk", "co.uk", "ac.uk", "*.sch.uk")
	ck := rules("ck : https://www.iana.org/domains/root/db/ck.html", "*.ck", "!www.ck")
	au := rules("au : https://www.iana.org/domains/root/db/au.html", "au", "com.au", "act.edu.au")
	cn := rules("cn : https://www.iana.org/domains/root/db/cn.html", "cn", "公司.cn")
	suffixes := func(list []entities.PublicSuffix) []string {
		out := []string{}
		for _, p := range list {
			out = append(out, p.Rule)
		}
		return out
	}

	t.Run("nothing fetched yet", func(t *testing.T) {
		status, err := repo.SourceStatus(ctx, source)
		require.NoError(t, err)
		assert.Nil(t, status)
		found, err := repo.ListPublicSuffixRules(ctx, []string{"co.uk"})
		require.NoError(t, err)
		assert.Empty(t, found)
		assert.NotNil(t, found)
		zones, err := repo.ListPublicSuffixZones(ctx, "uk")
		require.NoError(t, err)
		assert.Empty(t, zones)
		assert.NotNil(t, zones)
	})

	t.Run("the list is stored whole, with its validator", func(t *testing.T) {
		require.NoError(t, repo.ReplacePublicSuffixes(ctx, set(version, now, `"v1"`, uk, ck, au, cn)))
		status, err := repo.SourceStatus(ctx, source)
		require.NoError(t, err)
		require.NotNil(t, status)
		assert.Equal(t, entities.ReferenceSetStatus{Source: source, GeneratedAt: version, FetchedAt: now, URL: url, Entries: 11, ETag: `"v1"`}, *status)
	})

	t.Run("the rules about a name, whatever their kind", func(t *testing.T) {
		found, err := repo.ListPublicSuffixRules(ctx, []string{" CO.UK ", "uk"})
		require.NoError(t, err)
		require.Len(t, found, 2)
		assert.Equal(t, uk[1], found[0], "a rule reads back as it was stored")
		assert.Equal(t, uk[0], found[1])

		found, err = repo.ListPublicSuffixRules(ctx, []string{"www.ck", "ck"})
		require.NoError(t, err)
		assert.Equal(t, []string{"*.ck", "!www.ck"}, suffixes(found), "the wildcard is a rule about ck, the exception one about www.ck")
		assert.Equal(t, entities.PublicSuffixWildcard, found[0].Kind)
		assert.Equal(t, entities.PublicSuffixException, found[1].Kind)

		found, err = repo.ListPublicSuffixRules(ctx, []string{"xn--55qx5d.cn"})
		require.NoError(t, err)
		require.Len(t, found, 1)
		assert.Equal(t, "公司.cn", found[0].ULabel)

		found, err = repo.ListPublicSuffixRules(ctx, []string{"shop.uk", ""})
		require.NoError(t, err)
		assert.Empty(t, found)
		found, err = repo.ListPublicSuffixRules(ctx, nil)
		require.NoError(t, err)
		assert.Empty(t, found)
	})

	t.Run("a TLD's second-level zones, by name", func(t *testing.T) {
		zones, err := repo.ListPublicSuffixZones(ctx, " UK ")
		require.NoError(t, err)
		assert.Equal(t, []string{"ac.uk", "co.uk"}, suffixes(zones), "not uk itself, and not the wildcard")
		zones, err = repo.ListPublicSuffixZones(ctx, "au")
		require.NoError(t, err)
		assert.Equal(t, []string{"com.au"}, suffixes(zones), "act.edu.au is a level further down")
		zones, err = repo.ListPublicSuffixZones(ctx, "ck")
		require.NoError(t, err)
		assert.Empty(t, zones, "a wildcard and its exception are not zones")
		zones, err = repo.ListPublicSuffixZones(ctx, "cn")
		require.NoError(t, err)
		assert.Equal(t, []string{"xn--55qx5d.cn"}, suffixes(zones))
	})

	t.Run("the same version fetched again records the fetch and nothing else", func(t *testing.T) {
		later := now.Add(24 * time.Hour)
		err := repo.ReplacePublicSuffixes(ctx, set(version, later, `"v1-again"`, uk))
		require.ErrorIs(t, err, entities.ErrReferenceStale)
		status, err := repo.SourceStatus(ctx, source)
		require.NoError(t, err)
		assert.Equal(t, later, status.FetchedAt)
		assert.Equal(t, 11, status.Entries, "the stored list stands")
		assert.Equal(t, `"v1"`, status.ETag, "and so does the validator that goes with it")
		zones, err := repo.ListPublicSuffixZones(ctx, "au")
		require.NoError(t, err)
		assert.Len(t, zones, 1)
	})

	t.Run("an unchanged list keeps its validator when the fetch is marked", func(t *testing.T) {
		marked := now.Add(48 * time.Hour)
		require.NoError(t, repo.MarkFetched(ctx, source, marked))
		status, err := repo.SourceStatus(ctx, source)
		require.NoError(t, err)
		assert.Equal(t, marked, status.FetchedAt)
		assert.Equal(t, `"v1"`, status.ETag)
	})

	t.Run("an older version never replaces a newer one", func(t *testing.T) {
		err := repo.ReplacePublicSuffixes(ctx, set(version.Add(-time.Hour), now.Add(72*time.Hour), `"v0"`, uk))
		require.ErrorIs(t, err, entities.ErrReferenceStale)
		found, err := repo.ListPublicSuffixRules(ctx, []string{"com.au"})
		require.NoError(t, err)
		assert.Len(t, found, 1)
	})

	t.Run("a newer version replaces the list whole", func(t *testing.T) {
		newer, fetched := version.Add(24*time.Hour), now.Add(96*time.Hour)
		require.NoError(t, repo.ReplacePublicSuffixes(ctx, set(newer, fetched, `"v2"`, uk, rules("be : DNS Belgium", "be", "ac.be"))))
		status, err := repo.SourceStatus(ctx, source)
		require.NoError(t, err)
		assert.Equal(t, entities.ReferenceSetStatus{Source: source, GeneratedAt: newer, FetchedAt: fetched, URL: url, Entries: 6, ETag: `"v2"`}, *status)
		zones, err := repo.ListPublicSuffixZones(ctx, "au")
		require.NoError(t, err)
		assert.Empty(t, zones, "what the new list no longer has is gone")
		zones, err = repo.ListPublicSuffixZones(ctx, "be")
		require.NoError(t, err)
		assert.Equal(t, []string{"ac.be"}, suffixes(zones))
		assert.Equal(t, "be : DNS Belgium", zones[0].Comment)
	})

	t.Run("the other sources' headers carry no validator and are left alone", func(t *testing.T) {
		all, err := repo.Status(ctx)
		require.NoError(t, err)
		for _, st := range all {
			if st.Source != source {
				assert.Empty(t, st.ETag, st.Source)
			}
		}
	})
}
