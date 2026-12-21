package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// fakeUnconnectedRepo keeps the rules and the registrars' states in memory.
type fakeUnconnectedRepo struct {
	rules    entities.UnconnectedRegistrarRules
	states   map[string]*entities.UnconnectedRegistrarState
	holds    int // calls of Hold that set a hold
	recorded int
	err      error
}

func newFakeUnconnectedRepo(days, limit int) *fakeUnconnectedRepo {
	return &fakeUnconnectedRepo{
		rules:  entities.UnconnectedRegistrarRules{AutoRenewDays: days, AutoRenewLimit: limit, PollQueueWarning: 1000},
		states: map[string]*entities.UnconnectedRegistrarState{},
	}
}

func (f *fakeUnconnectedRepo) state(clid string) *entities.UnconnectedRegistrarState {
	if f.states[clid] == nil {
		f.states[clid] = &entities.UnconnectedRegistrarState{ClID: clid}
	}
	return f.states[clid]
}

func (f *fakeUnconnectedRepo) GetRules(context.Context) (entities.UnconnectedRegistrarRules, error) {
	return f.rules, f.err
}
func (f *fakeUnconnectedRepo) SetRules(_ context.Context, r entities.UnconnectedRegistrarRules) error {
	f.rules = r
	return nil
}
func (f *fakeUnconnectedRepo) State(_ context.Context, clid string) (entities.UnconnectedRegistrarState, error) {
	return *f.state(clid), nil
}
func (f *fakeUnconnectedRepo) RecordAutoRenewal(_ context.Context, clid string) error {
	f.state(clid).AutoRenewals++
	f.recorded++
	return nil
}
func (f *fakeUnconnectedRepo) Hold(_ context.Context, clid, reason string, at time.Time) (bool, error) {
	st := f.state(clid)
	if st.HeldAt != nil {
		return false, nil
	}
	st.HeldAt, st.HeldReason = &at, reason
	f.holds++
	return true, nil
}
func (f *fakeUnconnectedRepo) Release(_ context.Context, clid string) error {
	st := f.state(clid)
	st.HeldAt, st.HeldReason = nil, ""
	return f.err
}
func (f *fakeUnconnectedRepo) ListHeld(context.Context) ([]entities.UnconnectedRegistrarState, error) {
	return nil, nil
}
func (f *fakeUnconnectedRepo) PollQueueDepths(context.Context, int) ([]queries.RegistrarPollQueueDepth, error) {
	return nil, nil
}

// unconnectedFixture is a service with expired .com domains under one
// registrar, created createdDaysAgo days ago in the given connection state.
type unconnectedFixture struct {
	svc      *DomainService
	repo     *fakeUnconnectedRepo
	domRepo  *repositories.MockDomainRepository
	eventPub *batchMockEventPublisher
	names    []string
}

func newUnconnectedFixture(t *testing.T, connection entities.RegistrarConnection, createdDaysAgo, domains int, repo *fakeUnconnectedRepo) *unconnectedFixture {
	t.Helper()
	domRepo := new(repositories.MockDomainRepository)
	rarRepo := new(repositories.MockRegistrarRepository)
	tldRepo := new(mockTLDRepository)
	eventPub := new(batchMockEventPublisher)
	svc := newTestBatchDomainService(domRepo, repositories.NewMockHostRepository(), rarRepo, tldRepo,
		new(mockNNDNRepository), eventPub, new(mockPhaseRepository), new(mockPremiumLabelRepository), new(mockFXRepository))
	svc.SetUnconnectedRegistrarRepo(repo)

	expired := time.Now().UTC().AddDate(0, 0, -1)
	var names []string
	var doms []*entities.Domain
	for i := 0; i < domains; i++ {
		name := string(rune('a'+i)) + ".com"
		names = append(names, name)
		doms = append(doms, newTestDomain(name, "1234-rar", "700"+string(rune('0'+i))+"_DOM-APEX", expired))
	}
	domRepo.On("GetDomainsByNames", mock.Anything, names, false).Return(doms, nil)
	tldRepo.On("GetByName", mock.Anything, "com", true).Return(newTestTLDWithGAPhase("com"), nil)
	rarRepo.On("GetByClID", mock.Anything, "1234-rar", false).Return(&entities.Registrar{
		ClID: "1234-rar", Autorenew: true, Connection: connection, CreatedAt: time.Now().UTC().AddDate(0, 0, -createdDaysAgo),
	}, nil)
	return &unconnectedFixture{svc: svc, repo: repo, domRepo: domRepo, eventPub: eventPub, names: names}
}

func TestPartitionExpiredDomains_UnconnectedRegistrar(t *testing.T) {
	t.Run("within the bounds its domains are renewed", func(t *testing.T) {
		f := newUnconnectedFixture(t, entities.RegistrarConnectionProvisioned, 10, 3, newFakeUnconnectedRepo(90, 500))
		result := f.svc.PartitionExpiredDomains(context.Background(), f.names)
		assert.Equal(t, f.names, result.EligibleForAutoRenew)
		assert.Empty(t, result.Held)
		assert.Empty(t, result.EligibleForExpiry)
	})

	t.Run("the limit is counted across the batch, and the rest is held, not expired", func(t *testing.T) {
		repo := newFakeUnconnectedRepo(90, 5)
		repo.state("1234-rar").AutoRenewals = 3
		f := newUnconnectedFixture(t, entities.RegistrarConnectionOnboarding, 10, 4, repo)
		result := f.svc.PartitionExpiredDomains(context.Background(), f.names)
		assert.Equal(t, f.names[:2], result.EligibleForAutoRenew)
		assert.Equal(t, f.names[2:], result.Held)
		assert.Empty(t, result.EligibleForExpiry)
		assert.Empty(t, result.Failures)
	})

	t.Run("past the time bound everything is held", func(t *testing.T) {
		f := newUnconnectedFixture(t, entities.RegistrarConnectionProvisioned, 91, 2, newFakeUnconnectedRepo(90, 500))
		result := f.svc.PartitionExpiredDomains(context.Background(), f.names)
		assert.Empty(t, result.EligibleForAutoRenew)
		assert.Equal(t, f.names, result.Held)
	})

	t.Run("it writes nothing: the partition also serves a dry run", func(t *testing.T) {
		repo := newFakeUnconnectedRepo(90, 0)
		f := newUnconnectedFixture(t, entities.RegistrarConnectionProvisioned, 10, 2, repo)
		result := f.svc.PartitionExpiredDomains(context.Background(), f.names)
		assert.Equal(t, f.names, result.Held)
		assert.Zero(t, repo.holds)
		assert.Nil(t, repo.state("1234-rar").HeldAt)
		f.eventPub.AssertNotCalled(t, "Publish", mock.Anything, mock.Anything)
	})

	t.Run("a registrar that is held already stays held", func(t *testing.T) {
		repo := newFakeUnconnectedRepo(90, 500)
		at := time.Now().UTC()
		repo.state("1234-rar").HeldAt = &at
		f := newUnconnectedFixture(t, entities.RegistrarConnectionProvisioned, 10, 2, repo)
		assert.Equal(t, f.names, f.svc.PartitionExpiredDomains(context.Background(), f.names).Held)
	})

	t.Run("a connected registrar is not bounded", func(t *testing.T) {
		repo := newFakeUnconnectedRepo(0, 0)
		f := newUnconnectedFixture(t, entities.RegistrarConnectionConnected, 1000, 2, repo)
		result := f.svc.PartitionExpiredDomains(context.Background(), f.names)
		assert.Equal(t, f.names, result.EligibleForAutoRenew)
		assert.Empty(t, result.Held)
	})

	t.Run("rules that cannot be read fail the domain: it is neither renewed nor expired", func(t *testing.T) {
		repo := newFakeUnconnectedRepo(90, 500)
		repo.err = errors.New("db down")
		f := newUnconnectedFixture(t, entities.RegistrarConnectionProvisioned, 10, 1, repo)
		result := f.svc.PartitionExpiredDomains(context.Background(), f.names)
		assert.Empty(t, result.EligibleForAutoRenew)
		assert.Empty(t, result.EligibleForExpiry)
		require.Len(t, result.Failures, 1)
		assert.Contains(t, result.Failures[0].Error, "db down")
	})
}

func TestBatchAutoRenewDomains_UnconnectedRegistrarPastABound(t *testing.T) {
	repo := newFakeUnconnectedRepo(90, 500)
	f := newUnconnectedFixture(t, entities.RegistrarConnectionProvisioned, 91, 3, repo)
	var published []entities.DomainEvent
	f.eventPub.On("Publish", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		published = append(published, args.Get(1).([]entities.DomainEvent)...)
	}).Return(nil)

	result := f.svc.BatchAutoRenewDomains(context.Background(), f.names, 1)

	assert.Empty(t, result.Succeeded)
	assert.Empty(t, result.Failed)
	assert.ElementsMatch(t, f.names, result.Held)
	f.domRepo.AssertNotCalled(t, "UpdateDomainColumnsIfUnchanged", mock.Anything, mock.Anything)
	assert.Zero(t, repo.recorded)

	// One hold and one event for the registrar, however many domains.
	assert.Equal(t, 1, repo.holds)
	st := repo.state("1234-rar")
	require.NotNil(t, st.HeldAt)
	assert.Contains(t, st.HeldReason, "more than 90 days")
	require.Len(t, published, 1)
	assert.Equal(t, entities.RegistrarEventAutoRenewHeld, published[0].Type)

	// A second run raises nothing more.
	result = f.svc.BatchAutoRenewDomains(context.Background(), f.names, 1)
	assert.ElementsMatch(t, f.names, result.Held)
	assert.Equal(t, 1, repo.holds)
	assert.Len(t, published, 1)
}

func TestBatchAutoRenewDomains_HoldThatCannotBeRecordedFailsTheDomain(t *testing.T) {
	repo := newFakeUnconnectedRepo(90, 500)
	f := newUnconnectedFixture(t, entities.RegistrarConnectionProvisioned, 91, 1, repo)
	f.eventPub.On("Publish", mock.Anything, mock.Anything).Return(errors.New("outbox down"))

	result := f.svc.BatchAutoRenewDomains(context.Background(), f.names, 1)

	assert.Empty(t, result.Succeeded)
	assert.Empty(t, result.Held)
	require.Len(t, result.Failed, 1)
	assert.Contains(t, result.Failed[0].Error, "outbox down")
	f.domRepo.AssertNotCalled(t, "UpdateDomainColumnsIfUnchanged", mock.Anything, mock.Anything)
}

// The single-domain path refuses a registrar past a bound and leaves the
// hold to the expiry loop: written here, it would be rolled back with the
// refusal.
func TestAutoRenewDomain_UnconnectedRegistrarPastABound(t *testing.T) {
	repo := newFakeUnconnectedRepo(90, 500)
	f := newUnconnectedFixture(t, entities.RegistrarConnectionProvisioned, 91, 1, repo)
	dom := newTestDomain("a.com", "1234-rar", "7000_DOM-APEX", time.Now().UTC().AddDate(0, 0, -1))
	f.domRepo.On("GetDomainByName", mock.Anything, "a.com", false).Return(dom, nil)

	_, err := f.svc.AutoRenewDomain(context.Background(), "a.com", 1)

	require.ErrorIs(t, err, entities.ErrAutoRenewHeld)
	assert.Zero(t, repo.holds)
	f.domRepo.AssertNotCalled(t, "UpdateDomainColumnsIfUnchanged", mock.Anything, mock.Anything)
}
