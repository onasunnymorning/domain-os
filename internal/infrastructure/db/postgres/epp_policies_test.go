package postgres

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

// TestEPPPolicyRepository runs the policy repository against the migrated
// test database, inside a transaction that is rolled back.
func TestEPPPolicyRepository(t *testing.T) {
	tx := getTestDB().Begin()
	defer tx.Rollback()
	repo := NewEPPPolicyRepository(tx)
	rars := NewGormRegistrarRepository(tx)
	ctx := context.Background()
	for i, clid := range []string{"rar-pol-a", "rar-pol-b", "rar-pol-c"} {
		rar, err := entities.NewRegistrar(clid, clid+"-name", clid+"@example.com", 8710+i, getValidRegistrarPostalInfoArr())
		require.NoError(t, err)
		_, err = rars.Create(ctx, rar)
		require.NoError(t, err)
	}
	// noEvents records nothing; events records one event and what the
	// repository said was there before.
	noEvents := func() func(*entities.EPPPolicy) []entities.DomainEvent {
		return func(*entities.EPPPolicy) []entities.DomainEvent { return nil }
	}
	var sawPolicy *entities.EPPPolicy
	policyEvent := func(typ string) func(*entities.EPPPolicy) []entities.DomainEvent {
		return func(before *entities.EPPPolicy) []entities.DomainEvent {
			sawPolicy = before
			return []entities.DomainEvent{entities.NewDomainEvent("test", typ, "subject", "msg", map[string]string{"k": "v"})}
		}
	}
	// A save's callback may refuse; these adapt the recorders above to it.
	savePolicyEvent := func(typ string) func(*entities.EPPPolicy) ([]entities.DomainEvent, error) {
		f := policyEvent(typ)
		return func(before *entities.EPPPolicy) ([]entities.DomainEvent, error) { return f(before), nil }
	}
	saveNoEvents := func() func(*entities.EPPPolicy) ([]entities.DomainEvent, error) {
		return func(*entities.EPPPolicy) ([]entities.DomainEvent, error) { return nil, nil }
	}
	refuse := errors.New("refused by the caller")
	countEvents := func(typ string) int64 {
		var n int64
		require.NoError(t, tx.Table("domain_events").Where("type = ?", typ).Count(&n).Error)
		return n
	}

	t.Run("the migration seeded the built-in policies", func(t *testing.T) {
		require.NoError(t, seedEPPPolicies(tx), "seeding again keeps what is there")
		p, err := repo.GetPolicy(ctx, entities.EPPPolicyDefault)
		require.NoError(t, err)
		assert.Equal(t, entities.DefaultEPPPolicyLimits(), p.Limits)
		p, err = repo.GetPolicy(ctx, entities.EPPPolicyProbation)
		require.NoError(t, err)
		assert.Equal(t, entities.ProbationEPPPolicyLimits(), p.Limits)
	})

	gold := &entities.EPPPolicy{Name: "gold-test", Description: "test", UpdatedAt: time.Now().UTC().Truncate(time.Microsecond), UpdatedBy: "ops",
		Limits: func() entities.EPPPolicyLimits {
			l := entities.DefaultEPPPolicyLimits()
			l.SessionsPerRegistrar, l.SessionsPerLogin, l.SessionsPerFamily, l.CheckNames = 20, 5, 60, 25
			l.Rates.Info, l.FamilyRates.Poll, l.CreatesPerDay = entities.EPPRate{PerSecond: 7, Burst: 21}, entities.EPPRate{PerSecond: 2, Burst: 3}, 500
			l.FailedCreates = entities.EPPFailedCreateBudget{Failures: 7, RatioPercent: 75}
			return l
		}()}
	t.Run("saved and replaced, each event told what was there", func(t *testing.T) {
		before := countEvents(entities.EventEPPPolicySaved)
		require.NoError(t, repo.SavePolicy(ctx, gold, savePolicyEvent(entities.EventEPPPolicySaved)))
		assert.Nil(t, sawPolicy, "nothing before a create")
		got, err := repo.GetPolicy(ctx, "gold-test")
		require.NoError(t, err)
		assert.Equal(t, gold.Limits, got.Limits)
		assert.True(t, gold.UpdatedAt.Equal(got.UpdatedAt))
		assert.Equal(t, before+1, countEvents(entities.EventEPPPolicySaved))

		replaced := *gold
		replaced.Limits.CheckNames = 30
		require.NoError(t, repo.SavePolicy(ctx, &replaced, savePolicyEvent(entities.EventEPPPolicySaved)))
		require.NotNil(t, sawPolicy)
		assert.Equal(t, 25, sawPolicy.Limits.CheckNames, "the version replaced, read in the change's transaction")

		// PostgreSQL keeps microseconds: a nanosecond UpdatedAt reads back
		// truncated, which is why the service stamps saves at that precision.
		fine := *gold
		fine.UpdatedAt = time.Date(2026, 11, 2, 12, 0, 0, 123456789, time.UTC)
		require.NoError(t, repo.SavePolicy(ctx, &fine, saveNoEvents()))
		got, err = repo.GetPolicy(ctx, "gold-test")
		require.NoError(t, err)
		assert.True(t, got.UpdatedAt.Equal(fine.UpdatedAt.Truncate(time.Microsecond)), "read back at microsecond precision: %s", got.UpdatedAt)
		assert.False(t, got.UpdatedAt.Equal(fine.UpdatedAt), "not at nanosecond precision")
		require.NoError(t, repo.SavePolicy(ctx, &replaced, saveNoEvents()))

		// A callback that refuses (a create-only save of an existing name) saves nothing.
		third := *gold
		third.Limits.CheckNames = 99
		err = repo.SavePolicy(ctx, &third, func(before *entities.EPPPolicy) ([]entities.DomainEvent, error) {
			if before != nil {
				return nil, refuse
			}
			return nil, nil
		})
		assert.ErrorIs(t, err, refuse)
		got, err = repo.GetPolicy(ctx, "gold-test")
		require.NoError(t, err)
		assert.Equal(t, 30, got.Limits.CheckNames, "unchanged by the refused save")
		assert.Equal(t, before+2, countEvents(entities.EventEPPPolicySaved), "no event for the refused save")
	})
	t.Run("assigned, upserted, then not deletable", func(t *testing.T) {
		var prev []string
		assign := func(clid, policy string) error {
			return repo.AssignPolicy(ctx, entities.ClIDType(clid), policy, func(before string) []entities.DomainEvent {
				prev = append(prev, before)
				return nil
			})
		}
		require.NoError(t, assign("rar-pol-a", entities.EPPPolicyProbation))
		require.NoError(t, assign("rar-pol-a", "gold-test"), "a second assignment replaces the first")
		assert.Equal(t, []string{"", entities.EPPPolicyProbation}, prev)
		as, err := repo.ListAssignments(ctx)
		require.NoError(t, err)
		assert.Equal(t, "gold-test", as["rar-pol-a"])
		assert.ErrorIs(t, repo.DeletePolicy(ctx, "gold-test", noEvents()), entities.ErrEPPPolicyInUse)
		require.NoError(t, assign("rar-pol-a", ""))
		as, err = repo.ListAssignments(ctx)
		require.NoError(t, err)
		assert.NotContains(t, as, entities.ClIDType("rar-pol-a"))
		assert.ErrorIs(t, assign("rar-pol-a", "missing-test"), entities.ErrEPPPolicyNotFound)

		sp := tx.SavePoint("unknown")
		require.NoError(t, sp.Error)
		assert.ErrorIs(t, assign("rar-nobody", "gold-test"), entities.ErrRegistrarNotFound, "the foreign key refuses a registrar that does not exist")
		require.NoError(t, tx.RollbackTo("unknown").Error)
	})
	t.Run("families: members replaced, one family per registrar", func(t *testing.T) {
		var saw *entities.RegistrarFamily
		save := func(f *entities.RegistrarFamily) error {
			return repo.SaveFamily(ctx, f, func(before *entities.RegistrarFamily) ([]entities.DomainEvent, error) { saw = before; return nil, nil })
		}
		// A save does not set the policy: one on the family saved is dropped.
		f := &entities.RegistrarFamily{Name: "acme-test", DisplayName: "Acme", EPPPolicy: "gold-test", Members: []entities.ClIDType{"rar-pol-a", "rar-pol-b"}, UpdatedAt: time.Now().UTC()}
		require.NoError(t, save(f))
		assert.Nil(t, saw)
		got, err := repo.GetFamily(ctx, "acme-test")
		require.NoError(t, err)
		assert.Equal(t, []entities.ClIDType{"rar-pol-a", "rar-pol-b"}, got.Members)
		assert.Equal(t, "Acme", got.DisplayName)
		assert.Empty(t, got.EPPPolicy, "a new family only groups")
		assert.Empty(t, f.EPPPolicy, "and the family saved says so")

		of, err := repo.GetFamilyOf(ctx, "rar-pol-b")
		require.NoError(t, err)
		require.NotNil(t, of)
		assert.Equal(t, "acme-test", of.Name)
		of, err = repo.GetFamilyOf(ctx, "rar-pol-c")
		require.NoError(t, err)
		assert.Nil(t, of, "in no family")

		// The registrar list carries each registrar's family, and filters by it.
		list := func(f queries.ListRegistrarsFilter) map[string]string {
			f.ClidLike = "rar-pol-"
			items, _, err := rars.List(ctx, queries.ListItemsQuery{PageSize: 10, Filter: f})
			require.NoError(t, err)
			out := map[string]string{}
			for _, it := range items {
				out[it.ClID.String()] = "(none)"
				if it.Family != nil {
					out[it.ClID.String()] = it.Family.Name + "/" + it.Family.DisplayName
				}
			}
			return out
		}
		assert.Equal(t, map[string]string{"rar-pol-a": "acme-test/Acme", "rar-pol-b": "acme-test/Acme", "rar-pol-c": "(none)"}, list(queries.ListRegistrarsFilter{}))
		assert.Equal(t, map[string]string{"rar-pol-a": "acme-test/Acme", "rar-pol-b": "acme-test/Acme"}, list(queries.ListRegistrarsFilter{FamilyEquals: "acme-test"}))
		assert.Equal(t, map[string]string{"rar-pol-c": "(none)"}, list(queries.ListRegistrarsFilter{NoFamily: true}))
		assert.Empty(t, list(queries.ListRegistrarsFilter{FamilyEquals: "nobody-test"}))
		assert.Empty(t, list(queries.ListRegistrarsFilter{FamilyEquals: "acme-test", NoFamily: true}))

		// The report's counts: domains by the family of their registrar.
		require.NoError(t, tx.Create(&RegistryOperator{RyID: "famrep-ry", Name: "Family report test", Email: "famrep@example.com"}).Error)
		require.NoError(t, tx.Create(&TLD{Name: "famreptld", Type: "generic", UName: "famreptld", RyID: "famrep-ry"}).Error)
		old, recent := time.Now().UTC().AddDate(-2, 0, 0), time.Now().UTC().AddDate(0, 0, -1)
		for i, d := range []struct {
			clid    string
			created time.Time
		}{{"rar-pol-a", old}, {"rar-pol-a", recent}, {"rar-pol-b", recent}, {"rar-pol-c", recent}} {
			name := fmt.Sprintf("famrep%d.famreptld", i)
			require.NoError(t, tx.Create(&Domain{RoID: int64(990000001 + i), Name: name, OriginalName: name, UName: name, ClID: d.clid, TLDName: "famreptld", ExpiryDate: time.Now().AddDate(1, 0, 0), CreatedAt: d.created}).Error)
		}
		reported, counts, err := repo.FamilyDomainCounts(ctx, entities.RegistrarFamilyReportFilter{TLD: "famreptld"})
		require.NoError(t, err)
		assert.Equal(t, []entities.RegistrarFamilyDomainCount{
			{Family: "", Registrars: 1, Domains: 1},
			{Family: "acme-test", Registrars: 2, Domains: 3},
		}, counts)
		var names []string
		for _, f := range reported {
			names = append(names, f.Name)
		}
		assert.Contains(t, names, "acme-test", "the families come with the counts")
		_, counts, err = repo.FamilyDomainCounts(ctx, entities.RegistrarFamilyReportFilter{TLD: "famreptld", CreatedBefore: time.Now().UTC().AddDate(-1, 0, 0)})
		require.NoError(t, err)
		assert.Equal(t, []entities.RegistrarFamilyDomainCount{{Family: "acme-test", Registrars: 1, Domains: 1}}, counts)
		_, counts, err = repo.FamilyDomainCounts(ctx, entities.RegistrarFamilyReportFilter{TLD: "famreptld", CreatedAfter: time.Now().UTC().AddDate(-1, 0, 0)})
		require.NoError(t, err)
		assert.Equal(t, []entities.RegistrarFamilyDomainCount{{Family: "", Registrars: 1, Domains: 1}, {Family: "acme-test", Registrars: 2, Domains: 2}}, counts)
		_, counts, err = repo.FamilyDomainCounts(ctx, entities.RegistrarFamilyReportFilter{TLD: "no-such-tld"})
		require.NoError(t, err)
		assert.Empty(t, counts)
		_, all, err := repo.FamilyDomainCounts(ctx, entities.RegistrarFamilyReportFilter{})
		require.NoError(t, err)
		assert.NotEmpty(t, all, "every domain, whatever its TLD")
		require.NoError(t, tx.Where("tld_name = ?", "famreptld").Delete(&Domain{}).Error)

		// Catalogue suggestions: the state they are computed from, and a
		// change of several families at once.
		ianaIDs := []int{8710, 8711, 8712}
		st, err := repo.FamilySuggestionState(ctx, ianaIDs[2:])
		require.NoError(t, err)
		require.Len(t, st.Registrars, 1, "only the registrars with a catalogue IANA ID")
		assert.Equal(t, entities.RegistrarIdentity{ClID: "rar-pol-c", Name: "rar-pol-c-name", GurID: 8712}, st.Registrars[0])
		assert.Empty(t, st.Dismissed)
		var acmeSeen *entities.RegistrarFamily
		for _, fam := range st.Families {
			if fam.Name == "acme-test" {
				acmeSeen = fam
			}
		}
		require.NotNil(t, acmeSeen)
		assert.Empty(t, acmeSeen.CatalogueMembers, "its members were added by hand")

		// rar-pol-b moves from acme-test to a new family, with rar-pol-c.
		var planned *entities.RegistrarFamilySuggestionState
		err = repo.ChangeFamilies(ctx, ianaIDs, func(s *entities.RegistrarFamilySuggestionState) ([]*entities.RegistrarFamily, []entities.DomainEvent, error) {
			planned = s
			return []*entities.RegistrarFamily{
				{Name: "acme-test", DisplayName: "Acme", EPPPolicy: "ignored", Members: []entities.ClIDType{"rar-pol-a"}, UpdatedAt: time.Now().UTC()},
				{Name: "cat-test", DisplayName: "Catalogue", Members: []entities.ClIDType{"rar-pol-b", "rar-pol-c"}, CatalogueMembers: []entities.ClIDType{"rar-pol-b", "rar-pol-c"}, UpdatedAt: time.Now().UTC()},
			}, nil, nil
		})
		require.NoError(t, err)
		assert.Len(t, planned.Registrars, 3)
		cat, err := repo.GetFamily(ctx, "cat-test")
		require.NoError(t, err)
		assert.Equal(t, []entities.ClIDType{"rar-pol-b", "rar-pol-c"}, cat.Members)
		assert.Equal(t, cat.Members, cat.CatalogueMembers)
		assert.Empty(t, cat.EPPPolicy)
		got, err = repo.GetFamily(ctx, "acme-test")
		require.NoError(t, err)
		assert.Equal(t, []entities.ClIDType{"rar-pol-a"}, got.Members)
		assert.Empty(t, got.EPPPolicy, "a change of families keeps the stored policy: none here")

		// A save by hand keeps how a member that stays joined; one it adds is by hand.
		byHand := &entities.RegistrarFamily{Name: "cat-test", Members: []entities.ClIDType{"rar-pol-c"}, CatalogueMembers: []entities.ClIDType{"rar-pol-a"}, UpdatedAt: time.Now().UTC()}
		require.NoError(t, repo.SaveFamily(ctx, byHand, func(*entities.RegistrarFamily) ([]entities.DomainEvent, error) { return nil, nil }))
		assert.Equal(t, []entities.ClIDType{"rar-pol-c"}, byHand.CatalogueMembers)
		st, err = repo.FamilySuggestionState(ctx, nil)
		require.NoError(t, err)
		require.Len(t, st.Registrars, 1, "a catalogue member is read whatever its IANA ID")
		assert.Equal(t, entities.ClIDType("rar-pol-c"), st.Registrars[0].ClID)

		// A member of a family the plan does not return is refused, and nothing is stored.
		err = repo.ChangeFamilies(ctx, nil, func(*entities.RegistrarFamilySuggestionState) ([]*entities.RegistrarFamily, []entities.DomainEvent, error) {
			return []*entities.RegistrarFamily{{Name: "thief-test", Members: []entities.ClIDType{"rar-pol-a"}, UpdatedAt: time.Now().UTC()}}, nil, nil
		})
		assert.ErrorIs(t, err, entities.ErrRegistrarInFamily)
		_, err = repo.GetFamily(ctx, "thief-test")
		assert.ErrorIs(t, err, entities.ErrRegistrarFamilyNotFound)

		// Dismissals: kept once, and forgotten together.
		require.NoError(t, repo.DismissFamilySuggestions(ctx, []string{"add_member:x:y", "create_family:x"}, time.Now().UTC(), "ops"))
		require.NoError(t, repo.DismissFamilySuggestions(ctx, []string{"add_member:x:y"}, time.Now().UTC(), "someone else"))
		st, err = repo.FamilySuggestionState(ctx, nil)
		require.NoError(t, err)
		assert.Equal(t, []string{"add_member:x:y", "create_family:x"}, st.Dismissed)
		require.NoError(t, repo.RestoreFamilySuggestions(ctx))
		st, err = repo.FamilySuggestionState(ctx, nil)
		require.NoError(t, err)
		assert.Empty(t, st.Dismissed)

		// Back to the families the rest of the test expects.
		require.NoError(t, repo.DeleteFamily(ctx, "cat-test", func(*entities.RegistrarFamily) ([]entities.DomainEvent, error) { return nil, nil }))
		restore := &entities.RegistrarFamily{Name: "acme-test", DisplayName: "Acme", Members: []entities.ClIDType{"rar-pol-a", "rar-pol-b"}, UpdatedAt: time.Now().UTC()}
		require.NoError(t, repo.SaveFamily(ctx, restore, func(*entities.RegistrarFamily) ([]entities.DomainEvent, error) { return nil, nil }))

		// The policy is assigned apart from the family.
		var prev []string
		assignFamily := func(family, policy string) error {
			return repo.AssignFamilyPolicy(ctx, family, policy, func(before string) []entities.DomainEvent { prev = append(prev, before); return nil })
		}
		require.NoError(t, assignFamily("acme-test", "gold-test"))
		assert.ErrorIs(t, assignFamily("nobody-test", "gold-test"), entities.ErrRegistrarFamilyNotFound)
		assert.ErrorIs(t, assignFamily("acme-test", "platinum-test"), entities.ErrEPPPolicyNotFound)
		got, err = repo.GetFamily(ctx, "acme-test")
		require.NoError(t, err)
		assert.Equal(t, "gold-test", got.EPPPolicy)
		assert.Equal(t, []string{""}, prev, "none before; a refused assignment records nothing")

		f.Members = []entities.ClIDType{"rar-pol-b"}
		require.NoError(t, save(f))
		require.NotNil(t, saw)
		assert.Equal(t, []entities.ClIDType{"rar-pol-a", "rar-pol-b"}, saw.Members, "the family replaced")
		got, err = repo.GetFamily(ctx, "acme-test")
		require.NoError(t, err)
		assert.Equal(t, []entities.ClIDType{"rar-pol-b"}, got.Members)
		assert.Equal(t, "gold-test", got.EPPPolicy, "a save keeps the policy")
		assert.Equal(t, "gold-test", f.EPPPolicy)

		err = save(&entities.RegistrarFamily{Name: "other-test", Members: []entities.ClIDType{"rar-pol-b"}, UpdatedAt: time.Now()})
		assert.ErrorIs(t, err, entities.ErrRegistrarInFamily)
		assert.Contains(t, err.Error(), "acme-test")
		sp := tx.SavePoint("member")
		require.NoError(t, sp.Error)
		assert.ErrorIs(t, save(&entities.RegistrarFamily{Name: "other-test", Members: []entities.ClIDType{"rar-nobody"}, UpdatedAt: time.Now()}),
			entities.ErrRegistrarNotFound)
		require.NoError(t, tx.RollbackTo("member").Error)

		assert.ErrorIs(t, repo.DeletePolicy(ctx, "gold-test", noEvents()), entities.ErrEPPPolicyInUse, "the family's policy")
		require.NoError(t, assignFamily("acme-test", ""))
		got, err = repo.GetFamily(ctx, "acme-test")
		require.NoError(t, err)
		assert.Empty(t, got.EPPPolicy, "removed: the family only groups")
		assert.Equal(t, []string{"", "gold-test"}, prev)
		require.NoError(t, assignFamily("acme-test", "gold-test"))
		refused := errors.New("refused")
		assert.ErrorIs(t, repo.DeleteFamily(ctx, "acme-test", func(*entities.RegistrarFamily) ([]entities.DomainEvent, error) { return nil, refused }), refused)
		_, err = repo.GetFamily(ctx, "acme-test")
		require.NoError(t, err, "a refused deletion deletes nothing")
		require.NoError(t, repo.DeleteFamily(ctx, "acme-test", func(before *entities.RegistrarFamily) ([]entities.DomainEvent, error) {
			saw = before
			return nil, nil
		}))
		assert.Equal(t, "acme-test", saw.Name)
		_, err = repo.GetFamily(ctx, "acme-test")
		assert.ErrorIs(t, err, entities.ErrRegistrarFamilyNotFound)
		require.NoError(t, save(&entities.RegistrarFamily{Name: "other-test", Members: []entities.ClIDType{"rar-pol-b"}, UpdatedAt: time.Now()}),
			"its members are free again")
	})
	t.Run("a registrar deleted takes its assignment and membership with it", func(t *testing.T) {
		require.NoError(t, repo.AssignPolicy(ctx, "rar-pol-c", "gold-test", func(string) []entities.DomainEvent { return nil }))
		require.NoError(t, repo.SaveFamily(ctx, &entities.RegistrarFamily{Name: "solo-test", Members: []entities.ClIDType{"rar-pol-c"}, UpdatedAt: time.Now()},
			func(*entities.RegistrarFamily) ([]entities.DomainEvent, error) { return nil, nil }))
		require.NoError(t, rars.Delete(ctx, "rar-pol-c"))
		as, err := repo.ListAssignments(ctx)
		require.NoError(t, err)
		assert.NotContains(t, as, entities.ClIDType("rar-pol-c"))
		f, err := repo.GetFamily(ctx, "solo-test")
		require.NoError(t, err)
		assert.Empty(t, f.Members)
	})
	t.Run("deleted, with what was there", func(t *testing.T) {
		require.NoError(t, repo.DeletePolicy(ctx, "gold-test", policyEvent(entities.EventEPPPolicyDeleted)))
		require.NotNil(t, sawPolicy)
		assert.Equal(t, 30, sawPolicy.Limits.CheckNames)
		_, err := repo.GetPolicy(ctx, "gold-test")
		assert.ErrorIs(t, err, entities.ErrEPPPolicyNotFound)
		assert.ErrorIs(t, repo.DeletePolicy(ctx, "gold-test", noEvents()), entities.ErrEPPPolicyNotFound)
	})
	t.Run("policies stored before command rates are given their starting values", func(t *testing.T) {
		zero := map[string]any{"creates_per_day": 0}
		for _, prefix := range []string{"rate_", "family_rate_"} {
			for _, class := range []string{"check", "info", "transform", "poll"} {
				zero[prefix+class+"_per_second"], zero[prefix+class+"_burst"] = 0, 0
			}
		}
		old := *gold
		old.Name = "old-test"
		old.Limits.CheckNames, old.Limits.Rates.Check.Burst, old.Limits.FamilyRates.Check.Burst = 1500, 1500, 3000
		require.NoError(t, repo.SavePolicy(ctx, &old, saveNoEvents()))
		for _, prefix := range []string{"failed_creates_", "family_failed_creates_"} {
			zero[prefix+"failures"], zero[prefix+"ratio_percent"] = 0, 0
		}
		require.NoError(t, tx.Model(&EPPPolicyRecord{}).Where("name IN ?", []string{entities.EPPPolicyProbation, "old-test"}).Updates(zero).Error)
		require.NoError(t, seedEPPPolicies(tx))
		p, err := repo.GetPolicy(ctx, entities.EPPPolicyProbation)
		require.NoError(t, err)
		assert.Equal(t, entities.ProbationEPPPolicyLimits(), p.Limits, "a built-in policy its own")
		g, err := repo.GetPolicy(ctx, "old-test")
		require.NoError(t, err)
		want := entities.DefaultEPPPolicyLimits()
		want.Rates.Check.Burst = 1500 // raised to hold its 1500-name check; the family's 3000 already does
		assert.Equal(t, want.Rates, g.Limits.Rates, "any other the default's")
		assert.Equal(t, want.FamilyRates, g.Limits.FamilyRates)
		assert.Zero(t, g.Limits.CreatesPerDay)
		assert.Equal(t, want.FailedCreates, g.Limits.FailedCreates)
		assert.Equal(t, want.FamilyFailedCreates, g.Limits.FamilyFailedCreates)
		assert.Equal(t, 1500, g.Limits.CheckNames, "the rest is kept")
		assert.NoError(t, g.Limits.Validate(), "a valid policy")
	})
}
