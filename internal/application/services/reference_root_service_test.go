package services

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// fakeRootStore keeps reference_root_tlds in memory: a row per name, with
// the three sources' columns kept apart as the real table keeps them.
type fakeRootStore struct {
	rows      map[string]*fakeRootRow
	list      *entities.ReferenceSetStatus
	bootstrap *entities.ReferenceSetStatus
	walk      *entities.ReferenceSetStatus
	failSave  map[string]error
}

type fakeRootRow struct {
	tld       entities.RootTLD
	delegated bool
}

func (r *fakeRootStore) row(name string) *fakeRootRow {
	if r.rows == nil {
		r.rows = map[string]*fakeRootRow{}
	}
	if r.rows[name] == nil {
		r.rows[name] = &fakeRootRow{tld: entities.RootTLD{Name: name}}
	}
	return r.rows[name]
}

func (r *fakeRootStore) rootStatus(source string) *entities.ReferenceSetStatus {
	switch source {
	case entities.ReferenceSourceIANATLDs:
		return r.list
	case entities.ReferenceSourceIANARDAPBootstrap:
		return r.bootstrap
	case entities.ReferenceSourceIANARDAP:
		return r.walk
	}
	return nil
}

func (r *fakeRootStore) ReplaceRootTLDList(_ context.Context, list *entities.RootTLDList) error {
	st := list.Status()
	if !st.Supersedes(r.list) {
		r.list.FetchedAt = st.FetchedAt
		return entities.ErrReferenceStale
	}
	for _, row := range r.rows {
		row.delegated = false
	}
	for _, t := range list.TLDs {
		row := r.row(t.Name)
		row.delegated, row.tld.ULabel = true, t.ULabel
	}
	r.list = &st
	return nil
}

func (r *fakeRootStore) ReplaceRDAPBootstrap(_ context.Context, b *entities.RDAPBootstrap) error {
	st := b.Status()
	if !st.Supersedes(r.bootstrap) {
		r.bootstrap.FetchedAt = st.FetchedAt
		return entities.ErrReferenceStale
	}
	for _, row := range r.rows {
		row.tld.RDAPBaseURL = ""
	}
	for _, svc := range b.Services {
		r.row(svc.Name).tld.RDAPBaseURL = svc.BaseURL
	}
	r.bootstrap = &st
	return nil
}

func (r *fakeRootStore) GetRootTLD(_ context.Context, name string) (*entities.RootTLD, error) {
	row := r.rows[name]
	if row == nil || !row.delegated {
		return nil, nil
	}
	t := row.tld
	return &t, nil
}

func (r *fakeRootStore) ListRootTLDsWithoutRecordSince(_ context.Context, before time.Time, after string, limit int) ([]string, error) {
	names := []string{}
	for name, row := range r.rows {
		if row.delegated && name > after && (row.tld.Record == nil || row.tld.Record.FetchedAt.Before(before)) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if limit > 0 && len(names) > limit {
		names = names[:limit]
	}
	return names, nil
}

func (r *fakeRootStore) SaveRootTLDRecord(_ context.Context, record *entities.RootTLDRecord) error {
	if err := r.failSave[record.Name]; err != nil {
		return err
	}
	if row := r.rows[record.Name]; row != nil && row.delegated {
		row.tld.Record = record
	}
	return nil
}

func (r *fakeRootStore) RecordRootRDAPWalk(_ context.Context, url string, endedAt time.Time, rejected int) (*entities.ReferenceSetStatus, error) {
	entries := 0
	for _, row := range r.rows {
		if row.delegated && row.tld.Record != nil {
			entries++
		}
	}
	r.walk = &entities.ReferenceSetStatus{Source: entities.ReferenceSourceIANARDAP, GeneratedAt: endedAt, FetchedAt: endedAt, URL: url, Entries: entries, Rejected: rejected}
	st := *r.walk
	return &st, nil
}

// fakeRootFetcher serves IANA's three sources from memory and remembers
// which TLDs' records it was asked for.
type fakeRootFetcher struct {
	iana        bool
	listAt      time.Time
	names       []string
	bootstrapAt time.Time
	services    map[string]string
	recordErr   map[string]error
	// recordAt is the fetch time of the records served; referenceNow when
	// zero.
	recordAt time.Time
	asked    []string
}

func (f *fakeRootFetcher) FetchRootTLDList(_ context.Context, stored *entities.ReferenceSetStatus) (*entities.RootTLDList, error) {
	if stored != nil && !f.listAt.After(stored.GeneratedAt) {
		return nil, entities.ErrReferenceNotModified
	}
	tlds := make([]entities.RootTLD, 0, len(f.names))
	for _, name := range f.names {
		t, err := entities.NewRootTLD(name)
		if err != nil {
			return nil, err
		}
		tlds = append(tlds, *t)
	}
	return entities.NewRootTLDList(tlds, 0, f.listAt, "https://data.iana.org/TLD/tlds-alpha-by-domain.txt", referenceNow)
}

func (f *fakeRootFetcher) FetchRDAPBootstrap(_ context.Context, stored *entities.ReferenceSetStatus) (*entities.RDAPBootstrap, error) {
	if stored != nil && !f.bootstrapAt.After(stored.GeneratedAt) {
		return nil, entities.ErrReferenceNotModified
	}
	services := make([]entities.RDAPService, 0, len(f.services))
	for name, base := range f.services {
		svc, err := entities.NewRDAPService(name, base)
		if err != nil {
			return nil, err
		}
		services = append(services, *svc)
	}
	return entities.NewRDAPBootstrap(services, 0, f.bootstrapAt, "https://data.iana.org/rdap/dns.json", referenceNow)
}

func (f *fakeRootFetcher) FetchRootTLDRecord(_ context.Context, name string) (*entities.RootTLDRecord, error) {
	f.asked = append(f.asked, name)
	if err := f.recordErr[name]; err != nil {
		return nil, err
	}
	at := f.recordAt
	if at.IsZero() {
		at = referenceNow
	}
	return entities.NewRootTLDRecord(entities.RootTLDRecord{Name: name, Manager: "Manager of " + name, Nameservers: []string{"a.nic." + name}, FetchedAt: at})
}

func (f *fakeRootFetcher) RootRDAPSource() string { return "https://rdap.iana.org" }

// rootService is a service over IANA's sources with a walk that does not
// wait; waits records what it would have waited.
func rootService(repo *fakeReferenceRepo, fetcher *fakeReferenceFetcher) (svc *ReferenceService, waits *[]time.Duration) {
	fetcher.iana = true
	svc = newReferenceService(repo, fetcher)
	waits = &[]time.Duration{}
	svc.wait = func(_ context.Context, d time.Duration) error {
		*waits = append(*waits, d)
		return nil
	}
	return svc, waits
}

func rootFetcher() *fakeReferenceFetcher {
	gen := referenceNow.Add(-3 * time.Hour)
	return &fakeReferenceFetcher{generatedAt: gen, contracts: referenceContracts(), fakeRootFetcher: fakeRootFetcher{
		listAt: gen, names: []string{"AMSTERDAM", "ARPA", "BE", "XN--3DS443G", "XN--P1AI"},
		bootstrapAt: gen, services: map[string]string{"amsterdam": "https://rdap.nic.amsterdam/"},
	}}
}

func TestReferenceService_RefreshIANAFiles(t *testing.T) {
	ctx := context.Background()
	repo, fetcher := &fakeReferenceRepo{}, rootFetcher()
	svc, _ := rootService(repo, fetcher)

	result, err := svc.Refresh(ctx)
	require.NoError(t, err)
	outcomes := map[string]string{}
	for _, s := range result.Sources {
		outcomes[s.Source] = s.Outcome
	}
	assert.Equal(t, map[string]string{
		entities.ReferenceSourceICANNGTLDs:            queries.ReferenceRefreshed,
		entities.ReferenceSourceIANATLDs:              queries.ReferenceRefreshed,
		entities.ReferenceSourceIANARDAPBootstrap:     queries.ReferenceRefreshed,
		entities.ReferenceSourceIANARDAP:              queries.ReferenceDeferred,
		entities.ReferenceSourcePublicSuffixList:      queries.ReferenceDisabled,
		entities.ReferenceSourceICANNGTLDApplications: queries.ReferenceUploaded,
		entities.ReferenceSourceIANARegistrars:        queries.ReferenceDisabled,
		entities.ReferenceSourceICANNRegistrars:       queries.ReferenceDisabled,
		entities.ReferenceSourceICANNSpec5:            queries.ReferenceDisabled,
	}, outcomes, "the files are fetched; the walk is left to the worker")
	assert.Empty(t, fetcher.asked, "a refresh on request never asks IANA's RDAP service")
	assert.Equal(t, 5, repo.list.Entries)

	t.Run("the same generations again are unchanged", func(t *testing.T) {
		result, err := svc.Refresh(ctx)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceUnchanged, result.Sources[1].Outcome)
		assert.Equal(t, queries.ReferenceUnchanged, result.Sources[2].Outcome)
	})

	t.Run("a TLD that leaves the root stops being a root TLD", func(t *testing.T) {
		fetcher.listAt, fetcher.names = fetcher.listAt.Add(time.Hour), []string{"AMSTERDAM", "BE"}
		_, err := svc.Refresh(ctx)
		require.NoError(t, err)
		gone, err := repo.GetRootTLD(ctx, "arpa")
		require.NoError(t, err)
		assert.Nil(t, gone)
	})
}

func TestReferenceService_RefreshRootRDAP(t *testing.T) {
	ctx := context.Background()
	seeded := func() (*fakeReferenceRepo, *fakeReferenceFetcher, *ReferenceService, *[]time.Duration) {
		repo, fetcher := &fakeReferenceRepo{}, rootFetcher()
		svc, waits := rootService(repo, fetcher)
		_, err := svc.Refresh(ctx)
		require.NoError(t, err)
		return repo, fetcher, svc, waits
	}
	all := []string{"amsterdam", "arpa", "be", "xn--3ds443g", "xn--p1ai"}

	t.Run("the first walk fetches every delegated TLD, one request a second at most", func(t *testing.T) {
		repo, fetcher, svc, waits := seeded()
		var seen []string
		r, err := svc.RefreshRootRDAP(ctx, "", func(name string) { seen = append(seen, name) })
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceRefreshed, r.Outcome)
		assert.Equal(t, 5, r.Fetched)
		assert.Zero(t, r.Missed)
		assert.Equal(t, all, fetcher.asked, "by name")
		assert.Equal(t, all, seen, "progress names each TLD dealt with")
		assert.Equal(t, []time.Duration{time.Second, time.Second, time.Second, time.Second}, *waits, "a wait before every request but the first")
		require.NotNil(t, r.Status)
		assert.Equal(t, 5, r.Status.Entries)
		assert.Equal(t, "https://rdap.iana.org", r.Status.URL)
		assert.Equal(t, referenceNow, repo.walk.FetchedAt)
	})

	t.Run("records that are fresh enough are not asked for again", func(t *testing.T) {
		_, fetcher, svc, _ := seeded()
		_, err := svc.RefreshRootRDAP(ctx, "", nil)
		require.NoError(t, err)
		fetcher.asked = nil
		svc.now = func() time.Time { return referenceNow.Add(6 * 24 * time.Hour) }
		r, err := svc.RefreshRootRDAP(ctx, "", nil)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceUnchanged, r.Outcome)
		assert.Empty(t, fetcher.asked)

		svc.now = func() time.Time { return referenceNow.Add(8 * 24 * time.Hour) }
		r, err = svc.RefreshRootRDAP(ctx, "", nil)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceRefreshed, r.Outcome)
		assert.Equal(t, all, fetcher.asked, "past the interval every record is due")
	})

	t.Run("a TLD new to the root is fetched by the next walk", func(t *testing.T) {
		_, fetcher, svc, _ := seeded()
		_, err := svc.RefreshRootRDAP(ctx, "", nil)
		require.NoError(t, err)
		fetcher.asked = nil
		fetcher.listAt, fetcher.names = fetcher.listAt.Add(time.Hour), append(fetcher.names, "NEW")
		_, err = svc.Refresh(ctx)
		require.NoError(t, err)
		r, err := svc.RefreshRootRDAP(ctx, "", nil)
		require.NoError(t, err)
		assert.Equal(t, []string{"new"}, fetcher.asked)
		assert.Equal(t, 6, r.Status.Entries)
	})

	t.Run("a TLD whose request fails keeps its record and does not fail the walk", func(t *testing.T) {
		repo, fetcher, svc, _ := seeded()
		_, err := svc.RefreshRootRDAP(ctx, "", nil)
		require.NoError(t, err)
		later := referenceNow.Add(8 * 24 * time.Hour)
		svc.now = func() time.Time { return later }
		fetcher.recordAt = later
		fetcher.recordErr = map[string]error{"be": entities.ErrReferenceFetch}
		r, err := svc.RefreshRootRDAP(ctx, "", nil)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceRefreshed, r.Outcome)
		assert.Equal(t, 4, r.Fetched)
		assert.Equal(t, 1, r.Missed)
		assert.Equal(t, 1, r.Status.Rejected)
		be, err := repo.GetRootTLD(ctx, "be")
		require.NoError(t, err)
		require.NotNil(t, be.Record, "the record it had stands")
		assert.Equal(t, "Manager of be", be.Record.Manager)

		// It is still due, so the next walk asks for it and for nothing else.
		fetcher.asked, fetcher.recordErr = nil, nil
		_, err = svc.RefreshRootRDAP(ctx, "", nil)
		require.NoError(t, err)
		assert.Equal(t, []string{"be"}, fetcher.asked)
	})

	t.Run("a store that fails for one TLD is that TLD's miss", func(t *testing.T) {
		repo, _, svc, _ := seeded()
		repo.failSave = map[string]error{"arpa": errors.New("value too long")}
		r, err := svc.RefreshRootRDAP(ctx, "", nil)
		require.NoError(t, err)
		assert.Equal(t, 1, r.Missed)
	})

	t.Run("a service that stops answering stops the walk", func(t *testing.T) {
		_, fetcher, svc, _ := seeded()
		fetcher.names = []string{"A1", "A2", "A3", "A4", "A5", "A6", "A7"}
		fetcher.listAt = fetcher.listAt.Add(time.Hour)
		_, err := svc.Refresh(ctx)
		require.NoError(t, err)
		fetcher.recordErr = map[string]error{}
		for _, n := range []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7"} {
			fetcher.recordErr[n] = entities.ErrReferenceFetch
		}
		r, err := svc.RefreshRootRDAP(ctx, "", nil)
		require.ErrorIs(t, err, entities.ErrReferenceFetch)
		assert.Equal(t, queries.ReferenceFailed, r.Outcome)
		assert.Len(t, fetcher.asked, 5, "five in a row and no more")
	})

	t.Run("a walk resumes after the TLD it is given", func(t *testing.T) {
		_, fetcher, svc, _ := seeded()
		r, err := svc.RefreshRootRDAP(ctx, "be", nil)
		require.NoError(t, err)
		assert.Equal(t, []string{"xn--3ds443g", "xn--p1ai"}, fetcher.asked)
		assert.Equal(t, 2, r.Fetched)
	})

	t.Run("a walk that resumes with nothing left to ask for is still recorded", func(t *testing.T) {
		repo, fetcher, svc, _ := seeded()
		// The attempt before stored every record and stopped before it
		// could record the walk.
		for _, name := range all {
			record, err := fetcher.FetchRootTLDRecord(ctx, name)
			require.NoError(t, err)
			require.NoError(t, repo.SaveRootTLDRecord(ctx, record))
		}
		fetcher.asked = nil
		require.Nil(t, repo.walk)
		r, err := svc.RefreshRootRDAP(ctx, "xn--p1ai", nil)
		require.NoError(t, err)
		assert.Empty(t, fetcher.asked)
		assert.Equal(t, queries.ReferenceRefreshed, r.Outcome)
		require.NotNil(t, repo.walk, "the status says the records are there")
		assert.Equal(t, 5, r.Status.Entries)
	})

	t.Run("a walk that gives up records what it stored", func(t *testing.T) {
		repo, fetcher, svc, _ := seeded()
		fetcher.names = []string{"A0", "B1", "B2", "B3", "B4", "B5", "C0"}
		fetcher.listAt = fetcher.listAt.Add(time.Hour)
		_, err := svc.Refresh(ctx)
		require.NoError(t, err)
		fetcher.recordErr = map[string]error{}
		for _, n := range []string{"b1", "b2", "b3", "b4", "b5"} {
			fetcher.recordErr[n] = entities.ErrReferenceFetch
		}
		_, err = svc.RefreshRootRDAP(ctx, "", nil)
		require.Error(t, err)
		require.NotNil(t, repo.walk, "one record was stored before the service stopped answering")
		assert.Equal(t, 1, repo.walk.Entries)
		assert.Equal(t, 5, repo.walk.Rejected)
	})

	t.Run("TLDs the service has no valid record of do not stop the walk", func(t *testing.T) {
		_, fetcher, svc, _ := seeded()
		fetcher.names = []string{"A1", "A2", "A3", "A4", "A5", "A6", "A7"}
		fetcher.listAt = fetcher.listAt.Add(time.Hour)
		_, err := svc.Refresh(ctx)
		require.NoError(t, err)
		fetcher.recordErr = map[string]error{
			"a1": fmt.Errorf("%w: %w", entities.ErrReferenceFetch, entities.ErrReferenceNotFound),
			"a2": entities.ErrReferenceEntryInvalid, "a3": entities.ErrReferenceMalformed,
			"a4": entities.ErrReferenceEntryInvalid, "a5": entities.ErrReferenceEntryInvalid, "a6": entities.ErrReferenceEntryInvalid,
		}
		r, err := svc.RefreshRootRDAP(ctx, "", nil)
		require.NoError(t, err, "six answers in a row that are not a record: the service is answering")
		assert.Equal(t, 6, r.Missed)
		assert.Equal(t, 1, r.Fetched)
		assert.Len(t, fetcher.asked, 7)
	})

	t.Run("a walk that is cancelled stops between two requests", func(t *testing.T) {
		_, fetcher, svc, _ := seeded()
		svc.wait = func(context.Context, time.Duration) error { return context.Canceled }
		r, err := svc.RefreshRootRDAP(ctx, "", nil)
		require.ErrorIs(t, err, context.Canceled)
		assert.Equal(t, queries.ReferenceFailed, r.Outcome)
		assert.Len(t, fetcher.asked, 1)
	})

	t.Run("a source turned off is not walked", func(t *testing.T) {
		_, fetcher, svc, _ := seeded()
		fetcher.iana = false
		r, err := svc.RefreshRootRDAP(ctx, "", nil)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceDisabled, r.Outcome)
		assert.Empty(t, fetcher.asked)
	})

	t.Run("the walk reads the names a page at a time", func(t *testing.T) {
		_, fetcher, svc, _ := seeded()
		names := make([]string, 0, rootRDAPPage+50)
		for i := 0; i < rootRDAPPage+50; i++ {
			names = append(names, "t"+string(rune('a'+i/26/26))+string(rune('a'+i/26%26))+string(rune('a'+i%26)))
		}
		fetcher.names, fetcher.listAt = names, fetcher.listAt.Add(time.Hour)
		_, err := svc.Refresh(ctx)
		require.NoError(t, err)
		r, err := svc.RefreshRootRDAP(ctx, "", nil)
		require.NoError(t, err)
		assert.Equal(t, rootRDAPPage+50, r.Fetched)
	})
}

func TestReferenceService_LookupTLD_Root(t *testing.T) {
	ctx := context.Background()
	repo, fetcher := &fakeReferenceRepo{}, rootFetcher()
	svc, _ := rootService(repo, fetcher)

	t.Run("with only the root list, nothing is suggested", func(t *testing.T) {
		repo, fetcher := &fakeReferenceRepo{}, rootFetcher()
		fetcher.off = true
		svc, _ := rootService(repo, fetcher)
		_, err := svc.Refresh(ctx)
		require.NoError(t, err)
		ref, err := svc.LookupTLD(ctx, "be")
		require.NoError(t, err)
		require.NotNil(t, ref.RootTLD)
		assert.Empty(t, ref.SuggestedType, "without gtlds.json nothing is known to have no agreement")
	})

	_, err := svc.Refresh(ctx)
	require.NoError(t, err)

	t.Run("before the walk a root TLD has no record, and the lookup does not fetch one", func(t *testing.T) {
		ref, err := svc.LookupTLD(ctx, "be")
		require.NoError(t, err)
		require.NotNil(t, ref.RootTLD)
		assert.Nil(t, ref.RootTLD.Record)
		assert.Nil(t, ref.IANARDAP)
		assert.Empty(t, fetcher.asked, "a lookup never asks a publisher")
	})

	_, err = svc.RefreshRootRDAP(ctx, "", nil)
	require.NoError(t, err)
	fetcher.asked = nil

	cases := []struct {
		name, ask string
		contract  bool
		root      bool
		suggested entities.TLDType
	}{
		{"a gTLD is generic", "amsterdam", true, true, entities.TLDTypeGTLD},
		{"an IDN gTLD is generic", "xn--3ds443g", true, true, entities.TLDTypeGTLD},
		{"a two-letter root TLD with no agreement is a ccTLD", "be", false, true, entities.TLDTypeCCTLD},
		{"an IDN root TLD with no agreement is a ccTLD", "xn--p1ai", false, true, entities.TLDTypeCCTLD},
		{"an IDN ccTLD asked for in Unicode", "рф", false, true, entities.TLDTypeCCTLD},
		{"a root TLD that is neither gets no suggestion", "arpa", false, true, ""},
		{"a name in no source gets no suggestion", "example", false, false, ""},
		{"two letters that are not in the root get no suggestion", "zz", false, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ref, err := svc.LookupTLD(ctx, tc.ask)
			require.NoError(t, err)
			assert.Equal(t, tc.contract, ref.GTLDContract != nil)
			assert.Equal(t, tc.root, ref.RootTLD != nil)
			assert.Equal(t, tc.suggested, ref.SuggestedType)
			assert.NotNil(t, ref.IANATLDs)
			assert.NotNil(t, ref.IANARDAPBootstrap)
			assert.NotNil(t, ref.IANARDAP)
		})
	}

	t.Run("each fact beside its source", func(t *testing.T) {
		ref, err := svc.LookupTLD(ctx, "amsterdam")
		require.NoError(t, err)
		assert.Equal(t, "https://rdap.nic.amsterdam/", ref.RootTLD.RDAPBaseURL)
		require.NotNil(t, ref.RootTLD.Record)
		assert.Equal(t, "Manager of amsterdam", ref.RootTLD.Record.Manager)
		assert.Equal(t, referenceNow, ref.RootTLD.Record.FetchedAt)
		assert.Equal(t, 5, ref.IANATLDs.Entries)
		assert.Equal(t, 1, ref.IANARDAPBootstrap.Entries)
		assert.Equal(t, 5, ref.IANARDAP.Entries)
		p1ai, err := svc.LookupTLD(ctx, "xn--p1ai")
		require.NoError(t, err)
		assert.Equal(t, "рф", p1ai.RootTLD.ULabel)
		assert.Empty(t, fetcher.asked, "a lookup never asks a publisher")
	})
}
