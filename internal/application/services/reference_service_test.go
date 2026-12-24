package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

var referenceNow = time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)

// fakeReferenceRepo keeps gtlds.json in memory and decides staleness as the
// real repository does under its lock.
type fakeReferenceRepo struct {
	gtlds     *entities.GTLDContractSet
	failStore error
	failRead  error
	marked    []time.Time
	fakeRootStore
	fakeApplicationsStore
	fakePublicSuffixStore
	fakeListStore
	fakeRegistrarsStore
	fakeLookupStore
}

func (r *fakeReferenceRepo) ReplaceGTLDContracts(_ context.Context, set *entities.GTLDContractSet) error {
	if r.failStore != nil {
		return r.failStore
	}
	if r.gtlds != nil {
		stored := r.gtlds.Status()
		if !set.Status().Supersedes(&stored) {
			r.gtlds.FetchedAt = set.FetchedAt
			return entities.ErrReferenceStale
		}
	}
	r.gtlds = set
	return nil
}

func (r *fakeReferenceRepo) GetGTLDContract(_ context.Context, name string) (*entities.GTLDContract, error) {
	if r.gtlds == nil {
		return nil, nil
	}
	for _, c := range r.gtlds.Contracts {
		if c.Name == name {
			return &c, nil
		}
	}
	return nil, nil
}

func (r *fakeReferenceRepo) ListGTLDOperators(_ context.Context, q queries.ListReferenceOperatorsQuery) ([]entities.ReferenceOperator, error) {
	return []entities.ReferenceOperator{{Name: "searched:" + q.Search}}, nil
}

func (r *fakeReferenceRepo) MarkFetched(_ context.Context, source string, at time.Time) error {
	if source == entities.ReferenceSourcePublicSuffixList {
		r.markSuffixesFetched(at)
		return nil
	}
	if entities.ReferenceSourceGuarded(source) {
		r.markListFetched(source, at)
		return nil
	}
	if source == entities.ReferenceSourceICANNRegistrars {
		r.markRegistrarsFetched(at)
		return nil
	}
	r.marked = append(r.marked, at)
	if r.gtlds != nil {
		r.gtlds.FetchedAt = at
	}
	return nil
}

func (r *fakeReferenceRepo) SourceStatus(_ context.Context, source string) (*entities.ReferenceSetStatus, error) {
	if r.failRead != nil {
		return nil, r.failRead
	}
	if source == entities.ReferenceSourceICANNGTLDApplications {
		return r.applicationsStatus(), nil
	}
	if source == entities.ReferenceSourcePublicSuffixList {
		return r.suffixesStatus(), nil
	}
	if entities.ReferenceSourceGuarded(source) {
		return r.listStatus(source), nil
	}
	if source == entities.ReferenceSourceICANNRegistrars {
		return r.registrarsStatus(), nil
	}
	if source != entities.ReferenceSourceICANNGTLDs {
		return r.rootStatus(source), nil
	}
	if r.gtlds == nil {
		return nil, nil
	}
	st := r.gtlds.Status()
	return &st, nil
}

func (r *fakeReferenceRepo) Status(ctx context.Context) ([]entities.ReferenceSetStatus, error) {
	out := []entities.ReferenceSetStatus{}
	for _, source := range entities.ReferenceSources() {
		st, err := r.SourceStatus(ctx, source)
		if err != nil {
			return nil, err
		}
		if st != nil {
			out = append(out, *st)
		}
	}
	return out, nil
}

// fakeReferenceFetcher answers with a set generated at generatedAt, or "not
// modified" when the caller already holds that generation.
type fakeReferenceFetcher struct {
	off         bool
	generatedAt time.Time
	contracts   []entities.GTLDContract
	err         error
	calls       int
	sawStored   *entities.ReferenceSetStatus
	fakeRootFetcher
	fakePublicSuffixFetcher
	fakeListFetcher
	fakeRegistrarsFetcher
}

func (f *fakeReferenceFetcher) Enabled(source string) bool {
	if entities.ReferenceSourceGuarded(source) {
		return f.lists
	}
	if source == entities.ReferenceSourcePublicSuffixList {
		return f.suffixes
	}
	if source == entities.ReferenceSourceICANNRegistrars {
		return f.accredited
	}
	if source != entities.ReferenceSourceICANNGTLDs {
		return f.iana
	}
	return !f.off
}

func (f *fakeReferenceFetcher) FetchGTLDContracts(_ context.Context, stored *entities.ReferenceSetStatus) (*entities.GTLDContractSet, error) {
	f.calls++
	f.sawStored = stored
	if f.err != nil {
		return nil, f.err
	}
	if stored != nil && !f.generatedAt.After(stored.GeneratedAt) {
		return nil, entities.ErrReferenceNotModified
	}
	return entities.NewGTLDContractSet(f.contracts, 0, f.generatedAt, "https://www.icann.org/gtlds.json", referenceNow)
}

func referenceContracts() []entities.GTLDContract {
	day := time.Date(2014, 12, 25, 0, 0, 0, 0, time.UTC)
	return []entities.GTLDContract{
		{Name: "amsterdam", RegistryOperator: "Gemeente Amsterdam", DelegatedOn: &day},
		{Name: "xn--3ds443g", ULabel: "在线", RegistryOperator: "Beijing TLD Registry Technology Limited", DelegatedOn: &day},
	}
}

func newReferenceService(repo *fakeReferenceRepo, fetcher *fakeReferenceFetcher) *ReferenceService {
	svc := NewReferenceService(repo, fetcher)
	svc.now = func() time.Time { return referenceNow }
	return svc
}

func TestReferenceService_Refresh(t *testing.T) {
	ctx := context.Background()
	gen := referenceNow.Add(-20 * time.Hour)

	t.Run("first refresh stores the set", func(t *testing.T) {
		repo, fetcher := &fakeReferenceRepo{}, &fakeReferenceFetcher{generatedAt: gen, contracts: referenceContracts()}
		result, err := newReferenceService(repo, fetcher).Refresh(ctx)
		require.NoError(t, err)
		require.Len(t, result.Sources, len(entities.ReferenceSources()), "every known source is reported")
		assert.Equal(t, queries.ReferenceRefreshed, result.Sources[0].Outcome)
		assert.Equal(t, 2, result.Sources[0].Status.Entries)
		assert.Equal(t, 1, result.Refreshed())
		assert.Nil(t, fetcher.sawStored, "nothing stored, nothing to be conditional on")
		assert.NotNil(t, repo.gtlds)
	})

	t.Run("the publisher has nothing newer", func(t *testing.T) {
		repo, fetcher := &fakeReferenceRepo{}, &fakeReferenceFetcher{generatedAt: gen, contracts: referenceContracts()}
		svc := newReferenceService(repo, fetcher)
		_, err := svc.Refresh(ctx)
		require.NoError(t, err)
		later := referenceNow.Add(24 * time.Hour)
		svc.now = func() time.Time { return later }

		result, err := svc.Refresh(ctx)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceUnchanged, result.Sources[0].Outcome)
		require.NotNil(t, fetcher.sawStored, "the stored generation makes the request conditional")
		assert.Equal(t, gen, fetcher.sawStored.GeneratedAt)
		assert.Equal(t, []time.Time{later}, repo.marked, "the fetch is recorded")
		assert.Equal(t, later, result.Sources[0].Status.FetchedAt)
		assert.Zero(t, result.Refreshed())
	})

	t.Run("a set the repository finds stale is unchanged, not failed", func(t *testing.T) {
		repo := &fakeReferenceRepo{}
		svc := newReferenceService(repo, &fakeReferenceFetcher{generatedAt: gen, contracts: referenceContracts()})
		_, err := svc.Refresh(ctx)
		require.NoError(t, err)
		// A mirror that ignores the condition and serves an older file.
		svc.fetcher = &staleFetcher{generatedAt: gen.Add(-time.Hour)}
		result, err := svc.Refresh(ctx)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceUnchanged, result.Sources[0].Outcome)
		assert.Equal(t, gen, repo.gtlds.GeneratedAt, "never backwards")
	})

	t.Run("a newer generation replaces the stored one", func(t *testing.T) {
		repo, fetcher := &fakeReferenceRepo{}, &fakeReferenceFetcher{generatedAt: gen, contracts: referenceContracts()}
		svc := newReferenceService(repo, fetcher)
		_, err := svc.Refresh(ctx)
		require.NoError(t, err)
		fetcher.generatedAt, fetcher.contracts = gen.Add(24*time.Hour), referenceContracts()[:1]
		result, err := svc.Refresh(ctx)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceRefreshed, result.Sources[0].Outcome)
		assert.Len(t, repo.gtlds.Contracts, 1)
	})

	t.Run("a failed fetch keeps what was stored and is reported", func(t *testing.T) {
		repo, fetcher := &fakeReferenceRepo{}, &fakeReferenceFetcher{generatedAt: gen, contracts: referenceContracts()}
		svc := newReferenceService(repo, fetcher)
		_, err := svc.Refresh(ctx)
		require.NoError(t, err)
		fetcher.err = entities.ErrReferenceFetch
		result, err := svc.Refresh(ctx)
		require.Error(t, err)
		assert.Contains(t, err.Error(), entities.ReferenceSourceICANNGTLDs)
		assert.Equal(t, queries.ReferenceFailed, result.Sources[0].Outcome)
		assert.Equal(t, 1, result.Failed())
		require.NotNil(t, result.Sources[0].Status, "the stored status is still reported")
		assert.Len(t, repo.gtlds.Contracts, 2)
	})

	t.Run("a failed store is reported", func(t *testing.T) {
		repo := &fakeReferenceRepo{failStore: errors.New("disk full")}
		result, err := newReferenceService(repo, &fakeReferenceFetcher{generatedAt: gen, contracts: referenceContracts()}).Refresh(ctx)
		require.Error(t, err)
		assert.Equal(t, queries.ReferenceFailed, result.Sources[0].Outcome)
		assert.Contains(t, result.Sources[0].Error, "disk full")
	})

	t.Run("a source turned off is not fetched", func(t *testing.T) {
		fetcher := &fakeReferenceFetcher{off: true}
		result, err := newReferenceService(&fakeReferenceRepo{}, fetcher).Refresh(ctx)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceDisabled, result.Sources[0].Outcome)
		assert.Zero(t, fetcher.calls)
	})

	t.Run("no fetcher at all", func(t *testing.T) {
		svc := NewReferenceService(&fakeReferenceRepo{}, nil)
		result, err := svc.Refresh(ctx)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceDisabled, result.Sources[0].Outcome)
	})
}

// staleFetcher serves a generation whatever the caller holds.
type staleFetcher struct {
	generatedAt time.Time
	fakeRootFetcher
	fakePublicSuffixFetcher
	fakeListFetcher
	fakeRegistrarsFetcher
}

func (f *staleFetcher) Enabled(source string) bool {
	return source == entities.ReferenceSourceICANNGTLDs
}
func (f *staleFetcher) FetchGTLDContracts(context.Context, *entities.ReferenceSetStatus) (*entities.GTLDContractSet, error) {
	return entities.NewGTLDContractSet(referenceContracts()[:1], 0, f.generatedAt, "https://mirror.example/gtlds.json", referenceNow)
}

func TestReferenceService_Status(t *testing.T) {
	ctx := context.Background()
	repo, fetcher := &fakeReferenceRepo{}, &fakeReferenceFetcher{generatedAt: referenceNow.Add(-time.Hour), contracts: referenceContracts()}
	svc := newReferenceService(repo, fetcher)

	status, err := svc.Status(ctx)
	require.NoError(t, err)
	require.Len(t, status, len(entities.ReferenceSources()), "every known source, fetched or not")
	assert.Equal(t, entities.ReferenceSourceICANNGTLDs, status[0].Source)
	assert.True(t, status[0].Enabled)
	assert.Nil(t, status[0].Stored)

	_, err = svc.Refresh(ctx)
	require.NoError(t, err)
	status, err = svc.Status(ctx)
	require.NoError(t, err)
	require.NotNil(t, status[0].Stored)
	assert.Equal(t, 2, status[0].Stored.Entries)

	fetcher.off = true
	status, err = svc.Status(ctx)
	require.NoError(t, err)
	assert.False(t, status[0].Enabled)
	assert.NotNil(t, status[0].Stored, "turning a source off does not hide what was stored")
}

func TestReferenceService_LookupTLD(t *testing.T) {
	ctx := context.Background()
	repo := &fakeReferenceRepo{}
	svc := newReferenceService(repo, &fakeReferenceFetcher{generatedAt: referenceNow.Add(-time.Hour), contracts: referenceContracts()})

	t.Run("before any fetch nothing is known, and that is visible", func(t *testing.T) {
		ref, err := svc.LookupTLD(ctx, "amsterdam")
		require.NoError(t, err)
		assert.Equal(t, "amsterdam", ref.Name)
		assert.Nil(t, ref.GTLDContract)
		assert.Nil(t, ref.ICANNGTLDs, "no status: not known yet, as opposed to not listed")
	})

	_, err := svc.Refresh(ctx)
	require.NoError(t, err)

	t.Run("a contracted gTLD", func(t *testing.T) {
		ref, err := svc.LookupTLD(ctx, " .Amsterdam ")
		require.NoError(t, err)
		require.NotNil(t, ref.GTLDContract)
		assert.Equal(t, "Gemeente Amsterdam", ref.GTLDContract.RegistryOperator)
		require.NotNil(t, ref.ICANNGTLDs, "the fact carries its source's freshness")
		assert.Equal(t, 2, ref.ICANNGTLDs.Entries)
	})

	t.Run("an IDN asked for in Unicode", func(t *testing.T) {
		ref, err := svc.LookupTLD(ctx, "在线")
		require.NoError(t, err)
		assert.Equal(t, "xn--3ds443g", ref.Name)
		require.NotNil(t, ref.GTLDContract)
	})

	t.Run("a TLD the source does not list", func(t *testing.T) {
		ref, err := svc.LookupTLD(ctx, "be")
		require.NoError(t, err)
		assert.Nil(t, ref.GTLDContract)
		assert.NotNil(t, ref.ICANNGTLDs, "fetched, and not listed")
	})

	t.Run("not a domain name", func(t *testing.T) {
		for _, name := range []string{"co..uk", "two words", " "} {
			_, err := svc.LookupTLD(ctx, name)
			assert.ErrorIs(t, err, entities.ErrReferenceEntryInvalid, name)
		}
	})

	t.Run("a read failure is an error, not an empty answer", func(t *testing.T) {
		repo.failRead = errors.New("connection reset")
		defer func() { repo.failRead = nil }()
		_, err := svc.LookupTLD(ctx, "amsterdam")
		assert.Error(t, err)
	})
}

func TestReferenceService_SearchOperators(t *testing.T) {
	svc := newReferenceService(&fakeReferenceRepo{}, &fakeReferenceFetcher{})
	ops, err := svc.SearchOperators(context.Background(), queries.ListReferenceOperatorsQuery{Search: "verisign", PageSize: 5})
	require.NoError(t, err)
	require.Len(t, ops, 1)
	assert.Equal(t, "searched:verisign", ops[0].Name)
}
