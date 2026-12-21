package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/appcontext"
	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// directoryProvisioner provisions a registrar into the mock repository, as
// RegistrarService does, and records what it was asked.
type directoryProvisioner struct {
	repo  *MockRegistrarRepository
	asked []commands.ProvisionRegistrarCommand
	err   error
}

func (p *directoryProvisioner) ProvisionFromDirectory(_ context.Context, cmd *commands.ProvisionRegistrarCommand) (*entities.Registrar, bool, error) {
	p.asked = append(p.asked, *cmd)
	if p.err != nil {
		return nil, false, p.err
	}
	rar := &entities.Registrar{ClID: "999-new", Name: "New Gaining Ltd", GurID: cmd.GurID, IANAStatus: entities.IANARegistrarStatusAccredited, Status: entities.RegistrarStatusOK}
	p.repo.Registrars[rar.ClID.String()] = rar
	return rar, true, nil
}

type terminationFixture struct {
	svc         *RegistrarTerminationService
	cases       *reconcileRepo
	provisioner *directoryProvisioner
	pub         *publishedEvents
}

func newTerminationFixture(t *testing.T) *terminationFixture {
	t.Helper()
	c, err := entities.NewRegistrarTerminationCase("381-gone", 381, "Gone Registrar Inc.",
		[]entities.TerminationCaseTLDCount{{TLD: "example", Domains: 120}, {TLD: "shop", Domains: 3}}, time.Now())
	require.NoError(t, err)
	c.ID = 1
	cases := &reconcileRepo{cases: []*entities.RegistrarTerminationCase{c}}
	rars := &MockRegistrarRepository{Registrars: map[string]*entities.Registrar{
		"146-gain":   {ClID: "146-gain", Name: "Gaining Registrar LLC", GurID: 146, IANAStatus: entities.IANARegistrarStatusAccredited, Status: entities.RegistrarStatusOK},
		"200-second": {ClID: "200-second", Name: "Second Gaining Ltd", GurID: 200, IANAStatus: entities.IANARegistrarStatusAccredited, Status: entities.RegistrarStatusOK},
		"300-dead":   {ClID: "300-dead", Name: "Also Terminated Ltd", GurID: 300, IANAStatus: entities.IANARegistrarStatusTerminated, Status: entities.RegistrarStatusOK},
	}}
	provisioner := &directoryProvisioner{repo: rars}
	pub := &publishedEvents{}
	svc := NewRegistrarTerminationService(cases, rars, provisioner, passThroughTx{}, pub, "domain-os/api")
	svc.now = func() time.Time { return time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC) }
	return &terminationFixture{svc: svc, cases: cases, provisioner: provisioner, pub: pub}
}

func destinations(d ...commands.TerminationDestinationCommand) *commands.SetTerminationDestinationCommand {
	return &commands.SetTerminationDestinationCommand{Destinations: d}
}

func TestRegistrarTerminationService_SetDestination(t *testing.T) {
	ctx := appcontext.WithUserID(context.Background(), "operator@registry.example")

	t.Run("one gaining registrar on the platform", func(t *testing.T) {
		f := newTerminationFixture(t)
		c, err := f.svc.SetDestination(ctx, 1, destinations(commands.TerminationDestinationCommand{GurID: 146}))
		require.NoError(t, err)
		require.Len(t, c.Destinations, 1)
		assert.Equal(t, entities.ClIDType("146-gain"), c.Destinations[0].ClID)
		assert.Equal(t, "Gaining Registrar LLC", c.Destinations[0].RegistrarName)
		assert.Equal(t, []string{"example", "shop"}, c.Destinations[0].TLDs)
		assert.Equal(t, "operator@registry.example", c.DestinationSetBy)
		assert.True(t, c.IsOpen(), "nothing is closed and nothing moves")

		assert.True(t, f.cases.cases[0].HasDestination(), "stored")
		require.Len(t, f.pub.events, 1)
		e := f.pub.events[0]
		assert.Equal(t, entities.RegistrarEventTerminationDestinationSet, e.Type)
		assert.Equal(t, "381-gone", e.Subject)
		assert.Equal(t, "operator@registry.example", e.Actor)
		assert.Contains(t, e.Description, "146-gain")
		assert.Contains(t, e.Description, "nothing has moved")
		assert.Empty(t, f.provisioner.asked)
	})

	t.Run("split by TLD, then corrected: each recording raises its event", func(t *testing.T) {
		f := newTerminationFixture(t)
		_, err := f.svc.SetDestination(ctx, 1, destinations(
			commands.TerminationDestinationCommand{GurID: 146, TLDs: []string{"example"}},
			commands.TerminationDestinationCommand{GurID: 200, TLDs: []string{"shop"}}))
		require.NoError(t, err)
		c, err := f.svc.SetDestination(ctx, 1, destinations(commands.TerminationDestinationCommand{GurID: 200}))
		require.NoError(t, err)
		assert.Equal(t, 200, c.DestinationFor("example").GurID)
		assert.Len(t, f.pub.events, 2)
	})

	t.Run("a gaining registrar that is not here is provisioned when its details come along", func(t *testing.T) {
		f := newTerminationFixture(t)
		_, err := f.svc.SetDestination(ctx, 1, destinations(commands.TerminationDestinationCommand{GurID: 999}))
		require.ErrorIs(t, err, entities.ErrTerminationDestinationNotOnPlatform)
		assert.Empty(t, f.provisioner.asked)
		assert.Empty(t, f.pub.events)
		assert.False(t, f.cases.cases[0].HasDestination())

		c, err := f.svc.SetDestination(ctx, 1, destinations(commands.TerminationDestinationCommand{
			GurID: 999, Provision: &commands.ProvisionRegistrarCommand{GurID: 1, Email: "abuse@new-gaining.example", Connection: "onboarding"},
		}))
		require.NoError(t, err)
		require.Len(t, f.provisioner.asked, 1)
		assert.Equal(t, 999, f.provisioner.asked[0].GurID, "the destination's IANA ID, not the one inside Provision")
		assert.Empty(t, f.provisioner.asked[0].Connection, "provisioned as a sponsor of record")
		assert.Equal(t, entities.ClIDType("999-new"), c.Destinations[0].ClID)
		assert.Contains(t, f.pub.events[0].Description, "provisioned 999-new")
	})

	t.Run("refusals record nothing and raise nothing", func(t *testing.T) {
		cases := []struct {
			name string
			id   int64
			cmd  *commands.SetTerminationDestinationCommand
			is   error
		}{
			{"no such case", 7, destinations(commands.TerminationDestinationCommand{GurID: 146}), entities.ErrTerminationCaseNotFound},
			{"no IANA ID", 1, destinations(commands.TerminationDestinationCommand{}), entities.ErrInvalidTerminationDestination},
			{"a registrar IANA lists as terminated", 1, destinations(commands.TerminationDestinationCommand{GurID: 300}), entities.ErrInvalidTerminationDestination},
			{"a TLD left out", 1, destinations(commands.TerminationDestinationCommand{GurID: 146, TLDs: []string{"example"}}), entities.ErrInvalidTerminationDestination},
		}
		for _, tc := range cases {
			f := newTerminationFixture(t)
			_, err := f.svc.SetDestination(ctx, tc.id, tc.cmd)
			require.ErrorIs(t, err, tc.is, tc.name)
			assert.Empty(t, f.pub.events, tc.name)
			assert.False(t, f.cases.cases[0].HasDestination(), tc.name)
		}
	})

	t.Run("a closed case", func(t *testing.T) {
		f := newTerminationFixture(t)
		closed := time.Now()
		f.cases.cases[0].ClosedAt = &closed
		_, err := f.svc.SetDestination(ctx, 1, destinations(commands.TerminationDestinationCommand{GurID: 146}))
		require.ErrorIs(t, err, entities.ErrTerminationCaseClosed)
	})

	t.Run("the directory's refusal and an event that cannot be recorded both fail it", func(t *testing.T) {
		f := newTerminationFixture(t)
		f.provisioner.err = entities.ErrDirectoryRegistrarNotFound
		_, err := f.svc.SetDestination(ctx, 1, destinations(commands.TerminationDestinationCommand{GurID: 999, Provision: &commands.ProvisionRegistrarCommand{}}))
		require.ErrorIs(t, err, entities.ErrDirectoryRegistrarNotFound)

		f = newTerminationFixture(t)
		f.pub.err = errors.New("outbox down")
		_, err = f.svc.SetDestination(ctx, 1, destinations(commands.TerminationDestinationCommand{GurID: 146}))
		require.ErrorContains(t, err, "outbox down")
	})
}
