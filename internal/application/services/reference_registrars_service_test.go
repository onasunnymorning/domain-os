package services

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/infrastructure/reference"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// fakeRegistrarsStore keeps ICANN's list of accredited registrars in
// memory, replaced whole and never backwards, as the real table is.
type fakeRegistrarsStore struct {
	accreditedSet      *entities.AccreditedRegistrarSet
	failAccredited     error
	replacedAccredited int
	readAccredited     int
}

func (r *fakeRegistrarsStore) registrarsStatus() *entities.ReferenceSetStatus {
	if r.accreditedSet == nil {
		return nil
	}
	st := r.accreditedSet.Status()
	return &st
}

func (r *fakeRegistrarsStore) markRegistrarsFetched(at time.Time) {
	if r.accreditedSet != nil {
		r.accreditedSet.FetchedAt = at
	}
}

func (r *fakeRegistrarsStore) ReplaceAccreditedRegistrars(_ context.Context, set *entities.AccreditedRegistrarSet) error {
	if r.failAccredited != nil {
		return r.failAccredited
	}
	if !set.Status().Supersedes(r.registrarsStatus()) {
		r.accreditedSet.FetchedAt = set.FetchedAt
		return entities.ErrReferenceStale
	}
	r.accreditedSet = set
	r.replacedAccredited++
	return nil
}

func (r *fakeRegistrarsStore) GetAccreditedRegistrar(_ context.Context, gurID int) (*entities.AccreditedRegistrar, error) {
	r.readAccredited++
	if r.accreditedSet == nil {
		return nil, nil
	}
	for _, a := range r.accreditedSet.Registrars {
		if a.GurID == gurID {
			return &a, nil
		}
	}
	return nil, nil
}

// fakeRegistrarsFetcher serves the fixture, parsed by the real parser and
// dated by the service's clock, as the publisher's server would: whole,
// every time it is asked.
type fakeRegistrarsFetcher struct {
	accredited      bool
	accreditedBody  []byte
	accreditedErr   error
	accreditedCalls int
	accreditedNow   func() time.Time
}

func (f *fakeRegistrarsFetcher) FetchAccreditedRegistrars(context.Context) (*entities.AccreditedRegistrarSet, error) {
	f.accreditedCalls++
	if f.accreditedErr != nil {
		return nil, f.accreditedErr
	}
	return reference.ParseAccreditedRegistrarsCSV(f.accreditedBody, "https://www.icann.org/list/csvdownload", f.accreditedNow())
}

// registrarsOutcome is the accredited registrars' line of a refresh result.
func registrarsOutcome(t *testing.T, result *queries.ReferenceRefreshResult) queries.ReferenceSourceRefresh {
	t.Helper()
	for _, s := range result.Sources {
		if s.Source == entities.ReferenceSourceICANNRegistrars {
			return s
		}
	}
	t.Fatal("the accredited registrars are not in the result")
	return queries.ReferenceSourceRefresh{}
}

func newRegistrarsService(t *testing.T) (*ReferenceService, *fakeReferenceRepo, *fakeReferenceFetcher, *time.Time) {
	t.Helper()
	body, err := os.ReadFile("../../infrastructure/reference/testdata/accredited-registrars.csv")
	require.NoError(t, err)
	repo := &fakeReferenceRepo{}
	fetcher := &fakeReferenceFetcher{off: true}
	now := referenceNow
	fetcher.accredited, fetcher.accreditedBody, fetcher.accreditedNow = true, body, func() time.Time { return now }
	svc := NewReferenceService(repo, fetcher)
	svc.now = func() time.Time { return now }
	return svc, repo, fetcher, &now
}

func TestReferenceService_AccreditedRegistrarsOnceADay(t *testing.T) {
	ctx := context.Background()
	svc, repo, fetcher, now := newRegistrarsService(t)

	result, err := svc.Refresh(ctx)
	require.NoError(t, err)
	first := registrarsOutcome(t, result)
	assert.Equal(t, queries.ReferenceRefreshed, first.Outcome)
	require.NotNil(t, first.Status)
	assert.Equal(t, 12, first.Status.Entries)
	assert.Equal(t, 1, fetcher.accreditedCalls)

	// Later the same day, from the schedule or from "Fetch now": no request.
	*now = now.Add(6 * time.Hour)
	result, err = svc.Refresh(ctx)
	require.NoError(t, err)
	again := registrarsOutcome(t, result)
	assert.Equal(t, queries.ReferenceSkipped, again.Outcome)
	assert.Empty(t, again.Error)
	one, err := svc.RefreshSource(ctx, entities.ReferenceSourceICANNRegistrars, true)
	require.NoError(t, err)
	assert.Equal(t, queries.ReferenceSkipped, one.Outcome, "force is for a guarded list only")
	assert.Equal(t, 1, fetcher.accreditedCalls)

	// The next day the list is asked for again and stored again: nothing
	// says whether it changed, so it is the latest word.
	*now = now.Add(24 * time.Hour)
	result, err = svc.Refresh(ctx)
	require.NoError(t, err)
	next := registrarsOutcome(t, result)
	assert.Equal(t, queries.ReferenceRefreshed, next.Outcome)
	assert.Equal(t, *now, next.Status.GeneratedAt)
	assert.Equal(t, 2, fetcher.accreditedCalls)
	assert.Equal(t, 2, repo.replacedAccredited)
}

func TestReferenceService_AccreditedRegistrarsFailure(t *testing.T) {
	ctx := context.Background()
	svc, repo, fetcher, now := newRegistrarsService(t)
	_, err := svc.Refresh(ctx)
	require.NoError(t, err)

	*now = now.Add(24 * time.Hour)
	fetcher.accreditedErr = errors.Join(entities.ErrReferenceFetch, errors.New("502 Bad Gateway"))
	result, err := svc.Refresh(ctx)
	require.ErrorIs(t, err, entities.ErrReferenceFetch)
	failed := registrarsOutcome(t, result)
	assert.Equal(t, queries.ReferenceFailed, failed.Outcome)
	require.NotNil(t, repo.accreditedSet, "what was stored stands")
	assert.Len(t, repo.accreditedSet.Registrars, 12)

	// A retry the same day asks again: the once a day is this registry's
	// own rule, not ICANN's, and a list that did not arrive is still wanted.
	fetcher.accreditedErr = nil
	result, err = svc.Refresh(ctx)
	require.NoError(t, err)
	retried := registrarsOutcome(t, result)
	assert.Equal(t, queries.ReferenceRefreshed, retried.Outcome)
	assert.Empty(t, retried.Error)
	assert.Equal(t, 3, fetcher.accreditedCalls)

	// And once it has arrived, the rest of the day is left alone.
	result, err = svc.Refresh(ctx)
	require.NoError(t, err)
	assert.Equal(t, queries.ReferenceSkipped, registrarsOutcome(t, result).Outcome)
	assert.Equal(t, 3, fetcher.accreditedCalls)
}

func TestReferenceService_AccreditedRegistrarsOff(t *testing.T) {
	ctx := context.Background()
	svc, _, fetcher, _ := newRegistrarsService(t)
	fetcher.accredited = false
	result, err := svc.Refresh(ctx)
	require.NoError(t, err)
	assert.Equal(t, queries.ReferenceDisabled, registrarsOutcome(t, result).Outcome)
	assert.Zero(t, fetcher.accreditedCalls)
}

func TestReferenceService_LookupRegistrar(t *testing.T) {
	ctx := context.Background()
	svc, repo, fetcher, _ := newRegistrarsService(t)

	t.Run("never fetched: nothing is known, and the table is not read", func(t *testing.T) {
		ref, err := svc.LookupRegistrar(ctx, 146)
		require.NoError(t, err)
		assert.Equal(t, &entities.RegistrarReference{GurID: 146}, ref)
		assert.Zero(t, repo.readAccredited)
	})

	_, err := svc.Refresh(ctx)
	require.NoError(t, err)
	calls := fetcher.accreditedCalls

	t.Run("on the list", func(t *testing.T) {
		ref, err := svc.LookupRegistrar(ctx, 146)
		require.NoError(t, err)
		require.NotNil(t, ref.AccreditedRegistrar)
		assert.Equal(t, "GoDaddy.com, LLC", ref.AccreditedRegistrar.Name)
		assert.Equal(t, "US", ref.AccreditedRegistrar.CountryCode)
		assert.Equal(t, "http://www.godaddy.com", ref.AccreditedRegistrar.URL)
		require.NotNil(t, ref.ICANNRegistrars)
		assert.Equal(t, 12, ref.ICANNRegistrars.Entries)
		assert.Equal(t, calls, fetcher.accreditedCalls, "a lookup never asks the publisher")
	})

	t.Run("not on the list: not accredited today, and the list's age says it was looked for", func(t *testing.T) {
		ref, err := svc.LookupRegistrar(ctx, 81)
		require.NoError(t, err)
		assert.Nil(t, ref.AccreditedRegistrar)
		assert.NotNil(t, ref.ICANNRegistrars)
	})

	t.Run("not an IANA ID", func(t *testing.T) {
		for _, id := range []int{0, -3} {
			_, err := svc.LookupRegistrar(ctx, id)
			assert.ErrorIs(t, err, entities.ErrReferenceEntryInvalid)
		}
	})

	t.Run("a failed read is an error, not an empty answer", func(t *testing.T) {
		repo.failRead = errors.New("database is down")
		defer func() { repo.failRead = nil }()
		_, err := svc.LookupRegistrar(ctx, 146)
		assert.Error(t, err)
	})
}
