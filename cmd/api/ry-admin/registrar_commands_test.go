package main

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/internal/application/services"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

type fakeReservedCreator struct {
	byGurID map[int]*entities.Registrar
	created []*commands.CreateRegistrarCommand
}

func (f *fakeReservedCreator) GetByGurID(_ context.Context, gurID int) (*entities.Registrar, error) {
	if rar, ok := f.byGurID[gurID]; ok {
		return rar, nil
	}
	return nil, entities.ErrRegistrarNotFound
}

func (f *fakeReservedCreator) Create(_ context.Context, cmd *commands.CreateRegistrarCommand) (*entities.Registrar, error) {
	f.created = append(f.created, cmd)
	rar := &entities.Registrar{ClID: entities.ClIDType(cmd.ClID), GurID: cmd.GurID}
	f.byGurID[cmd.GurID] = rar
	return rar, nil
}

// init-registrars makes the three reserved registrars exist, with the
// ClIDs the domain gives them, and creates nothing the second time.
func TestEnsureReservedRegistrars(t *testing.T) {
	ctx := context.Background()
	svc := &fakeReservedCreator{byGurID: map[int]*entities.Registrar{9996: {ClID: "9996-pdt-2", GurID: 9996}}}

	created, err := ensureReservedRegistrars(ctx, svc)
	require.NoError(t, err)
	assert.Equal(t, []string{"9995-pdt-1", "9997-sla-monitor"}, created)
	require.Len(t, svc.created, 2)
	for _, cmd := range svc.created {
		assert.Equal(t, entities.IANARegistrarStatusReserved, cmd.IANAStatus)
		assert.Equal(t, string(entities.RegistrarStatusOK), cmd.Status)
		assert.Equal(t, entities.SpecialReservedGurIDs[cmd.GurID], cmd.Name)
		// The command is one the registrar entity accepts.
		_, err := entities.NewRegistrar(cmd.ClID, cmd.Name, cmd.Email, cmd.GurID, cmd.PostalInfo)
		require.NoError(t, err, cmd.ClID)
	}

	created, err = ensureReservedRegistrars(ctx, svc)
	require.NoError(t, err)
	assert.Empty(t, created)
	assert.Len(t, svc.created, 2)
}

type discardPublisher struct{}

func (discardPublisher) Publish(context.Context, ...entities.DomainEvent) error { return nil }

// The commands are ones the real registrar service accepts: each reserved
// registrar comes out provisioned, with IANA's reserved status and able to
// transact once it is connected.
func TestEnsureReservedRegistrars_ThroughTheService(t *testing.T) {
	repo := &repositories.MockRegistrarRepository{}
	repo.On("GetByGurID", mock.Anything, mock.Anything).Return((*entities.Registrar)(nil), entities.ErrRegistrarNotFound)
	var stored []*entities.Registrar
	repo.On("Create", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		stored = append(stored, args.Get(1).(*entities.Registrar))
	}).Return(&entities.Registrar{ClID: "stored"}, nil)

	created, err := ensureReservedRegistrars(context.Background(), services.NewRegistrarService(repo, discardPublisher{}))
	require.NoError(t, err)
	assert.Len(t, created, 3)
	require.Len(t, stored, 3)
	for _, rar := range stored {
		assert.Equal(t, entities.RegistrarStatusOK, rar.Status, rar.ClID)
		assert.Equal(t, entities.IANARegistrarStatusReserved, rar.IANAStatus, rar.ClID)
		assert.Equal(t, entities.RegistrarConnectionProvisioned, rar.Connection, rar.ClID)
		assert.True(t, entities.IsSpecialReservedGurID(rar.GurID), rar.ClID)
	}
}
