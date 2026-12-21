package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/infrastructure/reference"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// fakePublicSuffixStore keeps the Public Suffix List in memory, replaced
// whole and never backwards, as the real table is.
type fakePublicSuffixStore struct {
	suffixSet    *entities.PublicSuffixSet
	failSuffixes error
	replacedPSL  int
}

func (r *fakePublicSuffixStore) suffixesStatus() *entities.ReferenceSetStatus {
	if r.suffixSet == nil {
		return nil
	}
	st := r.suffixSet.Status()
	return &st
}

func (r *fakePublicSuffixStore) markSuffixesFetched(at time.Time) {
	if r.suffixSet != nil {
		r.suffixSet.FetchedAt = at
	}
}

func (r *fakePublicSuffixStore) ReplacePublicSuffixes(_ context.Context, set *entities.PublicSuffixSet) error {
	if r.failSuffixes != nil {
		return r.failSuffixes
	}
	if !set.Status().Supersedes(r.suffixesStatus()) {
		r.suffixSet.FetchedAt = set.FetchedAt
		return entities.ErrReferenceStale
	}
	r.suffixSet = set
	r.replacedPSL++
	return nil
}

func (r *fakePublicSuffixStore) ListPublicSuffixRules(_ context.Context, names []string) ([]entities.PublicSuffix, error) {
	out := []entities.PublicSuffix{}
	if r.suffixSet == nil {
		return out, nil
	}
	for _, p := range r.suffixSet.Suffixes {
		for _, n := range names {
			if p.Suffix == n {
				out = append(out, p)
			}
		}
	}
	return out, nil
}

func (r *fakePublicSuffixStore) ListPublicSuffixZones(_ context.Context, tld string) ([]entities.PublicSuffix, error) {
	out := []entities.PublicSuffix{}
	if r.suffixSet == nil {
		return out, nil
	}
	for _, p := range r.suffixSet.Suffixes {
		if p.TLD == tld && p.Labels() == 2 && p.Kind == entities.PublicSuffixNormal {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Suffix < out[j].Suffix })
	return out, nil
}

// fakePublicSuffixFetcher serves the fixture, parsed by the real parser, as
// the publisher's server would: "not modified" to a caller that sends the
// tag of what it serves.
type fakePublicSuffixFetcher struct {
	suffixes    bool
	suffixBody  []byte
	suffixETag  string
	suffixErr   error
	suffixCalls int
	suffixSaw   *entities.ReferenceSetStatus
}

func (f *fakePublicSuffixFetcher) FetchPublicSuffixList(_ context.Context, stored *entities.ReferenceSetStatus) (*entities.PublicSuffixSet, error) {
	f.suffixCalls++
	f.suffixSaw = stored
	if f.suffixErr != nil {
		return nil, f.suffixErr
	}
	if stored != nil && stored.ETag != "" && stored.ETag == f.suffixETag {
		return nil, entities.ErrReferenceNotModified
	}
	return reference.ParsePublicSuffixList(f.suffixBody, "https://publicsuffix.org/list/public_suffix_list.dat", f.suffixETag, referenceNow)
}

func publicSuffixFixture(t *testing.T) []byte {
	t.Helper()
	body, err := os.ReadFile("../../infrastructure/reference/testdata/public_suffix_list.dat")
	require.NoError(t, err)
	return body
}

// suffixOutcome is the Public Suffix List's line of a refresh result.
func suffixOutcome(t *testing.T, result *queries.ReferenceRefreshResult) queries.ReferenceSourceRefresh {
	t.Helper()
	for _, s := range result.Sources {
		if s.Source == entities.ReferenceSourcePublicSuffixList {
			return s
		}
	}
	t.Fatal("the Public Suffix List is not in the result")
	return queries.ReferenceSourceRefresh{}
}

func newSuffixService(t *testing.T) (*ReferenceService, *fakeReferenceRepo, *fakeReferenceFetcher, *time.Time) {
	t.Helper()
	repo := &fakeReferenceRepo{}
	fetcher := &fakeReferenceFetcher{off: true}
	fetcher.suffixes, fetcher.suffixBody, fetcher.suffixETag = true, publicSuffixFixture(t), `"v1"`
	now := referenceNow
	svc := NewReferenceService(repo, fetcher)
	svc.now = func() time.Time { return now }
	return svc, repo, fetcher, &now
}

func TestReferenceService_PublicSuffixListOnceADay(t *testing.T) {
	ctx := context.Background()

	t.Run("the first refresh stores the list, a second on the same day asks nobody", func(t *testing.T) {
		svc, repo, fetcher, now := newSuffixService(t)
		result, err := svc.Refresh(ctx)
		require.NoError(t, err)
		first := suffixOutcome(t, result)
		assert.Equal(t, queries.ReferenceRefreshed, first.Outcome)
		assert.Equal(t, 104, first.Status.Entries)
		assert.Nil(t, fetcher.suffixSaw, "nothing stored, nothing to be conditional on")

		// Eleven hours later, still the same day: a manual refresh.
		*now = referenceNow.Add(11 * time.Hour)
		result, err = svc.Refresh(ctx)
		require.NoError(t, err)
		again := suffixOutcome(t, result)
		assert.Equal(t, queries.ReferenceSkipped, again.Outcome, "said plainly: not asked")
		require.NotNil(t, again.Status, "what is stored is still reported")
		assert.Equal(t, referenceNow, again.Status.FetchedAt, "no fetch was recorded, because none was made")
		assert.Equal(t, 1, fetcher.suffixCalls, "one request that day")
		assert.Equal(t, 1, repo.replacedPSL)
	})

	t.Run("the next day it asks with the stored tag, and an unchanged list is not downloaded", func(t *testing.T) {
		svc, repo, fetcher, now := newSuffixService(t)
		_, err := svc.Refresh(ctx)
		require.NoError(t, err)

		next := referenceNow.Add(24 * time.Hour)
		*now = next
		result, err := svc.Refresh(ctx)
		require.NoError(t, err)
		out := suffixOutcome(t, result)
		assert.Equal(t, queries.ReferenceUnchanged, out.Outcome)
		assert.Equal(t, 2, fetcher.suffixCalls)
		require.NotNil(t, fetcher.suffixSaw)
		assert.Equal(t, `"v1"`, fetcher.suffixSaw.ETag, "the stored validator makes the request conditional")
		assert.Equal(t, next, out.Status.FetchedAt, "the request is recorded, so nobody asks again that day")
		assert.Equal(t, 1, repo.replacedPSL, "nothing was replaced")

		result, err = svc.Refresh(ctx)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceSkipped, suffixOutcome(t, result).Outcome)
		assert.Equal(t, 2, fetcher.suffixCalls)
	})

	t.Run("a daily schedule gets its request whatever second it fires on", func(t *testing.T) {
		svc, _, fetcher, now := newSuffixService(t)
		*now = time.Date(2026, 12, 21, 0, 0, 9, 0, time.UTC)
		_, err := svc.Refresh(ctx)
		require.NoError(t, err)
		// A few seconds earlier in the day than the run before.
		*now = time.Date(2026, 12, 22, 0, 0, 2, 0, time.UTC)
		result, err := svc.Refresh(ctx)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceUnchanged, suffixOutcome(t, result).Outcome)
		assert.Equal(t, 2, fetcher.suffixCalls)
	})

	t.Run("a request that failed is not repeated that day, and does not fail the day's other refreshes", func(t *testing.T) {
		svc, repo, fetcher, now := newSuffixService(t)
		fetcher.suffixErr = entities.ErrReferenceFetch
		result, err := svc.Refresh(ctx)
		require.Error(t, err)
		assert.Equal(t, queries.ReferenceFailed, suffixOutcome(t, result).Outcome)

		// Temporal retries the activity five minutes later.
		*now = referenceNow.Add(5 * time.Minute)
		result, err = svc.Refresh(ctx)
		require.NoError(t, err, "the retry is not failed by a source it may not ask")
		again := suffixOutcome(t, result)
		assert.Equal(t, queries.ReferenceSkipped, again.Outcome)
		assert.Contains(t, again.Error, entities.ErrReferenceAskedToday.Error(), "and says why it was left alone")
		assert.Contains(t, again.Error, entities.ErrReferenceFetch.Error(), "with the failure that happened")
		assert.Equal(t, 1, fetcher.suffixCalls, "and it made no second request")

		// Tomorrow it is asked again.
		fetcher.suffixErr = nil
		*now = referenceNow.Add(24 * time.Hour)
		result, err = svc.Refresh(ctx)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceRefreshed, suffixOutcome(t, result).Outcome)
		assert.Equal(t, 2, fetcher.suffixCalls)
		assert.NotNil(t, repo.suffixSet)
	})

	t.Run("a refresh its caller gave up on does not shut the source for the day", func(t *testing.T) {
		svc, _, fetcher, _ := newSuffixService(t)
		gone, cancel := context.WithCancel(ctx)
		cancel()
		fetcher.suffixErr = fmt.Errorf("%w: %w", entities.ErrReferenceFetch, context.Canceled)
		result, err := svc.Refresh(gone)
		require.Error(t, err)
		assert.Equal(t, queries.ReferenceFailed, suffixOutcome(t, result).Outcome)

		fetcher.suffixErr = nil
		result, err = svc.Refresh(ctx)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceRefreshed, suffixOutcome(t, result).Outcome, "the next caller is served")
		assert.Equal(t, 2, fetcher.suffixCalls)
	})

	t.Run("a malformed list leaves what is stored", func(t *testing.T) {
		svc, repo, fetcher, now := newSuffixService(t)
		_, err := svc.Refresh(ctx)
		require.NoError(t, err)

		*now = referenceNow.Add(24 * time.Hour)
		fetcher.suffixETag, fetcher.suffixBody = `"v2"`, []byte("<html>Service unavailable</html>")
		result, err := svc.Refresh(ctx)
		require.ErrorIs(t, err, entities.ErrPublicSuffixListNoSection)
		assert.Equal(t, queries.ReferenceFailed, suffixOutcome(t, result).Outcome)
		assert.Len(t, repo.suffixSet.Suffixes, 104, "the stored list stands")
		assert.Equal(t, 1, repo.replacedPSL)
	})

	t.Run("a store that fails is reported", func(t *testing.T) {
		svc, repo, _, _ := newSuffixService(t)
		repo.failSuffixes = errors.New("disk full")
		result, err := svc.Refresh(ctx)
		require.Error(t, err)
		assert.Contains(t, suffixOutcome(t, result).Error, "disk full")
	})

	t.Run("turned off, it is not fetched", func(t *testing.T) {
		svc, _, fetcher, _ := newSuffixService(t)
		fetcher.suffixes = false
		result, err := svc.Refresh(ctx)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceDisabled, suffixOutcome(t, result).Outcome)
		assert.Zero(t, fetcher.suffixCalls)
	})
}

func TestReferenceService_LookupPublicSuffix(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _ := newSuffixService(t)

	t.Run("before any fetch nothing is known, and that is visible", func(t *testing.T) {
		ref, err := svc.LookupTLD(ctx, "uk")
		require.NoError(t, err)
		assert.Nil(t, ref.PublicSuffix)
		assert.Nil(t, ref.PublicSuffixList, "no status: not known yet, as opposed to not listed")
	})

	_, err := svc.Refresh(ctx)
	require.NoError(t, err)

	suffixes := func(list []entities.PublicSuffix) []string {
		out := []string{}
		for _, p := range list {
			out = append(out, p.Suffix)
		}
		return out
	}

	t.Run("a ccTLD with second-level zones", func(t *testing.T) {
		ref, err := svc.LookupTLD(ctx, "UK")
		require.NoError(t, err)
		require.NotNil(t, ref.PublicSuffix)
		require.NotNil(t, ref.PublicSuffixList, "the fact carries its source's freshness")
		assert.True(t, ref.PublicSuffix.Listed)
		require.Len(t, ref.PublicSuffix.Rules, 1)
		assert.Equal(t, "uk : https://www.iana.org/domains/root/db/uk.html", ref.PublicSuffix.Rules[0].Comment)
		assert.Equal(t, []string{"ac.uk", "co.uk", "gov.uk", "ltd.uk", "me.uk", "net.uk", "nhs.uk", "org.uk", "plc.uk", "police.uk"}, suffixes(ref.PublicSuffix.Zones),
			"second-level names only: sch.uk is a wildcard, not a zone to register in")
		for _, z := range ref.PublicSuffix.Zones {
			assert.Empty(t, z.Comment, "the heading is said once, on the TLD's own rule")
		}
	})

	t.Run("deeper names are not zones of the TLD", func(t *testing.T) {
		ref, err := svc.LookupTLD(ctx, "au")
		require.NoError(t, err)
		zones := suffixes(ref.PublicSuffix.Zones)
		assert.Contains(t, zones, "com.au")
		assert.NotContains(t, zones, "act.edu.au")
		assert.Len(t, zones, 17)
	})

	t.Run("a second-level zone is looked up by its own name", func(t *testing.T) {
		ref, err := svc.LookupTLD(ctx, "co.uk")
		require.NoError(t, err)
		assert.Equal(t, "co.uk", ref.Name)
		require.NotNil(t, ref.PublicSuffix)
		assert.True(t, ref.PublicSuffix.Listed)
		require.Len(t, ref.PublicSuffix.Rules, 1)
		assert.Equal(t, entities.PublicSuffixNormal, ref.PublicSuffix.Rules[0].Kind)
		assert.Empty(t, ref.PublicSuffix.Zones)
		assert.Nil(t, ref.GTLDContract, "ICANN and IANA say nothing about a name below a TLD")
		assert.Nil(t, ref.RootTLD)
		assert.Empty(t, ref.SuggestedType)
	})

	t.Run("a second-level zone the list does not have", func(t *testing.T) {
		ref, err := svc.LookupTLD(ctx, "shop.uk")
		require.NoError(t, err)
		require.NotNil(t, ref.PublicSuffix, "fetched, and not listed")
		assert.False(t, ref.PublicSuffix.Listed)
		assert.Empty(t, ref.PublicSuffix.Rules)
	})

	t.Run("a wildcard lists the names below it, and an exception takes one out", func(t *testing.T) {
		ref, err := svc.LookupTLD(ctx, "co.ck")
		require.NoError(t, err)
		assert.True(t, ref.PublicSuffix.Listed)
		require.Len(t, ref.PublicSuffix.Rules, 1)
		assert.Equal(t, "*.ck", ref.PublicSuffix.Rules[0].Rule)

		ref, err = svc.LookupTLD(ctx, "www.ck")
		require.NoError(t, err)
		assert.False(t, ref.PublicSuffix.Listed, "!www.ck")
		assert.Len(t, ref.PublicSuffix.Rules, 2, "the exception and the wildcard it is taken out of")

		ref, err = svc.LookupTLD(ctx, "ck")
		require.NoError(t, err)
		assert.False(t, ref.PublicSuffix.Listed, "*.ck is about the names under ck")
		assert.Equal(t, entities.PublicSuffixWildcard, ref.PublicSuffix.Rules[0].Kind)
		assert.Empty(t, ref.PublicSuffix.Zones, "every name under ck is a zone, so none is listed")
	})

	t.Run("an IDN zone asked for in Unicode", func(t *testing.T) {
		ref, err := svc.LookupTLD(ctx, "公司.cn")
		require.NoError(t, err)
		assert.Equal(t, "xn--55qx5d.cn", ref.Name)
		assert.True(t, ref.PublicSuffix.Listed)
		assert.Equal(t, "公司.cn", ref.PublicSuffix.Rules[0].ULabel)
	})

	t.Run("a name only the private section has is not listed", func(t *testing.T) {
		for _, name := range []string{"github.io", "uk.app"} {
			ref, err := svc.LookupTLD(ctx, name)
			require.NoError(t, err)
			assert.False(t, ref.PublicSuffix.Listed, name)
		}
	})
}
