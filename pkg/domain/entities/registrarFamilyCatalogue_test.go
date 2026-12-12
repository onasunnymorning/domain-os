package entities

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testCatalogue() *RegistrarFamilyCatalogue {
	return &RegistrarFamilyCatalogue{AsOf: "2026-12-01", Families: []RegistrarCatalogueGroup{
		{Name: "acme", DisplayName: "Acme Group", Description: "the Acme accreditations", IANAIDs: []int{10, 11, 12}},
		{Name: "zenith", DisplayName: "Zenith", IANAIDs: []int{20}},
	}}
}

func TestRegistrarFamilyCatalogueValidate(t *testing.T) {
	require.NoError(t, testCatalogue().Validate())

	for name, change := range map[string]func(c *RegistrarFamilyCatalogue){
		"no date":            func(c *RegistrarFamilyCatalogue) { c.AsOf = "December" },
		"bad name":           func(c *RegistrarFamilyCatalogue) { c.Families[0].Name = "Acme Group" },
		"no display name":    func(c *RegistrarFamilyCatalogue) { c.Families[0].DisplayName = "" },
		"a name twice":       func(c *RegistrarFamilyCatalogue) { c.Families[1].Name = "acme" },
		"no IDs":             func(c *RegistrarFamilyCatalogue) { c.Families[1].IANAIDs = nil },
		"an ID of nothing":   func(c *RegistrarFamilyCatalogue) { c.Families[1].IANAIDs = []int{0} },
		"an ID in two":       func(c *RegistrarFamilyCatalogue) { c.Families[1].IANAIDs = []int{12} },
		"an ID twice in one": func(c *RegistrarFamilyCatalogue) { c.Families[0].IANAIDs = []int{10, 10} },
	} {
		t.Run(name, func(t *testing.T) {
			c := testCatalogue()
			change(c)
			assert.ErrorIs(t, c.Validate(), ErrInvalidRegistrarFamilyCatalogue)
		})
	}
}

func ids(ss []RegistrarFamilySuggestion) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = s.ID
	}
	return out
}

func TestRegistrarFamilyCatalogueSuggest(t *testing.T) {
	c := testCatalogue()
	a, b, x := RegistrarIdentity{ClID: "rar-a", Name: "A", GurID: 10}, RegistrarIdentity{ClID: "rar-b", Name: "B", GurID: 11}, RegistrarIdentity{ClID: "rar-x", Name: "X", GurID: 99}

	t.Run("nothing here, nothing suggested", func(t *testing.T) {
		assert.Empty(t, c.Suggest(&RegistrarFamilySuggestionState{}))
		assert.Empty(t, c.Suggest(&RegistrarFamilySuggestionState{Registrars: []RegistrarIdentity{x}}), "an IANA ID the catalogue does not name")
	})

	t.Run("a new installation: create the family with the registrars that exist", func(t *testing.T) {
		got := c.Suggest(&RegistrarFamilySuggestionState{Registrars: []RegistrarIdentity{b, a, x}})
		require.Len(t, got, 1)
		assert.Equal(t, "create_family:acme", got[0].ID)
		assert.Equal(t, SuggestCreateFamily, got[0].Kind)
		assert.Equal(t, "Acme Group", got[0].DisplayName)
		assert.Equal(t, []RegistrarIdentity{a, b}, got[0].Registrars, "by ClID")
		assert.False(t, got[0].ChangesEPPLimits)
	})

	t.Run("a registrar that appears later is an addition", func(t *testing.T) {
		st := &RegistrarFamilySuggestionState{
			Families:   []*RegistrarFamily{{Name: "acme", Members: []ClIDType{"rar-a"}, CatalogueMembers: []ClIDType{"rar-a"}}},
			Registrars: []RegistrarIdentity{a, b},
		}
		got := c.Suggest(st)
		assert.Equal(t, []string{"add_member:acme:rar-b"}, ids(got))
		assert.False(t, got[0].ChangesEPPLimits)

		st.Families[0].EPPPolicy = "gold"
		assert.True(t, c.Suggest(st)[0].ChangesEPPLimits, "the family is limited together")
	})

	t.Run("a registrar in the right family suggests nothing, however it got there", func(t *testing.T) {
		got := c.Suggest(&RegistrarFamilySuggestionState{
			Families:   []*RegistrarFamily{{Name: "acme", Members: []ClIDType{"rar-a", "rar-b"}}},
			Registrars: []RegistrarIdentity{a, b},
		})
		assert.Empty(t, got)
	})

	t.Run("a registrar in another family is a move, to a family made if need be", func(t *testing.T) {
		st := &RegistrarFamilySuggestionState{
			Families:   []*RegistrarFamily{{Name: "mine", EPPPolicy: "gold", Members: []ClIDType{"rar-a"}}},
			Registrars: []RegistrarIdentity{a, b},
		}
		got := c.Suggest(st)
		assert.Equal(t, []string{"create_family:acme", "move_member:acme:mine:rar-a"}, ids(got))
		assert.Equal(t, []RegistrarIdentity{b}, got[0].Registrars)
		assert.Equal(t, "mine", got[1].FromFamily)
		assert.True(t, got[1].ChangesEPPLimits, "it leaves a limited family")
	})

	t.Run("only a catalogue member the catalogue dropped is a removal", func(t *testing.T) {
		st := &RegistrarFamilySuggestionState{
			Families: []*RegistrarFamily{{
				Name: "acme", Members: []ClIDType{"rar-a", "rar-hand", "rar-x"}, CatalogueMembers: []ClIDType{"rar-a", "rar-x"},
			}},
			Registrars: []RegistrarIdentity{a, x, {ClID: "rar-hand", GurID: 98}},
		}
		assert.Equal(t, []string{"remove_member:acme:rar-x"}, ids(c.Suggest(st)), "rar-hand was added by hand")
	})

	t.Run("a registrar the catalogue lists in another group is a move only, not also a removal", func(t *testing.T) {
		// rar-z (20) joined acme from an earlier catalogue; this one lists 20 under zenith.
		z := RegistrarIdentity{ClID: "rar-z", GurID: 20}
		st := &RegistrarFamilySuggestionState{
			Families:   []*RegistrarFamily{{Name: "acme", Members: []ClIDType{"rar-a", "rar-z"}, CatalogueMembers: []ClIDType{"rar-a", "rar-z"}}},
			Registrars: []RegistrarIdentity{a, z},
		}
		assert.Equal(t, []string{"move_member:zenith:acme:rar-z"}, ids(c.Suggest(st)))
		st.Dismissed = []string{"move_member:zenith:acme:rar-z"}
		assert.Empty(t, c.Suggest(st), "dismissed, the registrar stays where it is")
	})

	t.Run("a move names the family it is out of, so one made since is another suggestion", func(t *testing.T) {
		st := &RegistrarFamilySuggestionState{
			Families:   []*RegistrarFamily{{Name: "acme", Members: []ClIDType{}}, {Name: "other", Members: []ClIDType{"rar-a"}}},
			Registrars: []RegistrarIdentity{a},
			Dismissed:  []string{"move_member:acme:mine:rar-a"},
		}
		assert.Equal(t, []string{"move_member:acme:other:rar-a"}, ids(c.Suggest(st)))
	})

	t.Run("a group the catalogue dropped gives up the members it brought in, and keeps the rest", func(t *testing.T) {
		st := &RegistrarFamilySuggestionState{
			Families: []*RegistrarFamily{{
				Name: "dropped", DisplayName: "Dropped Group", EPPPolicy: "gold",
				Members: []ClIDType{"rar-hand", "rar-x"}, CatalogueMembers: []ClIDType{"rar-x"},
			}},
			Registrars: []RegistrarIdentity{x, {ClID: "rar-hand", GurID: 98}},
		}
		got := c.Suggest(st)
		require.Equal(t, []string{"remove_member:dropped:rar-x"}, ids(got))
		assert.Equal(t, "Dropped Group", got[0].DisplayName)
		assert.True(t, got[0].ChangesEPPLimits)

		after := ApplyRegistrarFamilySuggestions(st.Families, got)
		require.Len(t, after, 1)
		assert.Equal(t, []ClIDType{"rar-hand"}, after[0].Members, "the family and its hand-made member stay")

		assert.Empty(t, (&RegistrarFamilyCatalogue{}).Suggest(st), "no catalogue suggests nothing")
	})

	t.Run("a dismissed suggestion does not return", func(t *testing.T) {
		st := &RegistrarFamilySuggestionState{
			Families:   []*RegistrarFamily{{Name: "acme", Members: []ClIDType{}}, {Name: "mine", Members: []ClIDType{"rar-b"}}},
			Registrars: []RegistrarIdentity{a, b},
			Dismissed:  []string{"add_member:acme:rar-a", "gone:long:ago"},
		}
		assert.Equal(t, []string{"move_member:acme:mine:rar-b"}, ids(c.Suggest(st)))
		assert.Equal(t, 1, c.DismissedCount(st), "only the one that would be due")
	})

	t.Run("dismissing a family's creation dismisses what would create it", func(t *testing.T) {
		st := &RegistrarFamilySuggestionState{
			Families:   []*RegistrarFamily{{Name: "mine", Members: []ClIDType{"rar-a"}}},
			Registrars: []RegistrarIdentity{a, b},
			Dismissed:  []string{"create_family:acme"},
		}
		assert.Empty(t, c.Suggest(st))
		assert.Equal(t, 2, c.DismissedCount(st))

		// Once the family exists, made by hand, its registrars are suggested.
		st.Families = append(st.Families, &RegistrarFamily{Name: "acme", Members: []ClIDType{}})
		assert.Equal(t, []string{"add_member:acme:rar-b", "move_member:acme:mine:rar-a"}, ids(c.Suggest(st)))
	})
}

func TestApplyRegistrarFamilySuggestions(t *testing.T) {
	c := testCatalogue()
	st := &RegistrarFamilySuggestionState{
		Families: []*RegistrarFamily{
			{Name: "mine", EPPPolicy: "gold", Members: []ClIDType{"rar-a", "rar-keep"}, CatalogueMembers: []ClIDType{"rar-a"}},
			{Name: "zenith", DisplayName: "Zenith as we call it", Members: []ClIDType{"rar-old", "rar-hand"}, CatalogueMembers: []ClIDType{"rar-old"}},
			{Name: "untouched", Members: []ClIDType{"rar-u"}},
		},
		Registrars: []RegistrarIdentity{
			{ClID: "rar-a", GurID: 10}, {ClID: "rar-b", GurID: 11}, {ClID: "rar-c", GurID: 12},
			{ClID: "rar-z", GurID: 20}, {ClID: "rar-old", GurID: 77},
		},
	}
	suggestions := c.Suggest(st)
	require.Equal(t, []string{"create_family:acme", "move_member:acme:mine:rar-a", "add_member:zenith:rar-z", "remove_member:zenith:rar-old"}, ids(suggestions))

	got := ApplyRegistrarFamilySuggestions(st.Families, suggestions)
	require.Len(t, got, 3, "the untouched family is not returned")

	acme, mine, zenith := got[0], got[1], got[2]
	assert.Equal(t, "acme", acme.Name)
	assert.Equal(t, "Acme Group", acme.DisplayName)
	assert.Equal(t, "the Acme accreditations", acme.Description)
	assert.Empty(t, acme.EPPPolicy, "a family the catalogue makes only groups")
	assert.Equal(t, []ClIDType{"rar-a", "rar-b", "rar-c"}, acme.Members)
	assert.Equal(t, acme.Members, acme.CatalogueMembers)

	assert.Equal(t, []ClIDType{"rar-keep"}, mine.Members)
	assert.Empty(t, mine.CatalogueMembers)
	assert.Equal(t, "gold", mine.EPPPolicy)

	assert.Equal(t, "Zenith as we call it", zenith.DisplayName, "a stored family keeps its own names")
	assert.Equal(t, []ClIDType{"rar-hand", "rar-z"}, zenith.Members)
	assert.Equal(t, []ClIDType{"rar-z"}, zenith.CatalogueMembers)

	// The input is not changed, and applied suggestions are no longer due.
	assert.Equal(t, []ClIDType{"rar-a", "rar-keep"}, st.Families[0].Members)
	st.Families = []*RegistrarFamily{got[0], got[1], got[2], st.Families[2]}
	assert.Empty(t, c.Suggest(st))

	// One of several: only its family changes.
	one := ApplyRegistrarFamilySuggestions([]*RegistrarFamily{{Name: "mine", Members: []ClIDType{"rar-a"}}}, suggestions[1:2])
	require.Len(t, one, 2)
	assert.Equal(t, []ClIDType{"rar-a"}, one[0].Members, "the move made acme")
	assert.Equal(t, []ClIDType{}, one[1].Members)
}
