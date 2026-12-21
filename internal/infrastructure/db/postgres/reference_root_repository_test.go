package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// TestReferenceRepository_RootTLDs runs IANA's three sources against the
// migrated test database, inside a transaction that is rolled back.
func TestReferenceRepository_RootTLDs(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	ctx := context.Background()
	repo := NewReferenceRepository(tx)
	now := time.Now().UTC().Truncate(time.Microsecond)
	gen := now.Add(-20 * time.Hour)

	list := func(generatedAt time.Time, names ...string) *entities.RootTLDList {
		tlds := make([]entities.RootTLD, 0, len(names))
		for _, name := range names {
			tld, err := entities.NewRootTLD(name)
			require.NoError(t, err)
			tlds = append(tlds, *tld)
		}
		l, err := entities.NewRootTLDList(tlds, 0, generatedAt, "https://data.iana.org/TLD/tlds-alpha-by-domain.txt", now)
		require.NoError(t, err)
		return l
	}
	bootstrap := func(generatedAt time.Time, urls map[string]string) *entities.RDAPBootstrap {
		services := make([]entities.RDAPService, 0, len(urls))
		for name, base := range urls {
			svc, err := entities.NewRDAPService(name, base)
			require.NoError(t, err)
			services = append(services, *svc)
		}
		b, err := entities.NewRDAPBootstrap(services, 0, generatedAt, "https://data.iana.org/rdap/dns.json", now)
		require.NoError(t, err)
		return b
	}
	record := func(name string, fetchedAt time.Time) *entities.RootTLDRecord {
		registered := time.Date(1988, 8, 5, 0, 0, 0, 0, time.UTC)
		r, err := entities.NewRootTLDRecord(entities.RootTLDRecord{
			Name: name, Manager: "Manager of " + name,
			Administrative: &entities.RootTLDContact{Name: "CEO", Organisation: "Back-end of " + name, Email: "admin@nic." + name, Phone: "+32 16 28 49 70"},
			Nameservers:    []string{"b.nic." + name, "a.nic." + name},
			DSRecords:      []entities.RootDSRecord{{KeyTag: 45588, Algorithm: 13, DigestType: 2, Digest: "687575C3F0FA4570BE3AC23AF40FFAFC5E28A8DE69DE855A2DB1FB9B4D277319"}},
			RegisteredOn:   &registered, RegistryURL: "https://www.nic." + name, FetchedAt: fetchedAt,
		})
		require.NoError(t, err)
		return r
	}

	t.Run("nothing fetched yet", func(t *testing.T) {
		be, err := repo.GetRootTLD(ctx, "be")
		require.NoError(t, err)
		assert.Nil(t, be)
		due, err := repo.ListRootTLDsWithoutRecordSince(ctx, now, "", 10)
		require.NoError(t, err)
		assert.Empty(t, due)
		require.NoError(t, repo.SaveRootTLDRecord(ctx, record("be", now)), "a TLD that is not in the root list is left alone")
		be, err = repo.GetRootTLD(ctx, "be")
		require.NoError(t, err)
		assert.Nil(t, be)
	})

	t.Run("the bootstrap file before the root list", func(t *testing.T) {
		require.NoError(t, repo.ReplaceRDAPBootstrap(ctx, bootstrap(gen, map[string]string{"amsterdam": "https://rdap.nic.amsterdam/", "soon": "https://rdap.nic.soon/"})))
		amsterdam, err := repo.GetRootTLD(ctx, "amsterdam")
		require.NoError(t, err)
		assert.Nil(t, amsterdam, "a name only the bootstrap file lists is not a root TLD")
		status, err := repo.SourceStatus(ctx, entities.ReferenceSourceIANARDAPBootstrap)
		require.NoError(t, err)
		require.NotNil(t, status)
		assert.Equal(t, 2, status.Entries)
	})

	t.Run("the root list", func(t *testing.T) {
		require.NoError(t, repo.ReplaceRootTLDList(ctx, list(gen, "AMSTERDAM", "BE", "XN--P1AI", "ARPA")))
		status, err := repo.SourceStatus(ctx, entities.ReferenceSourceIANATLDs)
		require.NoError(t, err)
		require.NotNil(t, status)
		assert.Equal(t, entities.ReferenceSetStatus{Source: entities.ReferenceSourceIANATLDs, GeneratedAt: gen, FetchedAt: now, URL: "https://data.iana.org/TLD/tlds-alpha-by-domain.txt", Entries: 4}, *status)

		amsterdam, err := repo.GetRootTLD(ctx, " Amsterdam ")
		require.NoError(t, err)
		require.NotNil(t, amsterdam)
		assert.Equal(t, "https://rdap.nic.amsterdam/", amsterdam.RDAPBaseURL, "the URL the bootstrap file stored first is there")
		assert.Nil(t, amsterdam.Record, "no record until the walk")

		rf, err := repo.GetRootTLD(ctx, "xn--p1ai")
		require.NoError(t, err)
		require.NotNil(t, rf)
		assert.Equal(t, "рф", rf.ULabel)
		assert.Empty(t, rf.RDAPBaseURL)

		soon, err := repo.GetRootTLD(ctx, "soon")
		require.NoError(t, err)
		assert.Nil(t, soon)
	})

	t.Run("the walk's records", func(t *testing.T) {
		due, err := repo.ListRootTLDsWithoutRecordSince(ctx, now, "", 0)
		require.NoError(t, err)
		assert.Equal(t, []string{"amsterdam", "arpa", "be", "xn--p1ai"}, due, "delegated TLDs only, by name")
		page, err := repo.ListRootTLDsWithoutRecordSince(ctx, now, "arpa", 1)
		require.NoError(t, err)
		assert.Equal(t, []string{"be"}, page, "after the cursor, one page")

		old := now.Add(-10 * 24 * time.Hour)
		require.NoError(t, repo.SaveRootTLDRecord(ctx, record("be", old)))
		require.NoError(t, repo.SaveRootTLDRecord(ctx, record("amsterdam", now)))

		be, err := repo.GetRootTLD(ctx, "be")
		require.NoError(t, err)
		require.NotNil(t, be.Record)
		assert.Equal(t, *record("be", old), *be.Record, "every field of the record reads back")

		amsterdam, err := repo.GetRootTLD(ctx, "amsterdam")
		require.NoError(t, err)
		assert.Equal(t, "https://rdap.nic.amsterdam/", amsterdam.RDAPBaseURL, "the record does not touch the other sources' columns")

		due, err = repo.ListRootTLDsWithoutRecordSince(ctx, now.Add(-7*24*time.Hour), "", 0)
		require.NoError(t, err)
		assert.Equal(t, []string{"arpa", "be", "xn--p1ai"}, due, "never fetched, or fetched before the interval")

		bare, err := entities.NewRootTLDRecord(entities.RootTLDRecord{Name: "arpa", FetchedAt: now})
		require.NoError(t, err)
		require.NoError(t, repo.SaveRootTLDRecord(ctx, bare))
		arpa, err := repo.GetRootTLD(ctx, "arpa")
		require.NoError(t, err)
		require.NotNil(t, arpa.Record)
		assert.Nil(t, arpa.Record.Administrative)
		assert.NotNil(t, arpa.Record.Nameservers)
		assert.Empty(t, arpa.Record.Nameservers)
		assert.Empty(t, arpa.Record.DSRecords)

		status, err := repo.RecordRootRDAPWalk(ctx, "https://rdap.iana.org", now, 1)
		require.NoError(t, err)
		assert.Equal(t, entities.ReferenceSetStatus{Source: entities.ReferenceSourceIANARDAP, GeneratedAt: now, FetchedAt: now, URL: "https://rdap.iana.org", Entries: 3, Rejected: 1}, *status)
		later := now.Add(time.Hour)
		status, err = repo.RecordRootRDAPWalk(ctx, "https://rdap.iana.org", later, 0)
		require.NoError(t, err, "the next walk writes over the header")
		assert.Equal(t, later, status.FetchedAt)
		assert.Zero(t, status.Rejected)
	})

	t.Run("the same list again only records the fetch", func(t *testing.T) {
		again := list(gen, "BE")
		again.FetchedAt = now.Add(time.Hour)
		assert.ErrorIs(t, repo.ReplaceRootTLDList(ctx, again), entities.ErrReferenceStale)
		status, err := repo.SourceStatus(ctx, entities.ReferenceSourceIANATLDs)
		require.NoError(t, err)
		assert.Equal(t, 4, status.Entries, "nothing replaced")
		assert.Equal(t, now.Add(time.Hour), status.FetchedAt)
	})

	t.Run("a newer list keeps what the other sources stored of a TLD still listed", func(t *testing.T) {
		require.NoError(t, repo.ReplaceRootTLDList(ctx, list(gen.Add(24*time.Hour), "AMSTERDAM", "BE", "NEW")))

		be, err := repo.GetRootTLD(ctx, "be")
		require.NoError(t, err)
		require.NotNil(t, be.Record, "its record stands")
		assert.Equal(t, "Manager of be", be.Record.Manager)
		amsterdam, err := repo.GetRootTLD(ctx, "amsterdam")
		require.NoError(t, err)
		assert.Equal(t, "https://rdap.nic.amsterdam/", amsterdam.RDAPBaseURL)
		require.NotNil(t, amsterdam.Record)

		gone, err := repo.GetRootTLD(ctx, "xn--p1ai")
		require.NoError(t, err)
		assert.Nil(t, gone, "a TLD that left the root is no longer one")
		var rows int64
		require.NoError(t, tx.Model(&ReferenceRootTLDRecord{}).Where("name IN ?", []string{"xn--p1ai", "arpa"}).Count(&rows).Error)
		assert.Zero(t, rows, "and neither file listing it, its row is dropped")
		require.NoError(t, tx.Model(&ReferenceRootTLDRecord{}).Where("name = ?", "soon").Count(&rows).Error)
		assert.Equal(t, int64(1), rows, "a name the bootstrap file still lists keeps its row")

		due, err := repo.ListRootTLDsWithoutRecordSince(ctx, now.Add(-7*24*time.Hour), "", 0)
		require.NoError(t, err)
		assert.Equal(t, []string{"be", "new"}, due, "the new TLD is due at once")
	})

	t.Run("a newer bootstrap file replaces every URL", func(t *testing.T) {
		require.NoError(t, repo.ReplaceRDAPBootstrap(ctx, bootstrap(gen.Add(24*time.Hour), map[string]string{"be": "https://rdap.example/be/"})))
		be, err := repo.GetRootTLD(ctx, "be")
		require.NoError(t, err)
		assert.Equal(t, "https://rdap.example/be/", be.RDAPBaseURL)
		require.NotNil(t, be.Record, "the bootstrap file does not touch the record")
		amsterdam, err := repo.GetRootTLD(ctx, "amsterdam")
		require.NoError(t, err)
		assert.Empty(t, amsterdam.RDAPBaseURL, "a TLD the file no longer lists loses its URL")
		var rows int64
		require.NoError(t, tx.Model(&ReferenceRootTLDRecord{}).Where("name = ?", "soon").Count(&rows).Error)
		assert.Zero(t, rows, "a name neither file lists any more is dropped")

		assert.ErrorIs(t, repo.ReplaceRDAPBootstrap(ctx, bootstrap(gen, map[string]string{"amsterdam": "https://old.example/"})), entities.ErrReferenceStale, "never backwards")
	})

	t.Run("a TLD that leaves the root and comes back starts with no record", func(t *testing.T) {
		// be has a record and, since the newer bootstrap file, an RDAP URL
		// that keeps its row when the root list drops it.
		require.NoError(t, repo.ReplaceRootTLDList(ctx, list(gen.Add(48*time.Hour), "AMSTERDAM", "NEW")))
		gone, err := repo.GetRootTLD(ctx, "be")
		require.NoError(t, err)
		assert.Nil(t, gone)
		require.NoError(t, repo.ReplaceRootTLDList(ctx, list(gen.Add(72*time.Hour), "AMSTERDAM", "BE", "NEW")))
		be, err := repo.GetRootTLD(ctx, "be")
		require.NoError(t, err)
		require.NotNil(t, be)
		assert.Equal(t, "https://rdap.example/be/", be.RDAPBaseURL, "what the bootstrap file says stands")
		assert.Nil(t, be.Record, "the record of the delegation before is gone")
		amsterdam, err := repo.GetRootTLD(ctx, "amsterdam")
		require.NoError(t, err)
		assert.NotNil(t, amsterdam.Record, "a TLD that stayed keeps its record")
	})

	t.Run("every source has its own header", func(t *testing.T) {
		statuses, err := repo.Status(ctx)
		require.NoError(t, err)
		sources := make([]string, 0, len(statuses))
		for _, s := range statuses {
			sources = append(sources, s.Source)
		}
		assert.Equal(t, []string{entities.ReferenceSourceIANARDAP, entities.ReferenceSourceIANARDAPBootstrap, entities.ReferenceSourceIANATLDs}, sources)
	})
}
