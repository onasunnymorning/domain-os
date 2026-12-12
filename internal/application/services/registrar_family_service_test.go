package services

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/appcontext"
	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/memstore"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

func TestRegistrarFamilyService(t *testing.T) {
	repo := memstore.NewEPPPolicies()
	svc := NewRegistrarFamilyService(repo, policyTestRegistrars)
	ctx := appcontext.WithUserID(context.Background(), "ops@example.com")

	t.Run("created: it only groups", func(t *testing.T) {
		f, err := svc.SaveFamily(ctx, "acme", commands.SaveRegistrarFamilyCommand{
			DisplayName: "Acme Group", Description: "the Acme accreditations", Members: []entities.ClIDType{"rar-b", "rar-a", "rar-a"},
		})
		require.NoError(t, err)
		assert.Equal(t, []entities.ClIDType{"rar-a", "rar-b"}, f.Members, "sorted, without repeats")
		assert.Equal(t, "Acme Group", f.DisplayName)
		assert.Empty(t, f.EPPPolicy)
		assert.Equal(t, "ops@example.com", f.UpdatedBy)

		require.Len(t, repo.Events, 1)
		e := repo.Events[0]
		assert.Equal(t, entities.EventRegistrarFamilySaved, e.Type)
		assert.Equal(t, "ops@example.com", e.Actor)
		assert.Nil(t, e.BeforeState)
		assert.Equal(t, f, e.AfterState)

		got, err := svc.GetFamily(ctx, "acme")
		require.NoError(t, err)
		assert.Equal(t, f, got)
		all, err := svc.ListFamilies(ctx)
		require.NoError(t, err)
		assert.Len(t, all, 1)
	})
	t.Run("refused: a bad name, a member of another family, an unknown member", func(t *testing.T) {
		_, err := svc.SaveFamily(ctx, "Other", commands.SaveRegistrarFamilyCommand{})
		assert.ErrorIs(t, err, entities.ErrInvalidRegistrarFamily)
		_, err = svc.SaveFamily(ctx, "other", commands.SaveRegistrarFamilyCommand{Members: []entities.ClIDType{"rar-a"}})
		assert.ErrorIs(t, err, entities.ErrRegistrarInFamily)
		_, err = svc.SaveFamily(ctx, "other", commands.SaveRegistrarFamilyCommand{Members: []entities.ClIDType{"nobody"}})
		assert.ErrorIs(t, err, entities.ErrRegistrarNotFound)
	})
	t.Run("conditional saves", func(t *testing.T) {
		_, err := svc.SaveFamily(ctx, "acme", commands.SaveRegistrarFamilyCommand{CreateOnly: true})
		assert.ErrorIs(t, err, entities.ErrRegistrarFamilyExists)
		stale := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
		_, err = svc.SaveFamily(ctx, "acme", commands.SaveRegistrarFamilyCommand{ExpectedUpdatedAt: &stale})
		assert.ErrorIs(t, err, entities.ErrRegistrarFamilyChanged)
		_, err = svc.SaveFamily(ctx, "new", commands.SaveRegistrarFamilyCommand{ExpectedUpdatedAt: &stale})
		assert.ErrorIs(t, err, entities.ErrRegistrarFamilyChanged, "nothing stored to match")

		cur, err := svc.GetFamily(ctx, "acme")
		require.NoError(t, err)
		f, err := svc.SaveFamily(ctx, "acme", commands.SaveRegistrarFamilyCommand{Members: []entities.ClIDType{"rar-c"}, ExpectedUpdatedAt: &cur.UpdatedAt})
		require.NoError(t, err)
		assert.Equal(t, []entities.ClIDType{"rar-c"}, f.Members, "members are replaced")
		assert.Empty(t, f.DisplayName, "as is everything else the save carries")
	})
	t.Run("a family with an EPP policy: its members are limited together, so changing them is a change of limits", func(t *testing.T) {
		require.NoError(t, repo.AssignFamilyPolicy(ctx, "acme", entities.EPPPolicyDefault, func(string) []entities.DomainEvent { return nil }))
		events := len(repo.Events)

		_, err := svc.SaveFamily(ctx, "acme", commands.SaveRegistrarFamilyCommand{Members: []entities.ClIDType{"rar-c", "rar-b"}})
		assert.ErrorIs(t, err, entities.ErrRegistrarFamilyLimited, "a member added")
		_, err = svc.SaveFamily(ctx, "acme", commands.SaveRegistrarFamilyCommand{})
		assert.ErrorIs(t, err, entities.ErrRegistrarFamilyLimited, "a member removed")
		assert.ErrorIs(t, svc.DeleteFamily(ctx, "acme", commands.DeleteRegistrarFamilyCommand{}), entities.ErrRegistrarFamilyLimited)
		assert.Len(t, repo.Events, events, "nothing changed, nothing recorded")

		f, err := svc.SaveFamily(ctx, "acme", commands.SaveRegistrarFamilyCommand{DisplayName: "Acme", Members: []entities.ClIDType{"rar-c"}})
		require.NoError(t, err, "its names are the family's to change")
		assert.Equal(t, entities.EPPPolicyDefault, f.EPPPolicy)

		f, err = svc.SaveFamily(ctx, "acme", commands.SaveRegistrarFamilyCommand{Members: []entities.ClIDType{"rar-c", "rar-b"}, MayChangeEPPLimits: true})
		require.NoError(t, err, "with the permission to change limits")
		assert.Len(t, f.Members, 2)
		require.NoError(t, repo.AssignFamilyPolicy(ctx, "acme", "", func(string) []entities.DomainEvent { return nil }))
	})
	t.Run("deleted", func(t *testing.T) {
		require.NoError(t, svc.DeleteFamily(ctx, "acme", commands.DeleteRegistrarFamilyCommand{}))
		e := repo.Events[len(repo.Events)-1]
		assert.Equal(t, entities.EventRegistrarFamilyDeleted, e.Type)
		assert.Nil(t, e.AfterState)
		_, err := svc.GetFamily(ctx, "acme")
		assert.ErrorIs(t, err, entities.ErrRegistrarFamilyNotFound)
		assert.ErrorIs(t, svc.DeleteFamily(ctx, "acme", commands.DeleteRegistrarFamilyCommand{}), entities.ErrRegistrarFamilyNotFound)
	})
}
