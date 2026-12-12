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
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// knownRegistrars is a registrar repository that knows only these ClIDs.
type knownRegistrars struct {
	repositories.RegistrarRepository
	clids map[string]bool
}

func (k knownRegistrars) GetByClID(_ context.Context, clid string, _ bool) (*entities.Registrar, error) {
	if !k.clids[clid] {
		return nil, entities.ErrRegistrarNotFound
	}
	return &entities.Registrar{ClID: entities.ClIDType(clid)}, nil
}

var policyTestRegistrars = knownRegistrars{clids: map[string]bool{"rar-a": true, "rar-b": true, "rar-c": true}}

func policyTestService() (*EPPPolicyService, *memstore.EPPPolicies, context.Context) {
	repo := memstore.NewEPPPolicies()
	svc := NewEPPPolicyService(repo, repo, policyTestRegistrars, memstore.NewEPPCreateOutcomes())
	return svc, repo, appcontext.WithUserID(context.Background(), "ops@example.com")
}

func TestEPPPolicyServicePolicies(t *testing.T) {
	svc, repo, ctx := policyTestService()
	limits := entities.DefaultEPPPolicyLimits()
	limits.SessionsPerRegistrar, limits.SessionsPerLogin, limits.SessionsPerFamily, limits.CheckNames = 20, 5, 60, 25

	t.Run("the built-in policies are there before anything is stored", func(t *testing.T) {
		ps, err := svc.ListPolicies(ctx)
		require.NoError(t, err)
		require.Len(t, ps, 2)
		assert.Equal(t, entities.EPPPolicyDefault, ps[0].Name)
		assert.Equal(t, entities.DefaultEPPPolicyLimits(), ps[0].Limits)
		p, err := svc.GetPolicy(ctx, entities.EPPPolicyProbation)
		require.NoError(t, err)
		assert.Equal(t, entities.ProbationEPPPolicyLimits(), p.Limits)
	})
	t.Run("saved, with its event and actor", func(t *testing.T) {
		p, err := svc.SavePolicy(ctx, "gold", commands.SaveEPPPolicyCommand{Description: "Large registrars", Limits: limits})
		require.NoError(t, err)
		assert.Equal(t, "ops@example.com", p.UpdatedBy)
		require.Len(t, repo.Events, 1)
		e := repo.Events[0]
		assert.Equal(t, entities.EventEPPPolicySaved, e.Type)
		assert.Equal(t, "ops@example.com", e.Actor)
		assert.Equal(t, "gold", e.Subject)
	})
	t.Run("refused: a limit below 1, or a bad name", func(t *testing.T) {
		bad := limits
		bad.CheckNames = 0
		_, err := svc.SavePolicy(ctx, "silver", commands.SaveEPPPolicyCommand{Limits: bad})
		assert.ErrorIs(t, err, entities.ErrInvalidEPPPolicy)
		_, err = svc.SavePolicy(ctx, "Gold Plus", commands.SaveEPPPolicyCommand{Limits: limits})
		assert.ErrorIs(t, err, entities.ErrInvalidEPPPolicy)
	})
	t.Run("the built-in policies' limits can change, but they cannot be deleted", func(t *testing.T) {
		_, err := svc.SavePolicy(ctx, entities.EPPPolicyDefault, commands.SaveEPPPolicyCommand{Limits: limits})
		require.NoError(t, err)
		p, err := svc.GetPolicy(ctx, entities.EPPPolicyDefault)
		require.NoError(t, err)
		assert.Equal(t, limits, p.Limits)
		assert.ErrorIs(t, svc.DeletePolicy(ctx, entities.EPPPolicyDefault), entities.ErrEPPPolicyBuiltIn)
	})
	t.Run("a policy in use is not deleted", func(t *testing.T) {
		_, err := svc.AssignPolicy(ctx, "rar-a", commands.AssignEPPPolicyCommand{Policy: "gold"})
		require.NoError(t, err)
		assert.ErrorIs(t, svc.DeletePolicy(ctx, "gold"), entities.ErrEPPPolicyInUse)
		_, err = svc.AssignPolicy(ctx, "rar-a", commands.AssignEPPPolicyCommand{Policy: entities.EPPPolicyDefault})
		require.NoError(t, err)
		require.NoError(t, svc.DeletePolicy(ctx, "gold"))
		assert.ErrorIs(t, svc.DeletePolicy(ctx, "gold"), entities.ErrEPPPolicyNotFound)
	})
}

func TestEPPPolicyServiceAssignmentsAndFamilies(t *testing.T) {
	svc, repo, ctx := policyTestService()
	gold := entities.DefaultEPPPolicyLimits()
	gold.SessionsPerRegistrar, gold.SessionsPerLogin, gold.SessionsPerFamily, gold.CheckNames = 20, 5, 3, 25
	_, err := svc.SavePolicy(ctx, "gold", commands.SaveEPPPolicyCommand{Limits: gold})
	require.NoError(t, err)

	t.Run("a registrar has default until assigned", func(t *testing.T) {
		rp, err := svc.RegistrarPolicy(ctx, "rar-a")
		require.NoError(t, err)
		assert.Equal(t, entities.EPPPolicyDefault, rp.Policy.Name)
		assert.Nil(t, rp.Family)
	})
	t.Run("assigned", func(t *testing.T) {
		rp, err := svc.AssignPolicy(ctx, "rar-a", commands.AssignEPPPolicyCommand{Policy: "gold"})
		require.NoError(t, err)
		assert.Equal(t, "gold", rp.Policy.Name)
		e := repo.Events[len(repo.Events)-1]
		assert.Equal(t, entities.EventEPPPolicyAssigned, e.Type)
		assert.Equal(t, entities.EPPPolicyAssignment{ClID: "rar-a", Policy: ""}, e.BeforeState)
	})
	t.Run("refused: an unknown registrar or policy", func(t *testing.T) {
		_, err := svc.AssignPolicy(ctx, "nobody", commands.AssignEPPPolicyCommand{Policy: "gold"})
		assert.ErrorIs(t, err, entities.ErrRegistrarNotFound)
		_, err = svc.AssignPolicy(ctx, "rar-b", commands.AssignEPPPolicyCommand{Policy: "platinum"})
		assert.ErrorIs(t, err, entities.ErrEPPPolicyNotFound)
	})
	families := NewRegistrarFamilyService(repo, policyTestRegistrars, nil)
	t.Run("a family with no policy only groups", func(t *testing.T) {
		_, err := families.SaveFamily(ctx, "acme", commands.SaveRegistrarFamilyCommand{Members: []entities.ClIDType{"rar-b", "rar-a"}})
		require.NoError(t, err)
		rp, err := svc.RegistrarPolicy(ctx, "rar-b")
		require.NoError(t, err)
		require.NotNil(t, rp.Family)
		assert.Equal(t, "acme", rp.Family.Name)
		assert.Nil(t, rp.FamilyPolicy)
		assert.Equal(t, entities.EPPSessionLimits{PerRegistrar: 10, PerLogin: 10}, rp.SessionLimits(0), "not limited with its family")
	})
	t.Run("a family, under its own policy", func(t *testing.T) {
		f, err := svc.AssignFamilyPolicy(ctx, "acme", commands.AssignFamilyEPPPolicyCommand{Policy: "gold"})
		require.NoError(t, err)
		assert.Equal(t, "gold", f.EPPPolicy)
		assert.Equal(t, []entities.ClIDType{"rar-a", "rar-b"}, f.Members, "the family as stored")
		e := repo.Events[len(repo.Events)-1]
		assert.Equal(t, entities.EventEPPFamilyPolicyAssigned, e.Type)
		assert.Equal(t, entities.EPPFamilyPolicyAssignment{Family: "acme"}, e.BeforeState)
		assert.Equal(t, entities.EPPFamilyPolicyAssignment{Family: "acme", Policy: "gold"}, e.AfterState)
		assert.Equal(t, "ops@example.com", e.Actor)

		rp, err := svc.RegistrarPolicy(ctx, "rar-b")
		require.NoError(t, err)
		assert.Equal(t, entities.EPPPolicyDefault, rp.Policy.Name, "its own policy is unchanged")
		assert.Equal(t, "gold", rp.FamilyPolicy.Name)
		limits := rp.SessionLimits(0)
		assert.Equal(t, entities.EPPSessionLimits{PerRegistrar: 10, PerLogin: 10, Family: "acme", PerFamily: 3}, limits)
		assert.Equal(t, 4, rp.SessionLimits(4).PerLogin, "a login's own cap replaces the policy's")
	})
	t.Run("a save of the family keeps its policy", func(t *testing.T) {
		f, err := families.SaveFamily(ctx, "acme", commands.SaveRegistrarFamilyCommand{DisplayName: "Acme", Members: []entities.ClIDType{"rar-a", "rar-b"}})
		require.NoError(t, err)
		assert.Equal(t, "gold", f.EPPPolicy)
	})
	t.Run("default is a policy like any other for a family", func(t *testing.T) {
		f, err := svc.AssignFamilyPolicy(ctx, "acme", commands.AssignFamilyEPPPolicyCommand{Policy: entities.EPPPolicyDefault})
		require.NoError(t, err)
		assert.Equal(t, entities.EPPPolicyDefault, f.EPPPolicy)
		rp, err := svc.RegistrarPolicy(ctx, "rar-b")
		require.NoError(t, err)
		assert.Equal(t, entities.DefaultEPPPolicyLimits().SessionsPerFamily, rp.SessionLimits(0).PerFamily)
		_, err = svc.AssignFamilyPolicy(ctx, "acme", commands.AssignFamilyEPPPolicyCommand{Policy: "gold"})
		require.NoError(t, err)
	})
	t.Run("refused: an unknown family or policy", func(t *testing.T) {
		_, err := svc.AssignFamilyPolicy(ctx, "nobody", commands.AssignFamilyEPPPolicyCommand{Policy: "gold"})
		assert.ErrorIs(t, err, entities.ErrRegistrarFamilyNotFound)
		_, err = svc.AssignFamilyPolicy(ctx, "acme", commands.AssignFamilyEPPPolicyCommand{Policy: "platinum"})
		assert.ErrorIs(t, err, entities.ErrEPPPolicyNotFound)
	})
	t.Run("a family's policy is in use", func(t *testing.T) {
		_, err := svc.AssignPolicy(ctx, "rar-a", commands.AssignEPPPolicyCommand{})
		require.NoError(t, err)
		assert.ErrorIs(t, svc.DeletePolicy(ctx, "gold"), entities.ErrEPPPolicyInUse)
	})
	t.Run("removed, the family only groups again and the policy is free", func(t *testing.T) {
		f, err := svc.AssignFamilyPolicy(ctx, "acme", commands.AssignFamilyEPPPolicyCommand{})
		require.NoError(t, err)
		assert.Empty(t, f.EPPPolicy)
		rp, err := svc.RegistrarPolicy(ctx, "rar-b")
		require.NoError(t, err)
		assert.False(t, rp.FamilyLimited())
		assert.NoError(t, svc.DeletePolicy(ctx, "gold"))
	})
}

// A save stamps UpdatedAt at the precision PostgreSQL keeps, so the value a
// client is given is the value it reads back and can send in If-Match.
func TestEPPPolicySaveTimeIsMicrosecond(t *testing.T) {
	in := time.Date(2026, 11, 2, 12, 0, 0, 123456789, time.FixedZone("x", 3600))
	got := saveTime(in)
	require.Equal(t, time.UTC, got.Location())
	require.Equal(t, 123456000, got.Nanosecond())
	require.True(t, got.Equal(got.Truncate(time.Microsecond)))
}
