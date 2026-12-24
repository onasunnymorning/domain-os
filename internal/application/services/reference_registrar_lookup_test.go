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

// fakeLookupStore keeps registrar lookups and the directory in memory.
type fakeLookupStore struct {
	directory  map[int]*entities.IANARegistrar
	lookups    map[int]*entities.RegistrarLookup
	saved      int
	failLookup error
}

func (r *fakeLookupStore) SaveRegistrarLookup(_ context.Context, lookup *entities.RegistrarLookup) error {
	if r.failLookup != nil {
		return r.failLookup
	}
	if r.lookups == nil {
		r.lookups = map[int]*entities.RegistrarLookup{}
	}
	r.lookups[lookup.GurID] = lookup
	r.saved++
	return nil
}

func (r *fakeLookupStore) GetRegistrarLookup(_ context.Context, gurID int) (*entities.RegistrarLookup, error) {
	return r.lookups[gurID], nil
}

func (r *fakeLookupStore) GetIANARegistrar(_ context.Context, gurID int) (*entities.IANARegistrar, error) {
	return r.directory[gurID], nil
}

// fakeLookupFetcher answers from maps keyed by what is asked, and records
// the order it was asked in.
type fakeLookupFetcher struct {
	off   map[string]bool
	rdap  map[string]func() (*entities.RegistrarLookupAnswer, error)
	whois map[string]func() (*entities.RegistrarLookupAnswer, error)
	asked []string
}

func (f *fakeLookupFetcher) Enabled(source string) bool { return !f.off[source] }

func (f *fakeLookupFetcher) FetchRegistrarFromRDAP(_ context.Context, base, domain string) (*entities.RegistrarLookupAnswer, error) {
	key := base + " " + domain
	f.asked = append(f.asked, key)
	if answer, ok := f.rdap[key]; ok {
		return answer()
	}
	return nil, fmt.Errorf("%w: %s", entities.ErrReferenceNotFound, key)
}

func (f *fakeLookupFetcher) FetchRegistrarFromWHOIS(_ context.Context, name string) (*entities.RegistrarLookupAnswer, error) {
	f.asked = append(f.asked, "whois "+name)
	if answer, ok := f.whois[name]; ok {
		return answer()
	}
	return nil, fmt.Errorf("%w: %s", entities.ErrReferenceNotFound, name)
}

const (
	netRDAP   = "https://rdap.verisign.com/net/v1/"
	gandiRDAP = "https://rdap.gandi.net/"
)

func rdapAnswer(at *time.Time, named int, abuse string) func() (*entities.RegistrarLookupAnswer, error) {
	return func() (*entities.RegistrarLookupAnswer, error) {
		return &entities.RegistrarLookupAnswer{Asked: "https://asked.example.org/domain/gandi.net", FetchedAt: *at, Outcome: entities.RegistrarLookupAnswered, NamedGurID: named,
			Facts: &entities.RegistrarLookupFacts{Name: "Gandi SAS", AbuseEmail: abuse, AbusePhone: "tel:+33.170377661"}}, nil
	}
}

func failing(err error) func() (*entities.RegistrarLookupAnswer, error) {
	return func() (*entities.RegistrarLookupAnswer, error) { return nil, err }
}

// newLookupService is a service that knows Gandi (IANA ID 81): in the
// directory with its RDAP service, on ICANN's list with its website, and
// .net with a registry RDAP service.
func newLookupService(t *testing.T) (*ReferenceService, *fakeReferenceRepo, *fakeLookupFetcher, *time.Time, *[]time.Duration) {
	t.Helper()
	now := referenceNow
	repo := &fakeReferenceRepo{}
	repo.directory = map[int]*entities.IANARegistrar{
		81:  {GurID: 81, Name: "Gandi SAS", RdapURL: gandiRDAP},
		146: {GurID: 146, Name: "GoDaddy.com, LLC"},
	}
	for _, tld := range []string{"net", "uk"} {
		row := repo.row(tld)
		row.delegated = true
	}
	repo.row("net").tld.RDAPBaseURL = netRDAP
	gandi, err := entities.NewAccreditedRegistrar(entities.AccreditedRegistrar{GurID: 81, Name: "Gandi SAS", Country: "France", URL: "https://www.gandi.net/en"})
	require.NoError(t, err)
	repo.accreditedSet, err = entities.NewAccreditedRegistrarSet([]entities.AccreditedRegistrar{*gandi}, 0, "https://www.icann.org/list", now)
	require.NoError(t, err)

	fetcher := &fakeLookupFetcher{
		off: map[string]bool{},
		rdap: map[string]func() (*entities.RegistrarLookupAnswer, error){
			netRDAP + " gandi.net":   rdapAnswer(&now, 81, "abuse@support.gandi.net"),
			gandiRDAP + " gandi.net": rdapAnswer(&now, 81, "abuse@gandi.net"),
		},
		whois: map[string]func() (*entities.RegistrarLookupAnswer, error){
			"Gandi SAS": func() (*entities.RegistrarLookupAnswer, error) {
				return &entities.RegistrarLookupAnswer{Asked: "whois.verisign-grs.com:43", FetchedAt: now, Outcome: entities.RegistrarLookupAnswered,
					Facts: &entities.RegistrarLookupFacts{Name: "Gandi SAS", City: "Paris", CountryCode: "FR"}}, nil
			},
		},
	}
	svc := NewReferenceService(repo, nil, WithRegistrarLookups(fetcher, 0))
	svc.now = func() time.Time { return now }
	waits := []time.Duration{}
	svc.wait = func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		return nil
	}
	return svc, repo, fetcher, &now, &waits
}

func TestReferenceService_RefreshRegistrarLookup(t *testing.T) {
	ctx := context.Background()
	svc, repo, fetcher, now, waits := newLookupService(t)

	result, err := svc.RefreshRegistrarLookup(ctx, 81, false)
	require.NoError(t, err)
	assert.Equal(t, queries.ReferenceRefreshed, result.Outcome)
	assert.Equal(t, []string{netRDAP + " gandi.net", gandiRDAP + " gandi.net", "whois Gandi SAS"}, fetcher.asked)
	assert.Equal(t, []time.Duration{time.Second, time.Second}, *waits, "a second between two requests")

	lookup := result.Lookup
	require.NotNil(t, lookup)
	assert.Equal(t, "gandi.net", lookup.Domain)
	assert.Equal(t, *now, lookup.LookedUpAt)
	registry := lookup.Answer(entities.RegistrarLookupRegistryRDAP)
	assert.True(t, registry.Verified)
	assert.Equal(t, "abuse@support.gandi.net", registry.Facts.AbuseEmail)
	assert.Equal(t, "+33.170377661", registry.Facts.AbusePhone)
	own := lookup.Answer(entities.RegistrarLookupRegistrarRDAP)
	assert.True(t, own.Verified)
	assert.Equal(t, "abuse@gandi.net", own.Facts.AbuseEmail, "each service's answer is kept apart")
	whois := lookup.Answer(entities.RegistrarLookupRegistryWHOIS)
	assert.Equal(t, entities.RegistrarLookupAnswered, whois.Outcome)
	assert.False(t, whois.Verified, "found by name only")
	assert.Equal(t, "Paris", whois.Facts.City)
	assert.Same(t, lookup, repo.lookups[81])

	t.Run("the lookup reads it back, and asks nobody", func(t *testing.T) {
		before := len(fetcher.asked)
		ref, err := svc.LookupRegistrar(ctx, 81)
		require.NoError(t, err)
		assert.Same(t, lookup, ref.Lookup)
		assert.NotNil(t, ref.AccreditedRegistrar)
		assert.Len(t, fetcher.asked, before)

		never, err := svc.LookupRegistrar(ctx, 146)
		require.NoError(t, err)
		assert.Nil(t, never.Lookup)
	})

	t.Run("not due: skipped, with when it is", func(t *testing.T) {
		before := len(fetcher.asked)
		*now = now.Add(6 * 24 * time.Hour)
		again, err := svc.RefreshRegistrarLookup(ctx, 81, false)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceSkipped, again.Outcome)
		require.NotNil(t, again.DueAt)
		assert.Equal(t, referenceNow.Add(7*24*time.Hour), *again.DueAt)
		assert.Same(t, lookup, again.Lookup)
		assert.Len(t, fetcher.asked, before)
		assert.Equal(t, 1, repo.saved)
	})

	t.Run("forced: asked again, and a service that fails keeps what it said", func(t *testing.T) {
		fetcher.rdap[netRDAP+" gandi.net"] = failing(fmt.Errorf("%w: timeout", entities.ErrReferenceFetch))
		forced, err := svc.RefreshRegistrarLookup(ctx, 81, true)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceRefreshed, forced.Outcome)
		assert.Equal(t, 2, repo.saved)
		kept := forced.Lookup.Answer(entities.RegistrarLookupRegistryRDAP)
		assert.Equal(t, entities.RegistrarLookupAnswered, kept.Outcome)
		assert.Equal(t, referenceNow, kept.FetchedAt, "the earlier answer, with its own time")
		assert.True(t, kept.Kept)
		assert.Contains(t, kept.Detail, "could not be reached")
		assert.NotContains(t, kept.Detail, "timeout", "the error's own words are not stored")
		assert.False(t, forced.Lookup.Complete(), "a kept answer is not an answer to this lookup")
		assert.Equal(t, *now, forced.Lookup.Answer(entities.RegistrarLookupRegistrarRDAP).FetchedAt)
		assert.Equal(t, *now, forced.Lookup.LookedUpAt)
	})

	t.Run("forced within the hour: skipped all the same", func(t *testing.T) {
		before := len(fetcher.asked)
		*now = now.Add(59 * time.Minute)
		again, err := svc.RefreshRegistrarLookup(ctx, 81, true)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceSkipped, again.Outcome)
		assert.Len(t, fetcher.asked, before)
	})

	t.Run("a kept answer makes the lookup due after the hour, not after the week", func(t *testing.T) {
		*now = now.Add(2 * time.Minute)
		fetcher.rdap[netRDAP+" gandi.net"] = rdapAnswer(now, 81, "abuse@new.gandi.net")
		again, err := svc.RefreshRegistrarLookup(ctx, 81, false)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceRefreshed, again.Outcome)
		fresh := again.Lookup.Answer(entities.RegistrarLookupRegistryRDAP)
		assert.False(t, fresh.Kept)
		assert.Equal(t, "abuse@new.gandi.net", fresh.Facts.AbuseEmail)
		assert.True(t, again.Lookup.Complete())
	})
}

func TestReferenceService_RefreshRegistrarLookup_PartialAndOdd(t *testing.T) {
	ctx := context.Background()

	t.Run("a service that fails is recorded and the lookup is due again in an hour", func(t *testing.T) {
		svc, _, fetcher, now, _ := newLookupService(t)
		fetcher.whois["Gandi SAS"] = failing(fmt.Errorf("%w: connection refused", entities.ErrReferenceFetch))
		result, err := svc.RefreshRegistrarLookup(ctx, 81, false)
		require.NoError(t, err)
		whois := result.Lookup.Answer(entities.RegistrarLookupRegistryWHOIS)
		assert.Equal(t, entities.RegistrarLookupFailed, whois.Outcome)
		assert.Equal(t, "the service could not be reached, or answered with an error", whois.Detail)
		assert.NotContains(t, whois.Detail, "connection refused", "a network error describes the worker's network")
		assert.True(t, result.Lookup.Answer(entities.RegistrarLookupRegistryRDAP).Verified)

		*now = now.Add(30 * time.Minute)
		soon, err := svc.RefreshRegistrarLookup(ctx, 81, false)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceSkipped, soon.Outcome)
		*now = now.Add(31 * time.Minute)
		later, err := svc.RefreshRegistrarLookup(ctx, 81, false)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceRefreshed, later.Outcome)
	})

	t.Run("the domain is sponsored by another registrar", func(t *testing.T) {
		svc, _, fetcher, now, _ := newLookupService(t)
		fetcher.rdap[netRDAP+" gandi.net"] = rdapAnswer(now, 146, "abuse@godaddy.com")
		result, err := svc.RefreshRegistrarLookup(ctx, 81, false)
		require.NoError(t, err)
		registry := result.Lookup.Answer(entities.RegistrarLookupRegistryRDAP)
		assert.Equal(t, entities.RegistrarLookupOtherRegistrar, registry.Outcome)
		assert.Nil(t, registry.Facts, "another registrar's abuse contact is not kept")
		own := result.Lookup.Answer(entities.RegistrarLookupRegistrarRDAP)
		assert.Equal(t, entities.RegistrarLookupNotAsked, own.Outcome)
		assert.Equal(t, []string{netRDAP + " gandi.net", "whois Gandi SAS"}, fetcher.asked)
		assert.True(t, result.Lookup.Complete())
	})

	t.Run("a registrar ICANN's list does not have: only WHOIS is asked", func(t *testing.T) {
		svc, _, fetcher, _, waits := newLookupService(t)
		result, err := svc.RefreshRegistrarLookup(ctx, 146, false)
		require.NoError(t, err)
		assert.Equal(t, []string{"whois GoDaddy.com, LLC"}, fetcher.asked)
		assert.Empty(t, *waits)
		assert.Empty(t, result.Lookup.Domain)
		for _, source := range []string{entities.RegistrarLookupRegistryRDAP, entities.RegistrarLookupRegistrarRDAP} {
			a := result.Lookup.Answer(source)
			assert.Equal(t, entities.RegistrarLookupNotAsked, a.Outcome)
			assert.NotEmpty(t, a.Detail)
		}
		assert.Equal(t, entities.RegistrarLookupNotFound, result.Lookup.Answer(entities.RegistrarLookupRegistryWHOIS).Outcome)
	})

	t.Run("the registry has no such name: the name above it is tried, then no further", func(t *testing.T) {
		svc, repo, fetcher, now, _ := newLookupService(t)
		repo.accreditedSet.Registrars[0].URL = "https://shop.gandi.net"
		delete(fetcher.rdap, gandiRDAP+" gandi.net")
		result, err := svc.RefreshRegistrarLookup(ctx, 81, false)
		require.NoError(t, err)
		assert.Equal(t, []string{netRDAP + " shop.gandi.net", netRDAP + " gandi.net", gandiRDAP + " gandi.net", "whois Gandi SAS"}, fetcher.asked)
		assert.Equal(t, "gandi.net", result.Lookup.Domain)
		assert.True(t, result.Lookup.Answer(entities.RegistrarLookupRegistryRDAP).Verified)
		own := result.Lookup.Answer(entities.RegistrarLookupRegistrarRDAP)
		assert.Equal(t, entities.RegistrarLookupNotFound, own.Outcome)
		assert.Equal(t, *now, own.FetchedAt)
	})

	t.Run("a TLD with no RDAP service in the bootstrap file", func(t *testing.T) {
		svc, repo, fetcher, _, _ := newLookupService(t)
		repo.accreditedSet.Registrars[0].URL = "https://www.gandi.co.uk"
		result, err := svc.RefreshRegistrarLookup(ctx, 81, false)
		require.NoError(t, err)
		registry := result.Lookup.Answer(entities.RegistrarLookupRegistryRDAP)
		assert.Equal(t, entities.RegistrarLookupNotAsked, registry.Outcome)
		assert.Contains(t, registry.Detail, ".uk")
		assert.Equal(t, "gandi.co.uk", result.Lookup.Domain)
		assert.Equal(t, []string{gandiRDAP + " gandi.co.uk", "whois Gandi SAS"}, fetcher.asked, "the registrar's own service is still asked")
	})

	t.Run("an address the worker may not ask is not a failure", func(t *testing.T) {
		svc, _, fetcher, _, _ := newLookupService(t)
		fetcher.rdap[gandiRDAP+" gandi.net"] = failing(fmt.Errorf("%w: https://10.0.0.1/", entities.ErrRegistrarLookupAddress))
		result, err := svc.RefreshRegistrarLookup(ctx, 81, false)
		require.NoError(t, err)
		own := result.Lookup.Answer(entities.RegistrarLookupRegistrarRDAP)
		assert.Equal(t, entities.RegistrarLookupNotAsked, own.Outcome)
		assert.True(t, result.Lookup.Complete(), "asking again would not help")
	})

	t.Run("an answer this registry does not keep fails that service only", func(t *testing.T) {
		svc, _, fetcher, now, _ := newLookupService(t)
		fetcher.whois["Gandi SAS"] = func() (*entities.RegistrarLookupAnswer, error) {
			return &entities.RegistrarLookupAnswer{FetchedAt: *now, Outcome: entities.RegistrarLookupAnswered, Facts: &entities.RegistrarLookupFacts{Name: string(make([]byte, 300))}}, nil
		}
		result, err := svc.RefreshRegistrarLookup(ctx, 81, false)
		require.NoError(t, err)
		assert.Equal(t, entities.RegistrarLookupFailed, result.Lookup.Answer(entities.RegistrarLookupRegistryWHOIS).Outcome)
		assert.True(t, result.Lookup.Answer(entities.RegistrarLookupRegistryRDAP).Verified)
	})

	t.Run("services turned off", func(t *testing.T) {
		svc, _, fetcher, _, _ := newLookupService(t)
		fetcher.off[entities.RegistrarLookupRegistryWHOIS] = true
		result, err := svc.RefreshRegistrarLookup(ctx, 81, false)
		require.NoError(t, err)
		assert.Equal(t, entities.RegistrarLookupNotAsked, result.Lookup.Answer(entities.RegistrarLookupRegistryWHOIS).Outcome)
		assert.Len(t, fetcher.asked, 2)

		svc, repo, fetcher, _, _ := newLookupService(t)
		for _, source := range entities.RegistrarLookupSources() {
			fetcher.off[source] = true
		}
		none, err := svc.RefreshRegistrarLookup(ctx, 81, false)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceDisabled, none.Outcome)
		assert.Nil(t, none.Lookup)
		assert.Empty(t, fetcher.asked)
		assert.Zero(t, repo.saved)

		reader := NewReferenceService(repo, nil)
		none, err = reader.RefreshRegistrarLookup(ctx, 81, false)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceDisabled, none.Outcome, "a process with no fetcher looks nothing up")
	})
}

func TestReferenceService_RefreshRegistrarLookup_Refusals(t *testing.T) {
	ctx := context.Background()
	svc, repo, fetcher, _, _ := newLookupService(t)

	_, err := svc.RefreshRegistrarLookup(ctx, 0, false)
	assert.ErrorIs(t, err, entities.ErrReferenceEntryInvalid)
	_, err = svc.RefreshRegistrarLookup(ctx, 4242, false)
	assert.ErrorIs(t, err, entities.ErrReferenceRegistrarUnknown)
	assert.Empty(t, fetcher.asked, "a registrar IANA's list does not have is not asked about")

	repo.failLookup = errors.New("the database is away")
	_, err = svc.RefreshRegistrarLookup(ctx, 81, false)
	assert.ErrorContains(t, err, "the database is away")
	repo.failLookup = nil

	cancelled, cancel := context.WithCancel(ctx)
	fetcher.rdap[netRDAP+" gandi.net"] = func() (*entities.RegistrarLookupAnswer, error) {
		cancel()
		return nil, cancelled.Err()
	}
	_, err = svc.RefreshRegistrarLookup(cancelled, 81, false)
	assert.ErrorIs(t, err, context.Canceled, "a lookup cut short stores nothing and is retried whole")
	assert.Zero(t, repo.saved)
}

// fakeLookupStarter records the lookups it was handed.
type fakeLookupStarter struct {
	started []string
	running bool
	err     error
}

func (f *fakeLookupStarter) StartRegistrarLookup(_ context.Context, gurID int, force bool) (queries.RegistrarLookupRun, error) {
	if f.err != nil {
		return queries.RegistrarLookupRun{}, f.err
	}
	f.started = append(f.started, fmt.Sprintf("%d %t", gurID, force))
	return queries.RegistrarLookupRun{WorkflowID: fmt.Sprintf("lookup-registrar-%d", gurID), RunID: "run-1", Running: f.running}, nil
}

func TestReferenceService_RequestRegistrarLookup(t *testing.T) {
	ctx := context.Background()
	svc, _, fetcher, now, _ := newLookupService(t)
	starter := &fakeLookupStarter{}
	WithRegistrarLookupStarter(starter)(svc)

	t.Run("an ID that is not one, and one IANA does not list, start nothing", func(t *testing.T) {
		_, err := svc.RequestRegistrarLookup(ctx, 0, false)
		require.ErrorIs(t, err, entities.ErrReferenceEntryInvalid)
		_, err = svc.RequestRegistrarLookup(ctx, 4242, true)
		require.ErrorIs(t, err, entities.ErrReferenceRegistrarUnknown)
		assert.Empty(t, starter.started)
	})

	t.Run("never looked up: the worker is handed the lookup, and nothing is asked here", func(t *testing.T) {
		got, err := svc.RequestRegistrarLookup(ctx, 81, false)
		require.NoError(t, err)
		assert.Equal(t, queries.RegistrarLookupStarted, got.Outcome)
		require.NotNil(t, got.Run)
		assert.Equal(t, "lookup-registrar-81", got.Run.WorkflowID)
		assert.Equal(t, []string{"81 false"}, starter.started)
		assert.Empty(t, fetcher.asked, "a request path asks no third party")
	})

	t.Run("one already running is joined", func(t *testing.T) {
		starter.running = true
		defer func() { starter.running = false }()
		got, err := svc.RequestRegistrarLookup(ctx, 81, true)
		require.NoError(t, err)
		assert.Equal(t, queries.RegistrarLookupRunning, got.Outcome)
		assert.Equal(t, "81 true", starter.started[len(starter.started)-1])
	})

	t.Run("looked up within the hour: skipped, forced or not, and nothing starts", func(t *testing.T) {
		_, err := svc.RefreshRegistrarLookup(ctx, 81, false)
		require.NoError(t, err)
		before := len(starter.started)
		*now = now.Add(59 * time.Minute)
		for _, force := range []bool{false, true} {
			got, err := svc.RequestRegistrarLookup(ctx, 81, force)
			require.NoError(t, err)
			assert.Equal(t, queries.ReferenceSkipped, got.Outcome)
			require.NotNil(t, got.DueAt)
			assert.Equal(t, now.Add(time.Minute), *got.DueAt)
			assert.Nil(t, got.Run)
		}
		assert.Len(t, starter.started, before)

		*now = now.Add(time.Minute)
		got, err := svc.RequestRegistrarLookup(ctx, 81, false)
		require.NoError(t, err)
		assert.Equal(t, queries.RegistrarLookupStarted, got.Outcome, "whether the stored lookup is due is the worker's to decide")
	})

	t.Run("the worker cannot be reached", func(t *testing.T) {
		starter.err = fmt.Errorf("%w: no connection", entities.ErrRegistrarLookupNotStarted)
		defer func() { starter.err = nil }()
		_, err := svc.RequestRegistrarLookup(ctx, 146, false)
		require.ErrorIs(t, err, entities.ErrRegistrarLookupNotStarted)
	})

	t.Run("a process that starts no lookups says disabled", func(t *testing.T) {
		plain, _, _, _, _ := newLookupService(t)
		got, err := plain.RequestRegistrarLookup(ctx, 81, false)
		require.NoError(t, err)
		assert.Equal(t, queries.ReferenceDisabled, got.Outcome)
	})
}

func TestReferenceService_SuggestRegistrar(t *testing.T) {
	ctx := context.Background()
	svc, _, fetcher, now, _ := newLookupService(t)

	_, err := svc.SuggestRegistrar(ctx, 0)
	require.ErrorIs(t, err, entities.ErrReferenceEntryInvalid)

	t.Run("before a lookup: what ICANN's list gives, and a lookup may be asked for", func(t *testing.T) {
		got, err := svc.SuggestRegistrar(ctx, 81)
		require.NoError(t, err)
		assert.True(t, got.Known)
		assert.Nil(t, got.LookupAllowedAt)
		assert.Nil(t, got.Reference.Lookup)
		assert.Nil(t, got.Suggestion.Field(entities.RegistrarFieldEmail).Proposed)
		assert.Equal(t, "https://www.gandi.net/en", got.Suggestion.Field(entities.RegistrarFieldURL).Proposed.Value)
		assert.Equal(t, "FR", got.Suggestion.Field(entities.RegistrarFieldCountryCode).Proposed.Value)
		assert.Empty(t, fetcher.asked, "a suggestion asks nobody")
	})

	t.Run("after a lookup: the verified abuse contact, and when the next lookup is accepted", func(t *testing.T) {
		_, err := svc.RefreshRegistrarLookup(ctx, 81, false)
		require.NoError(t, err)
		asked := len(fetcher.asked)
		got, err := svc.SuggestRegistrar(ctx, 81)
		require.NoError(t, err)
		email := got.Suggestion.Field(entities.RegistrarFieldEmail).Proposed
		require.NotNil(t, email)
		assert.Equal(t, "abuse@gandi.net", email.Value)
		assert.True(t, email.Verified)
		assert.Equal(t, "Paris", got.Suggestion.Field(entities.RegistrarFieldCity).Proposed.Value)
		require.NotNil(t, got.LookupAllowedAt)
		assert.Equal(t, now.Add(time.Hour), *got.LookupAllowedAt)
		assert.Len(t, fetcher.asked, asked)

		*now = now.Add(time.Hour)
		got, err = svc.SuggestRegistrar(ctx, 81)
		require.NoError(t, err)
		assert.Nil(t, got.LookupAllowedAt)
	})

	t.Run("a registrar nothing is known of proposes nothing", func(t *testing.T) {
		got, err := svc.SuggestRegistrar(ctx, 4242)
		require.NoError(t, err)
		assert.False(t, got.Known)
		for _, f := range got.Suggestion.Fields {
			assert.Nil(t, f.Proposed, f.Field)
		}
	})
}
