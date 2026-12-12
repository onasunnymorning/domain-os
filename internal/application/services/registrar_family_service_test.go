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
	svc := NewRegistrarFamilyService(repo, policyTestRegistrars, nil)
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

func TestRegistrarFamilySuggestions(t *testing.T) {
	catalogue := &entities.RegistrarFamilyCatalogue{AsOf: "2026-12-01", Families: []entities.RegistrarCatalogueGroup{
		{Name: "acme", DisplayName: "Acme Group", Description: "the Acme accreditations", IANAIDs: []int{10, 11, 12}},
	}}
	require.NoError(t, catalogue.Validate())
	ctx := appcontext.WithUserID(context.Background(), "ops@example.com")
	setup := func() (*RegistrarFamilyService, *memstore.EPPPolicies) {
		repo := memstore.NewEPPPolicies()
		repo.Registrars = []entities.RegistrarIdentity{
			{ClID: "rar-a", Name: "A", GurID: 10}, {ClID: "rar-b", Name: "B", GurID: 11}, {ClID: "rar-c", Name: "C", GurID: 12},
			{ClID: "rar-x", Name: "X", GurID: 99},
		}
		return NewRegistrarFamilyService(repo, policyTestRegistrars, catalogue), repo
	}
	suggested := func(t *testing.T, svc *RegistrarFamilyService) []string {
		t.Helper()
		out, err := svc.Suggestions(ctx)
		require.NoError(t, err)
		ids := []string{}
		for _, s := range out.Suggestions {
			ids = append(ids, s.ID)
		}
		return ids
	}

	t.Run("no catalogue suggests nothing", func(t *testing.T) {
		svc := NewRegistrarFamilyService(memstore.NewEPPPolicies(), policyTestRegistrars, nil)
		out, err := svc.Suggestions(ctx)
		require.NoError(t, err)
		assert.Empty(t, out.Suggestions)
		assert.NotNil(t, out.Suggestions, "an empty list, not null")
	})

	t.Run("accept all on a new installation", func(t *testing.T) {
		svc, repo := setup()
		assert.Equal(t, []string{"create_family:acme"}, suggested(t, svc))

		out, err := svc.ApplySuggestions(ctx, commands.ApplyRegistrarFamilySuggestionsCommand{All: true})
		require.NoError(t, err)
		require.Len(t, out.Applied, 1)
		assert.Empty(t, out.Skipped)

		f, err := svc.GetFamily(ctx, "acme")
		require.NoError(t, err)
		assert.Equal(t, "Acme Group", f.DisplayName)
		assert.Equal(t, []entities.ClIDType{"rar-a", "rar-b", "rar-c"}, f.Members)
		assert.Equal(t, f.Members, f.CatalogueMembers)
		assert.Empty(t, f.EPPPolicy, "it only groups")
		assert.Equal(t, "ops@example.com", f.UpdatedBy)

		require.Len(t, repo.Events, 1)
		assert.Equal(t, entities.EventRegistrarFamilySaved, repo.Events[0].Type)
		assert.Equal(t, "ops@example.com", repo.Events[0].Actor)
		assert.Nil(t, repo.Events[0].BeforeState)
		assert.Empty(t, suggested(t, svc), "applied, so no longer due")

		// Nothing due: nothing changes, and no event is written.
		out, err = svc.ApplySuggestions(ctx, commands.ApplyRegistrarFamilySuggestionsCommand{All: true})
		require.NoError(t, err)
		assert.Empty(t, out.Applied)
		assert.Len(t, repo.Events, 1)
	})

	t.Run("a hand-made member is never suggested for removal, a catalogue one the catalogue drops is", func(t *testing.T) {
		svc, _ := setup()
		svc.catalogue = &entities.RegistrarFamilyCatalogue{AsOf: "2026-12-01", Families: []entities.RegistrarCatalogueGroup{
			{Name: "acme", DisplayName: "Acme Group", IANAIDs: []int{10, 11}},
		}}
		_, err := svc.ApplySuggestions(ctx, commands.ApplyRegistrarFamilySuggestionsCommand{All: true})
		require.NoError(t, err)
		// rar-c joins by hand; a save keeps how the others joined.
		f, err := svc.SaveFamily(ctx, "acme", commands.SaveRegistrarFamilyCommand{Members: []entities.ClIDType{"rar-a", "rar-b", "rar-c"}})
		require.NoError(t, err)
		assert.Equal(t, []entities.ClIDType{"rar-a", "rar-b"}, f.CatalogueMembers)
		assert.Empty(t, suggested(t, svc))

		// The next release's catalogue no longer lists IANA ID 11.
		svc.catalogue = &entities.RegistrarFamilyCatalogue{AsOf: "2027-01-01", Families: []entities.RegistrarCatalogueGroup{
			{Name: "acme", DisplayName: "Acme Group", IANAIDs: []int{10}},
		}}
		out, err := svc.Suggestions(ctx)
		require.NoError(t, err)
		require.Len(t, out.Suggestions, 1, "rar-c, added by hand, is left alone")
		assert.Equal(t, "remove_member:acme:rar-b", out.Suggestions[0].ID)
	})

	t.Run("named suggestions: a stale one is skipped, not failed", func(t *testing.T) {
		svc, _ := setup()
		_, err := svc.SaveFamily(ctx, "acme", commands.SaveRegistrarFamilyCommand{Members: []entities.ClIDType{"rar-a"}})
		require.NoError(t, err)
		assert.Equal(t, []string{"add_member:acme:rar-b", "add_member:acme:rar-c"}, suggested(t, svc))

		out, err := svc.ApplySuggestions(ctx, commands.ApplyRegistrarFamilySuggestionsCommand{IDs: []string{"add_member:acme:rar-b", "add_member:acme:rar-b", "create_family:acme"}})
		require.NoError(t, err)
		require.Len(t, out.Applied, 1)
		require.Len(t, out.Skipped, 1)
		assert.Equal(t, "create_family:acme", out.Skipped[0].ID)
		assert.Contains(t, out.Skipped[0].Reason, "no longer suggested")
		f, _ := svc.GetFamily(ctx, "acme")
		assert.Equal(t, []entities.ClIDType{"rar-a", "rar-b"}, f.Members)
		assert.Equal(t, []entities.ClIDType{"rar-b"}, f.CatalogueMembers, "rar-a was added by hand")
	})

	t.Run("ids or all, not both and not neither", func(t *testing.T) {
		svc, _ := setup()
		_, err := svc.ApplySuggestions(ctx, commands.ApplyRegistrarFamilySuggestionsCommand{})
		assert.ErrorIs(t, err, entities.ErrInvalidRegistrarFamily)
		_, err = svc.ApplySuggestions(ctx, commands.ApplyRegistrarFamilySuggestionsCommand{All: true, IDs: []string{"create_family:acme"}})
		assert.ErrorIs(t, err, entities.ErrInvalidRegistrarFamily)
		assert.ErrorIs(t, svc.DismissSuggestions(ctx, commands.DismissRegistrarFamilySuggestionsCommand{}), entities.ErrInvalidRegistrarFamily)
	})

	t.Run("a family with an EPP policy is changed only by someone who may change EPP limits", func(t *testing.T) {
		svc, repo := setup()
		_, err := svc.SaveFamily(ctx, "acme", commands.SaveRegistrarFamilyCommand{Members: []entities.ClIDType{"rar-a"}})
		require.NoError(t, err)
		require.NoError(t, repo.AssignFamilyPolicy(ctx, "acme", entities.EPPPolicyDefault, func(string) []entities.DomainEvent { return nil }))

		out, err := svc.ApplySuggestions(ctx, commands.ApplyRegistrarFamilySuggestionsCommand{All: true})
		require.NoError(t, err)
		assert.Empty(t, out.Applied)
		require.Len(t, out.Skipped, 2)
		assert.Contains(t, out.Skipped[0].Reason, "EPP policy")
		f, _ := svc.GetFamily(ctx, "acme")
		assert.Equal(t, []entities.ClIDType{"rar-a"}, f.Members)

		out, err = svc.ApplySuggestions(ctx, commands.ApplyRegistrarFamilySuggestionsCommand{All: true, MayChangeEPPLimits: true})
		require.NoError(t, err)
		assert.Len(t, out.Applied, 2)
		f, _ = svc.GetFamily(ctx, "acme")
		assert.Equal(t, []entities.ClIDType{"rar-a", "rar-b", "rar-c"}, f.Members)
		assert.Equal(t, entities.EPPPolicyDefault, f.EPPPolicy, "its policy is kept")
	})

	t.Run("dismissed, it does not return until restored", func(t *testing.T) {
		svc, _ := setup()
		_, err := svc.SaveFamily(ctx, "acme", commands.SaveRegistrarFamilyCommand{Members: []entities.ClIDType{"rar-a"}})
		require.NoError(t, err)
		require.NoError(t, svc.DismissSuggestions(ctx, commands.DismissRegistrarFamilySuggestionsCommand{IDs: []string{"add_member:acme:rar-b", "never:suggested"}}))
		assert.Equal(t, []string{"add_member:acme:rar-c"}, suggested(t, svc))
		out, err := svc.Suggestions(ctx)
		require.NoError(t, err)
		assert.Equal(t, 1, out.Dismissed)

		// Accept all leaves a dismissed one alone.
		applied, err := svc.ApplySuggestions(ctx, commands.ApplyRegistrarFamilySuggestionsCommand{All: true})
		require.NoError(t, err)
		assert.Len(t, applied.Applied, 1)
		f, _ := svc.GetFamily(ctx, "acme")
		assert.Equal(t, []entities.ClIDType{"rar-a", "rar-c"}, f.Members)

		require.NoError(t, svc.RestoreSuggestions(ctx))
		assert.Equal(t, []string{"add_member:acme:rar-b"}, suggested(t, svc))
	})
}

func TestRegistrarFamilyReport(t *testing.T) {
	repo := memstore.NewEPPPolicies()
	svc := NewRegistrarFamilyService(repo, policyTestRegistrars, nil)
	ctx := context.Background()
	_, err := svc.SaveFamily(ctx, "acme", commands.SaveRegistrarFamilyCommand{DisplayName: "Acme Group", Members: []entities.ClIDType{"rar-a", "rar-b"}})
	require.NoError(t, err)
	repo.DomainCounts = []entities.RegistrarFamilyDomainCount{{Family: "acme", Registrars: 1, Domains: 3}, {Registrars: 2, Domains: 1}}

	rep, err := svc.Report(ctx, entities.RegistrarFamilyReportFilter{TLD: "example"})
	require.NoError(t, err)
	assert.Equal(t, int64(4), rep.Domains)
	two := 2
	assert.Equal(t, []entities.RegistrarFamilyReportRow{{Family: "acme", DisplayName: "Acme Group", Members: &two, ActiveRegistrars: 1, Domains: 3, Share: 0.75}}, rep.Families)
	assert.Equal(t, entities.RegistrarFamilyReportRow{ActiveRegistrars: 2, Domains: 1, Share: 0.25}, rep.Unaffiliated)

	now := time.Now()
	_, err = svc.Report(ctx, entities.RegistrarFamilyReportFilter{CreatedAfter: now, CreatedBefore: now.Add(-time.Hour)})
	assert.ErrorIs(t, err, entities.ErrInvalidRegistrarFamily, "a period that ends before it starts")
}
