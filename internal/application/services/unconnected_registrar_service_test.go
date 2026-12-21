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

// standingRepo is fakeUnconnectedRepo with poll queues and a held list.
type standingRepo struct {
	*fakeUnconnectedRepo
	queues []queries.RegistrarPollQueueDepth
	asked  []int
}

func (r *standingRepo) SetRules(ctx context.Context, rules entities.UnconnectedRegistrarRules) error {
	for _, st := range r.states {
		st.HeldAt, st.HeldReason = nil, ""
	}
	return r.fakeUnconnectedRepo.SetRules(ctx, rules)
}

func (r *standingRepo) ListHeld(context.Context) ([]entities.UnconnectedRegistrarState, error) {
	var held []entities.UnconnectedRegistrarState
	for _, st := range r.states {
		if st.HeldAt != nil {
			held = append(held, *st)
		}
	}
	return held, nil
}

func (r *standingRepo) PollQueueDepths(_ context.Context, atLeast int) ([]queries.RegistrarPollQueueDepth, error) {
	r.asked = append(r.asked, atLeast)
	deep := []queries.RegistrarPollQueueDepth{}
	for _, q := range r.queues {
		if q.Depth >= atLeast {
			deep = append(deep, q)
		}
	}
	return deep, nil
}

// publishedEvents records what is published and can be made to fail.
type publishedEvents struct {
	events []entities.DomainEvent
	err    error
}

func (p *publishedEvents) Publish(_ context.Context, events ...entities.DomainEvent) error {
	if p.err != nil {
		return p.err
	}
	p.events = append(p.events, events...)
	return nil
}

func TestUnconnectedRegistrarService_SetRules(t *testing.T) {
	repo := &standingRepo{fakeUnconnectedRepo: newFakeUnconnectedRepo(90, 500)}
	at := time.Now().UTC()
	repo.state("1234-rar").HeldAt = &at
	pub := &publishedEvents{}
	svc := NewUnconnectedRegistrarService(repo, passThroughTx{}, pub, "domain-os/api")

	_, err := svc.SetRules(context.Background(), entities.UnconnectedRegistrarRules{AutoRenewDays: -1, AutoRenewLimit: 1, PollQueueWarning: 1})
	require.ErrorIs(t, err, entities.ErrInvalidUnconnectedRegistrarRules)
	assert.Equal(t, 90, repo.rules.AutoRenewDays, "invalid rules are not stored")
	assert.Empty(t, pub.events)

	got, err := svc.SetRules(context.Background(), entities.UnconnectedRegistrarRules{AutoRenewDays: 30, AutoRenewLimit: 10, PollQueueWarning: 50})
	require.NoError(t, err)
	assert.Equal(t, 30, got.AutoRenewDays)
	assert.Nil(t, repo.state("1234-rar").HeldAt, "setting the rules releases the holds")
	require.Len(t, pub.events, 1)
	assert.Equal(t, "registrar.unconnected_rules_updated", pub.events[0].Type)
	assert.Equal(t, "domain-os/api", pub.events[0].Source)

	// The change and its event stand or fall together (INV-01).
	pub.err = errors.New("outbox down")
	_, err = svc.SetRules(context.Background(), entities.UnconnectedRegistrarRules{AutoRenewDays: 60, AutoRenewLimit: 10, PollQueueWarning: 50})
	require.ErrorContains(t, err, "outbox down")
}

func TestUnconnectedRegistrarService_Standing(t *testing.T) {
	repo := &standingRepo{fakeUnconnectedRepo: newFakeUnconnectedRepo(90, 500), queues: []queries.RegistrarPollQueueDepth{{ClID: "1234-rar", Connection: "provisioned", Depth: 7}}}
	at := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	st := repo.state("1234-rar")
	st.HeldAt, st.HeldReason, st.AutoRenewals, st.ExpiredDomains = &at, "past a bound", 500, 12
	svc := NewUnconnectedRegistrarService(repo, passThroughTx{}, &publishedEvents{}, "domain-os/api")

	standing, err := svc.Standing(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1000, standing.PollQueueWarning)
	assert.Equal(t, []queries.HeldRegistrar{{ClID: "1234-rar", HeldAt: "2026-12-21T09:00:00Z", Reason: "past a bound", AutoRenewals: 500, ExpiredDomains: 12}}, standing.Held)
	assert.Equal(t, repo.queues, standing.PollQueues)
	assert.Equal(t, []int{1}, repo.asked, "every queue with a message waiting")
}

func TestUnconnectedRegistrarService_WarnPollQueues(t *testing.T) {
	repo := &standingRepo{fakeUnconnectedRepo: newFakeUnconnectedRepo(90, 500), queues: []queries.RegistrarPollQueueDepth{
		{ClID: "1234-rar", Connection: "provisioned", Depth: 1500},
		{ClID: "5678-rar", Connection: "onboarding", Depth: 999},
	}}
	pub := &publishedEvents{}
	svc := NewUnconnectedRegistrarService(repo, passThroughTx{}, pub, "domain-os/worker")

	deep, err := svc.WarnPollQueues(context.Background())
	require.NoError(t, err)
	require.Len(t, deep, 1)
	assert.Equal(t, "1234-rar", deep[0].ClID)
	assert.Equal(t, []int{1000}, repo.asked, "at the threshold in the rules")
	require.Len(t, pub.events, 1)
	assert.Equal(t, entities.RegistrarEventPollQueueWarning, pub.events[0].Type)
	assert.Equal(t, "1234-rar", pub.events[0].Subject)
	assert.Contains(t, pub.events[0].Description, "1500 poll messages")

	pub.err = errors.New("outbox down")
	_, err = svc.WarnPollQueues(context.Background())
	require.ErrorContains(t, err, "outbox down")
}
