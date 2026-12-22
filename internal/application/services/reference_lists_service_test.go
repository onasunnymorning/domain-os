package services

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// fakeListStore keeps the two guarded lists in memory with their headers,
// replaced whole and guarded as the real tables are.
type fakeListStore struct {
	registrars   []*entities.IANARegistrar
	labels       []*entities.Spec5Label
	listStatuses map[string]*entities.ReferenceSetStatus
	failLists    error
	forcedLists  []bool
}

func (r *fakeListStore) listStatus(source string) *entities.ReferenceSetStatus {
	return r.listStatuses[source]
}

func (r *fakeListStore) markListFetched(source string, at time.Time) {
	if st := r.listStatuses[source]; st != nil {
		st.FetchedAt = at
	}
}

func (r *fakeListStore) keep(status entities.ReferenceSetStatus, stored int, allowShrink bool) error {
	r.forcedLists = append(r.forcedLists, allowShrink)
	if r.failLists != nil {
		return r.failLists
	}
	if err := entities.CheckReferenceReplacement(stored, status.Entries, allowShrink); err != nil {
		return err
	}
	if r.listStatuses == nil {
		r.listStatuses = map[string]*entities.ReferenceSetStatus{}
	}
	r.listStatuses[status.Source] = &status
	return nil
}

func (r *fakeListStore) ReplaceIANARegistrars(_ context.Context, set *entities.IANARegistrarSet, allowShrink bool) error {
	if err := r.keep(set.Status(), len(r.registrars), allowShrink); err != nil {
		return err
	}
	r.registrars = set.Registrars
	return nil
}

func (r *fakeListStore) ReplaceSpec5Labels(_ context.Context, set *entities.Spec5LabelSet, allowShrink bool) error {
	if err := r.keep(set.Status(), len(r.labels), allowShrink); err != nil {
		return err
	}
	r.labels = set.Labels
	return nil
}

// fakeListFetcher answers with lists of the given lengths changed at
// listChangedAt, or "not modified" to a caller that holds that change.
type fakeListFetcher struct {
	lists         bool
	listChangedAt time.Time
	registrarN    int
	labelN        int
	listErr       error
	listCalls     int
	listSaw       []*entities.ReferenceSetStatus
}

func (f *fakeListFetcher) listAsked(stored *entities.ReferenceSetStatus) error {
	f.listCalls++
	f.listSaw = append(f.listSaw, stored)
	if f.listErr != nil {
		return f.listErr
	}
	if stored != nil && !f.listChangedAt.After(stored.GeneratedAt) {
		return entities.ErrReferenceNotModified
	}
	return nil
}

func (f *fakeListFetcher) FetchIANARegistrars(_ context.Context, stored *entities.ReferenceSetStatus) (*entities.IANARegistrarSet, error) {
	if err := f.listAsked(stored); err != nil {
		return nil, err
	}
	registrars := make([]*entities.IANARegistrar, f.registrarN)
	for i := range registrars {
		registrars[i] = &entities.IANARegistrar{GurID: i + 1, Name: fmt.Sprintf("Registrar %d", i+1), Status: entities.IANARegistrarStatusAccredited}
	}
	return &entities.IANARegistrarSet{Registrars: registrars, GeneratedAt: f.listChangedAt, FetchedAt: referenceNow, URL: "https://www.iana.org/registrar-ids.xml"}, nil
}

func (f *fakeListFetcher) FetchSpec5Labels(_ context.Context, stored *entities.ReferenceSetStatus) (*entities.Spec5LabelSet, error) {
	if err := f.listAsked(stored); err != nil {
		return nil, err
	}
	labels := make([]*entities.Spec5Label, f.labelN)
	for i := range labels {
		labels[i] = &entities.Spec5Label{Label: fmt.Sprintf("label-%d", i), Type: "igo"}
	}
	return &entities.Spec5LabelSet{Labels: labels, GeneratedAt: f.listChangedAt, FetchedAt: referenceNow, URL: "https://www.icann.org/ReservedNames.xml"}, nil
}

func newListService() (*ReferenceService, *fakeReferenceRepo, *fakeReferenceFetcher) {
	repo := &fakeReferenceRepo{}
	fetcher := &fakeReferenceFetcher{off: true}
	fetcher.lists, fetcher.listChangedAt, fetcher.registrarN, fetcher.labelN = true, referenceNow.Add(-time.Hour), 1000, 500
	svc := NewReferenceService(repo, fetcher)
	svc.now = func() time.Time { return referenceNow }
	return svc, repo, fetcher
}

func TestReferenceService_RefreshSource_GuardedLists(t *testing.T) {
	ctx := context.Background()
	const directory, spec5 = entities.ReferenceSourceIANARegistrars, entities.ReferenceSourceICANNSpec5

	t.Run("a first load is stored with its freshness, and an unchanged list is not fetched again", func(t *testing.T) {
		svc, repo, fetcher := newListService()
		r, err := svc.RefreshSource(ctx, directory, false)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceRefreshed, r.Outcome)
		require.NotNil(t, r.Status)
		assert.Equal(t, 1000, r.Status.Entries)
		assert.Equal(t, fetcher.listChangedAt, r.Status.GeneratedAt)
		assert.Len(t, repo.registrars, 1000)
		assert.Nil(t, fetcher.listSaw[0], "nothing stored, so the request is unconditional")

		svc.now = func() time.Time { return referenceNow.Add(time.Hour) }
		r, err = svc.RefreshSource(ctx, directory, false)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceUnchanged, r.Outcome)
		require.NotNil(t, fetcher.listSaw[1], "the stored status makes the request conditional")
		assert.Equal(t, referenceNow.Add(time.Hour), r.Status.FetchedAt, "the fetch is recorded")
		assert.Equal(t, []bool{false}, repo.forcedLists, "nothing was written the second time")

		r, err = svc.RefreshSource(ctx, spec5, false)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceRefreshed, r.Outcome)
		assert.Len(t, repo.labels, 500)

		// Part of the labels is compiled in, so they are never asked for
		// conditionally: a release that changes them has to be stored
		// whether or not ICANN changed its file.
		asked := len(fetcher.listSaw)
		r, err = svc.RefreshSource(ctx, spec5, false)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceRefreshed, r.Outcome)
		require.Len(t, fetcher.listSaw, asked+1)
		assert.Nil(t, fetcher.listSaw[asked], "the labels are fetched whatever is stored")
	})

	t.Run("a much shorter list is refused until it is forced", func(t *testing.T) {
		svc, repo, fetcher := newListService()
		_, err := svc.RefreshSource(ctx, directory, false)
		require.NoError(t, err)

		fetcher.registrarN, fetcher.listChangedAt = 10, referenceNow
		r, err := svc.RefreshSource(ctx, directory, false)
		require.ErrorIs(t, err, entities.ErrReferenceShrunk)
		require.NotNil(t, r)
		assert.Equal(t, queries.ReferenceFailed, r.Outcome)
		assert.Contains(t, r.Error, "10 entries fetched, 1000 stored")
		assert.Len(t, repo.registrars, 1000, "what is stored stands")
		assert.Equal(t, 1000, r.Status.Entries, "and so does its header")

		r, err = svc.RefreshSource(ctx, directory, true)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceRefreshed, r.Outcome)
		assert.Len(t, repo.registrars, 10)
		assert.Nil(t, fetcher.listSaw[len(fetcher.listSaw)-1], "a forced refresh asks unconditionally")
		assert.True(t, repo.forcedLists[len(repo.forcedLists)-1])
	})

	t.Run("a list older than the stored one is a failed refresh, not an unchanged one", func(t *testing.T) {
		svc, repo, _ := newListService()
		repo.failLists = fmt.Errorf("%w: fetched before the stored registrar list", entities.ErrReferenceOutOfOrder)
		r, err := svc.RefreshSource(ctx, directory, true)
		require.ErrorIs(t, err, entities.ErrReferenceOutOfOrder)
		require.NotNil(t, r)
		assert.Equal(t, queries.ReferenceFailed, r.Outcome)
	})

	t.Run("force is read for the two lists only", func(t *testing.T) {
		svc, _, fetcher := newListService()
		fetcher.off, fetcher.generatedAt, fetcher.contracts = false, referenceNow.Add(-time.Hour), referenceContracts()
		r, err := svc.RefreshSource(ctx, entities.ReferenceSourceICANNGTLDs, true)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceRefreshed, r.Outcome)
		r, err = svc.RefreshSource(ctx, entities.ReferenceSourceICANNGTLDs, true)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceUnchanged, r.Outcome, "still conditional")
		require.NotNil(t, fetcher.sawStored)
	})

	t.Run("off, unknown and failing", func(t *testing.T) {
		svc, repo, fetcher := newListService()
		fetcher.lists = false
		r, err := svc.RefreshSource(ctx, spec5, false)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceDisabled, r.Outcome)
		assert.Zero(t, fetcher.listCalls)

		r, err = svc.RefreshSource(ctx, "iana-something", false)
		require.ErrorIs(t, err, entities.ErrReferenceSourceUnknown)
		assert.Nil(t, r)

		fetcher.lists, fetcher.listErr = true, fmt.Errorf("%w: answered 503", entities.ErrReferenceFetch)
		r, err = svc.RefreshSource(ctx, spec5, false)
		require.ErrorIs(t, err, entities.ErrReferenceFetch)
		assert.Equal(t, queries.ReferenceFailed, r.Outcome)
		assert.Empty(t, repo.labels)

		fetcher.listErr, repo.failLists = nil, errors.New("database unavailable")
		_, err = svc.RefreshSource(ctx, spec5, false)
		require.ErrorContains(t, err, "database unavailable")
	})

	t.Run("the refresh of every source takes both lists, never forced", func(t *testing.T) {
		svc, repo, _ := newListService()
		result, err := svc.Refresh(ctx)
		require.NoError(t, err)
		outcome := map[string]string{}
		for _, s := range result.Sources {
			outcome[s.Source] = s.Outcome
		}
		assert.Equal(t, queries.ReferenceRefreshed, outcome[directory])
		assert.Equal(t, queries.ReferenceRefreshed, outcome[spec5])
		assert.Equal(t, []bool{false, false}, repo.forcedLists)

		status, err := svc.Status(ctx)
		require.NoError(t, err)
		for _, s := range status {
			if entities.ReferenceSourceGuarded(s.Source) {
				assert.True(t, s.Enabled, s.Source)
				require.NotNil(t, s.Stored, s.Source)
			}
		}
	})
}
