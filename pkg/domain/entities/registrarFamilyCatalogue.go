package entities

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"
)

// The registrar family catalogue (ADR 0025 §7): the groups known to hold
// several accreditations, shipped with the product and keyed by IANA
// registrar ID. It never changes an installation by itself. What it would
// change is offered as suggestions (Suggest), which an administrator accepts
// or dismisses; a family or member made by hand is never touched.

// ErrInvalidRegistrarFamilyCatalogue is a catalogue that breaks its own
// rules; a build that ships one fails its tests.
var ErrInvalidRegistrarFamilyCatalogue = errors.New("invalid registrar family catalogue")

// RegistrarFamilyCatalogue is the shipped list of known registrar groups.
type RegistrarFamilyCatalogue struct {
	// AsOf is the day the list was last reviewed, YYYY-MM-DD.
	AsOf     string                    `json:"as_of"`
	Families []RegistrarCatalogueGroup `json:"families"`
}

// RegistrarCatalogueGroup is one group of the catalogue.
type RegistrarCatalogueGroup struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Description string `json:"description,omitempty"`
	// IANAIDs are the IANA registrar IDs of the accreditations it holds.
	IANAIDs []int `json:"iana_ids"`
}

// Validate checks the catalogue: a review date, valid and distinct family
// names, and no IANA ID twice, since a registrar is in at most one family.
func (c *RegistrarFamilyCatalogue) Validate() error {
	if _, err := time.Parse(time.DateOnly, c.AsOf); err != nil {
		return fmt.Errorf("%w: as_of %q is not a date (YYYY-MM-DD)", ErrInvalidRegistrarFamilyCatalogue, c.AsOf)
	}
	names := map[string]bool{}
	owner := map[int]string{}
	for _, g := range c.Families {
		if _, err := NewRegistrarFamily(g.Name, g.DisplayName, g.Description, nil); err != nil {
			return fmt.Errorf("%w: %s: %w", ErrInvalidRegistrarFamilyCatalogue, g.Name, err)
		}
		if g.DisplayName == "" {
			return fmt.Errorf("%w: %s has no display name", ErrInvalidRegistrarFamilyCatalogue, g.Name)
		}
		if names[g.Name] {
			return fmt.Errorf("%w: %s is listed twice", ErrInvalidRegistrarFamilyCatalogue, g.Name)
		}
		names[g.Name] = true
		if len(g.IANAIDs) == 0 {
			return fmt.Errorf("%w: %s has no IANA IDs", ErrInvalidRegistrarFamilyCatalogue, g.Name)
		}
		for _, id := range g.IANAIDs {
			if id <= 0 {
				return fmt.Errorf("%w: %s: IANA ID %d", ErrInvalidRegistrarFamilyCatalogue, g.Name, id)
			}
			if other, ok := owner[id]; ok {
				return fmt.Errorf("%w: IANA ID %d is in %s and %s", ErrInvalidRegistrarFamilyCatalogue, id, other, g.Name)
			}
			owner[id] = g.Name
		}
	}
	return nil
}

// IANAIDs returns every IANA ID the catalogue names.
func (c *RegistrarFamilyCatalogue) IANAIDs() []int {
	var out []int
	for _, g := range c.Families {
		out = append(out, g.IANAIDs...)
	}
	return out
}

// RegistrarIdentity is a registrar as the catalogue matches it.
type RegistrarIdentity struct {
	ClID ClIDType `json:"clid"`
	Name string   `json:"name"`
	// GurID is its IANA registrar ID; 0 for none.
	GurID int `json:"iana_id"`
}

// RegistrarFamilySuggestionKind is what a suggestion would do.
type RegistrarFamilySuggestionKind string

// The kinds of suggestion.
const (
	// SuggestCreateFamily creates a catalogue family that is not stored,
	// with the registrars of it that are in no family.
	SuggestCreateFamily RegistrarFamilySuggestionKind = "create_family"
	// SuggestAddMember adds a registrar that is in no family to its
	// catalogue family.
	SuggestAddMember RegistrarFamilySuggestionKind = "add_member"
	// SuggestMoveMember moves a registrar from the family it is in to its
	// catalogue family, creating that one if it is not stored.
	SuggestMoveMember RegistrarFamilySuggestionKind = "move_member"
	// SuggestRemoveMember removes a member that joined from the catalogue
	// and that the catalogue no longer lists.
	SuggestRemoveMember RegistrarFamilySuggestionKind = "remove_member"
)

// RegistrarFamilySuggestion is one change the catalogue would make.
type RegistrarFamilySuggestion struct {
	// ID identifies the suggestion: the same change has the same ID for as
	// long as it is due, so a dismissal holds.
	ID   string                        `json:"id"`
	Kind RegistrarFamilySuggestionKind `json:"kind"`
	// Family is the catalogue family the change is to.
	Family      string `json:"family"`
	DisplayName string `json:"display_name,omitempty"`
	Description string `json:"description,omitempty"`
	// Registrars are the registrars it adds, moves or removes: several
	// only for create_family.
	Registrars []RegistrarIdentity `json:"registrars"`
	// FromFamily is the family a move takes the registrar out of.
	FromFamily string `json:"from_family,omitempty"`
	// ChangesEPPLimits says the change adds to or takes from a family that
	// has an EPP policy, so it changes who is limited together and needs
	// the permission to change EPP limits.
	ChangesEPPLimits bool `json:"changes_epp_limits,omitempty"`
}

// RegistrarFamilySuggestionState is what suggestions are computed from, read
// in one go.
type RegistrarFamilySuggestionState struct {
	Families []*RegistrarFamily
	// Registrars are the registrars with one of the catalogue's IANA IDs,
	// and those that are a family's catalogue members.
	Registrars []RegistrarIdentity
	// Dismissed are the IDs of the suggestions an administrator dismissed.
	Dismissed []string
}

// suggestionID identifies a change: what it does, to which family, to which
// registrar and, for a move, out of which family. A registrar that has
// since been moved elsewhere by hand is thus another suggestion, and an
// approval or a dismissal of the earlier one does not apply to it.
func suggestionID(kind RegistrarFamilySuggestionKind, family, from string, clid ClIDType) string {
	switch kind {
	case SuggestCreateFamily:
		return string(kind) + ":" + family
	case SuggestMoveMember:
		return string(kind) + ":" + family + ":" + from + ":" + clid.String()
	}
	return string(kind) + ":" + family + ":" + clid.String()
}

// Suggest returns the changes that would bring the stored families in line
// with the catalogue, without those dismissed, in a stable order: by family,
// then creations, additions, moves and removals, each by registrar.
//
// Only registrars that exist here are matched, by IANA ID. A catalogue
// family none of whose registrars exist suggests nothing. A registrar in
// the right family already suggests nothing, however it got there. Dismissing
// the creation of a family dismisses everything that would create it.
func (c *RegistrarFamilyCatalogue) Suggest(st *RegistrarFamilySuggestionState) []RegistrarFamilySuggestion {
	all := c.suggest(st)
	dismissed := map[string]bool{}
	for _, id := range st.Dismissed {
		dismissed[id] = true
	}
	stored := map[string]bool{}
	for _, f := range st.Families {
		stored[f.Name] = true
	}
	out := make([]RegistrarFamilySuggestion, 0, len(all))
	for _, s := range all {
		if dismissed[s.ID] {
			continue
		}
		if !stored[s.Family] && dismissed[suggestionID(SuggestCreateFamily, s.Family, "", "")] {
			continue
		}
		out = append(out, s)
	}
	return out
}

// DismissedCount is how many of the dismissed suggestions would be due if
// they were restored.
func (c *RegistrarFamilyCatalogue) DismissedCount(st *RegistrarFamilySuggestionState) int {
	undismissed := *st
	undismissed.Dismissed = nil
	return len(c.suggest(&undismissed)) - len(c.Suggest(st))
}

func (c *RegistrarFamilyCatalogue) suggest(st *RegistrarFamilySuggestionState) []RegistrarFamilySuggestion {
	if len(c.Families) == 0 {
		// No catalogue suggests nothing; it does not take back what an
		// earlier one brought in.
		return nil
	}
	// Every ID the catalogue lists, in whatever group: a member whose ID
	// moved to another group is a move, suggested there, not a removal.
	anywhere := map[int]bool{}
	for _, id := range c.IANAIDs() {
		anywhere[id] = true
	}
	// removals are a stored family's catalogue members the catalogue no
	// longer lists at all: of a group it still has, or of one it dropped.
	removals := func(stored *RegistrarFamily, base RegistrarFamilySuggestion, byClID map[ClIDType]RegistrarIdentity) []RegistrarFamilySuggestion {
		var out []RegistrarFamilySuggestion
		members := slices.Clone(stored.CatalogueMembers)
		slices.Sort(members)
		for _, m := range members {
			r, known := byClID[m]
			if !known || anywhere[r.GurID] || !slices.Contains(stored.Members, m) {
				continue
			}
			s := base
			s.Kind, s.Registrars, s.ChangesEPPLimits = SuggestRemoveMember, []RegistrarIdentity{r}, stored.EPPPolicy != ""
			out = append(out, s)
		}
		return out
	}
	families := map[string]*RegistrarFamily{}
	familyOf := map[ClIDType]*RegistrarFamily{}
	for _, f := range st.Families {
		families[f.Name] = f
		for _, m := range f.Members {
			familyOf[m] = f
		}
	}
	registrars := slices.Clone(st.Registrars)
	slices.SortFunc(registrars, func(a, b RegistrarIdentity) int { return cmp.Compare(a.ClID, b.ClID) })
	byClID := map[ClIDType]RegistrarIdentity{}
	for _, r := range registrars {
		byClID[r.ClID] = r
	}
	groups := slices.Clone(c.Families)
	slices.SortFunc(groups, func(a, b RegistrarCatalogueGroup) int { return cmp.Compare(a.Name, b.Name) })

	var out []RegistrarFamilySuggestion
	for _, g := range groups {
		listed := map[int]bool{}
		for _, id := range g.IANAIDs {
			listed[id] = true
		}
		stored := families[g.Name]
		limited := stored != nil && stored.EPPPolicy != ""
		base := RegistrarFamilySuggestion{Family: g.Name, DisplayName: g.DisplayName, Description: g.Description}

		var free []RegistrarIdentity
		var adds, moves, removes []RegistrarFamilySuggestion
		for _, r := range registrars {
			if !listed[r.GurID] {
				continue
			}
			in := familyOf[r.ClID]
			s := base
			s.Registrars = []RegistrarIdentity{r}
			switch {
			case in == nil && stored == nil:
				free = append(free, r)
			case in == nil:
				s.Kind, s.ChangesEPPLimits = SuggestAddMember, limited
				adds = append(adds, s)
			case in.Name != g.Name:
				s.Kind, s.FromFamily, s.ChangesEPPLimits = SuggestMoveMember, in.Name, limited || in.EPPPolicy != ""
				moves = append(moves, s)
			}
		}
		if stored != nil {
			removes = removals(stored, base, byClID)
		}
		if len(free) > 0 {
			s := base
			s.Kind, s.Registrars = SuggestCreateFamily, free
			out = append(out, s)
		}
		out = append(out, adds...)
		out = append(out, moves...)
		out = append(out, removes...)
	}
	// A family of a group the catalogue dropped keeps its members made by
	// hand, and itself; those the catalogue brought in are removals.
	inCatalogue := map[string]bool{}
	for _, g := range groups {
		inCatalogue[g.Name] = true
	}
	for _, f := range st.Families {
		if !inCatalogue[f.Name] {
			out = append(out, removals(f, RegistrarFamilySuggestion{Family: f.Name, DisplayName: f.DisplayName}, byClID)...)
		}
	}
	slices.SortStableFunc(out, func(a, b RegistrarFamilySuggestion) int { return cmp.Compare(a.Family, b.Family) })
	for i := range out {
		out[i].ID = suggestionID(out[i].Kind, out[i].Family, out[i].FromFamily, out[i].Registrars[0].ClID)
	}
	return out
}

// ApplyRegistrarFamilySuggestions returns the families as they are once the
// suggestions are applied to families: only those that change, each whole,
// by name. A family a suggestion needs and that is not there is made from
// the suggestion, with no EPP policy. The registrars a suggestion brings in
// become catalogue members.
func ApplyRegistrarFamilySuggestions(families []*RegistrarFamily, suggestions []RegistrarFamilySuggestion) []*RegistrarFamily {
	work := map[string]*RegistrarFamily{}
	for _, f := range families {
		c := *f
		c.Members, c.CatalogueMembers = slices.Clone(f.Members), slices.Clone(f.CatalogueMembers)
		work[f.Name] = &c
	}
	changed := map[string]bool{}
	target := func(s RegistrarFamilySuggestion) *RegistrarFamily {
		f, ok := work[s.Family]
		if !ok {
			f = &RegistrarFamily{Name: s.Family, DisplayName: s.DisplayName, Description: s.Description}
			work[s.Family] = f
		}
		changed[s.Family] = true
		return f
	}
	drop := func(name string, clid ClIDType) {
		f, ok := work[name]
		if !ok {
			return
		}
		is := func(m ClIDType) bool { return m == clid }
		f.Members = slices.DeleteFunc(f.Members, is)
		f.CatalogueMembers = slices.DeleteFunc(f.CatalogueMembers, is)
		changed[name] = true
	}
	for _, s := range suggestions {
		for _, r := range s.Registrars {
			switch s.Kind {
			case SuggestRemoveMember:
				drop(s.Family, r.ClID)
				continue
			case SuggestMoveMember:
				drop(s.FromFamily, r.ClID)
			}
			f := target(s)
			f.Members = append(f.Members, r.ClID)
			f.CatalogueMembers = append(f.CatalogueMembers, r.ClID)
		}
	}
	out := make([]*RegistrarFamily, 0, len(changed))
	for name := range changed {
		f := work[name]
		slices.Sort(f.Members)
		f.Members = slices.Compact(f.Members)
		slices.Sort(f.CatalogueMembers)
		f.CatalogueMembers = slices.Compact(f.CatalogueMembers)
		if f.Members == nil {
			f.Members = []ClIDType{}
		}
		out = append(out, f)
	}
	slices.SortFunc(out, func(a, b *RegistrarFamily) int { return cmp.Compare(a.Name, b.Name) })
	return out
}

// RegistrarFamilySuggestions is what the catalogue suggests now.
type RegistrarFamilySuggestions struct {
	// CatalogueAsOf is the day the shipped catalogue was last reviewed.
	CatalogueAsOf string                      `json:"catalogue_as_of"`
	Suggestions   []RegistrarFamilySuggestion `json:"suggestions"`
	// Dismissed is how many more would be suggested if the dismissed ones
	// were restored.
	Dismissed int `json:"dismissed"`
}

// RegistrarFamilySuggestionsApplied is the outcome of accepting suggestions.
type RegistrarFamilySuggestionsApplied struct {
	Applied []RegistrarFamilySuggestion        `json:"applied"`
	Skipped []RegistrarFamilySuggestionSkipped `json:"skipped"`
}

// RegistrarFamilySuggestionSkipped is a suggestion that was asked for and
// not applied, with the reason.
type RegistrarFamilySuggestionSkipped struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}
