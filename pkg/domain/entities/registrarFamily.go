package entities

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Registrar families: the registrars one company holds (ADR 0025). The
// market is consolidated, and a few groups hold many accreditations.
//
//   - A family is platform-wide: who owns a registrar is a fact about the
//     registrar, not a view a registry operator has of it.
//   - A registrar is in at most one family, and families are not nested.
//   - A family groups; by itself it limits nothing. Its members are limited
//     together on EPP only once the family is assigned an EPP policy
//     (EPPPolicy), whose family limits then apply to them as one (ADR 0019).

// Outbox events for family changes. Each carries the family after the
// change as its data, and before and after as its states.
const (
	EventRegistrarFamilySaved   = "registrar.family.saved"
	EventRegistrarFamilyDeleted = "registrar.family.deleted"
)

// Family errors.
var (
	ErrInvalidRegistrarFamily  = errors.New("invalid registrar family")
	ErrRegistrarFamilyNotFound = errors.New("registrar family not found")
	ErrRegistrarInFamily       = errors.New("the registrar is in another family")
	// ErrRegistrarFamilyExists is a create-only save of a family that exists.
	ErrRegistrarFamilyExists = errors.New("registrar family already exists")
	// ErrRegistrarFamilyChanged is a conditional save whose expected version
	// is not the one stored: someone saved in between.
	ErrRegistrarFamilyChanged = errors.New("registrar family changed since it was read")
	// ErrRegistrarFamilyLimited is a change to who is in a family that has
	// an EPP policy, by someone who may not change EPP limits: its members
	// are limited together, so adding or removing one, or deleting the
	// family, changes who is limited.
	ErrRegistrarFamilyLimited = errors.New("the registrar family has an EPP policy: changing its members changes who is limited")
)

// RegistrarFamilyDisplayNameMax is the longest display name, in characters.
const RegistrarFamilyDisplayNameMax = 64

// RegistrarFamily is a group of affiliated registrars.
type RegistrarFamily struct {
	// Name identifies the family: lower-case letters, digits and hyphens.
	Name string `json:"name"`
	// DisplayName is the family as people know it ("Team Internet"); empty
	// shows the name.
	DisplayName string `json:"display_name,omitempty"`
	Description string `json:"description,omitempty"`
	// EPPPolicy is the EPP policy whose family limits cap the members
	// together. Empty is none: the family only groups. It is assigned apart
	// from the family (EPPPolicyService.AssignFamilyPolicy), and a save of
	// the family keeps it.
	EPPPolicy string     `json:"epp_policy,omitempty"`
	Members   []ClIDType `json:"members"`
	// CatalogueMembers are the members that joined by an accepted catalogue
	// suggestion (RegistrarFamilyCatalogue); the others were added by hand.
	// Only these are ever suggested for removal. A save of the family keeps
	// it for the members that stay.
	CatalogueMembers []ClIDType `json:"catalogue_members,omitempty"`
	UpdatedAt        time.Time  `json:"updated_at"`
	UpdatedBy        string     `json:"updated_by,omitempty"`
}

// RegistrarFamilyRef names a registrar's family where the registrar is shown.
type RegistrarFamilyRef struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name,omitempty"`
}

// SameMembers reports whether f has exactly these members, in any order (a
// database's order is its collation's, not Go's).
func (f *RegistrarFamily) SameMembers(members []ClIDType) bool {
	a, b := slices.Clone(f.Members), slices.Clone(members)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(slices.Compact(a), slices.Compact(b))
}

// NewRegistrarFamily returns a validated family, its members sorted and
// without repeats, and no EPP policy.
func NewRegistrarFamily(name, displayName, description string, members []ClIDType) (*RegistrarFamily, error) {
	if !policyNamePattern.MatchString(name) {
		return nil, fmt.Errorf("%w: the name must be 1 to 32 lower-case letters, digits and hyphens, starting with a letter", ErrInvalidRegistrarFamily)
	}
	displayName = strings.TrimSpace(displayName)
	if utf8.RuneCountInString(displayName) > RegistrarFamilyDisplayNameMax {
		return nil, fmt.Errorf("%w: the display name must be at most %d characters", ErrInvalidRegistrarFamily, RegistrarFamilyDisplayNameMax)
	}
	out := make([]ClIDType, 0, len(members))
	for _, m := range members {
		if err := m.Validate(); err != nil {
			return nil, fmt.Errorf("%w: member %q: %w", ErrInvalidRegistrarFamily, m, err)
		}
		out = append(out, m)
	}
	slices.Sort(out)
	out = slices.Compact(out)
	return &RegistrarFamily{Name: name, DisplayName: displayName, Description: strings.TrimSpace(description), Members: out}, nil
}

// Label is the family's display name, or its name when it has none.
func (f *RegistrarFamily) Label() string {
	if f.DisplayName != "" {
		return f.DisplayName
	}
	return f.Name
}
