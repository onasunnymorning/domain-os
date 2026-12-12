package memstore

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// EPPPolicies is an in-memory repositories.EPPPolicyRepository and
// repositories.RegistrarFamilyRepository for tests, with the Postgres
// repository's rules: a policy in use is not deleted, a registrar is in at
// most one family, and a family's save keeps its EPP policy. Events are
// kept in Events.
type EPPPolicies struct {
	mu          sync.Mutex
	policies    map[string]*entities.EPPPolicy
	assignments map[entities.ClIDType]string
	families    map[string]*entities.RegistrarFamily
	dismissed   map[string]bool
	// Registrars are the registrars FamilySuggestionState matches the
	// catalogue against; a test sets them.
	Registrars []entities.RegistrarIdentity
	// DomainCounts is what FamilyDomainCounts answers; a test sets it.
	DomainCounts []entities.RegistrarFamilyDomainCount
	Events       []entities.DomainEvent
}

// NewEPPPolicies returns an empty repository.
func NewEPPPolicies() *EPPPolicies {
	return &EPPPolicies{
		policies: map[string]*entities.EPPPolicy{}, assignments: map[entities.ClIDType]string{},
		families: map[string]*entities.RegistrarFamily{}, dismissed: map[string]bool{},
	}
}

func (r *EPPPolicies) ListPolicies(context.Context) ([]*entities.EPPPolicy, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]*entities.EPPPolicy, 0, len(r.policies))
	for _, p := range r.policies {
		c := *p
		out = append(out, &c)
	}
	slices.SortFunc(out, func(a, b *entities.EPPPolicy) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

func (r *EPPPolicies) GetPolicy(_ context.Context, name string) (*entities.EPPPolicy, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.policies[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s", entities.ErrEPPPolicyNotFound, name)
	}
	c := *p
	return &c, nil
}

func (r *EPPPolicies) SavePolicy(_ context.Context, p *entities.EPPPolicy, events func(*entities.EPPPolicy) ([]entities.DomainEvent, error)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	before := r.policies[p.Name]
	evs, err := events(before)
	if err != nil {
		return err // nothing saved, as in the transaction
	}
	c := *p
	r.policies[p.Name] = &c
	r.Events = append(r.Events, evs...)
	return nil
}

func (r *EPPPolicies) DeletePolicy(_ context.Context, name string, events func(*entities.EPPPolicy) []entities.DomainEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	before, ok := r.policies[name]
	if !ok {
		return fmt.Errorf("%w: %s", entities.ErrEPPPolicyNotFound, name)
	}
	for clid, p := range r.assignments {
		if p == name {
			return fmt.Errorf("%w: assigned to %s", entities.ErrEPPPolicyInUse, clid)
		}
	}
	for _, f := range r.families {
		if f.EPPPolicy == name {
			return fmt.Errorf("%w: assigned to %s", entities.ErrEPPPolicyInUse, f.Name)
		}
	}
	delete(r.policies, name)
	r.Events = append(r.Events, events(before)...)
	return nil
}

func (r *EPPPolicies) ListAssignments(context.Context) (map[entities.ClIDType]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[entities.ClIDType]string, len(r.assignments))
	for k, v := range r.assignments {
		out[k] = v
	}
	return out, nil
}

func (r *EPPPolicies) AssignPolicy(_ context.Context, clid entities.ClIDType, policy string, events func(string) []entities.DomainEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	before := r.assignments[clid]
	if policy == "" {
		delete(r.assignments, clid)
	} else {
		r.assignments[clid] = policy
	}
	r.Events = append(r.Events, events(before)...)
	return nil
}

func (r *EPPPolicies) ListFamilies(context.Context) ([]*entities.RegistrarFamily, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]*entities.RegistrarFamily, 0, len(r.families))
	for _, f := range r.families {
		c := *f
		out = append(out, &c)
	}
	slices.SortFunc(out, func(a, b *entities.RegistrarFamily) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

func (r *EPPPolicies) GetFamily(_ context.Context, name string) (*entities.RegistrarFamily, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f, ok := r.families[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s", entities.ErrRegistrarFamilyNotFound, name)
	}
	c := *f
	return &c, nil
}

func (r *EPPPolicies) GetFamilyOf(_ context.Context, clid entities.ClIDType) (*entities.RegistrarFamily, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, f := range r.families {
		if slices.Contains(f.Members, clid) {
			c := *f
			return &c, nil
		}
	}
	return nil, nil
}

func (r *EPPPolicies) SaveFamily(_ context.Context, f *entities.RegistrarFamily, events func(*entities.RegistrarFamily) ([]entities.DomainEvent, error)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, other := range r.families {
		if other.Name == f.Name {
			continue
		}
		for _, m := range f.Members {
			if slices.Contains(other.Members, m) {
				return fmt.Errorf("%w: %s is in %s", entities.ErrRegistrarInFamily, m, other.Name)
			}
		}
	}
	before := r.families[f.Name]
	f.EPPPolicy, f.CatalogueMembers = "", nil
	if before != nil {
		f.EPPPolicy = before.EPPPolicy
		for _, m := range f.Members {
			if slices.Contains(before.CatalogueMembers, m) {
				f.CatalogueMembers = append(f.CatalogueMembers, m)
			}
		}
	}
	evs, err := events(before)
	if err != nil {
		return err // nothing saved, as in the transaction
	}
	c := *f
	r.families[f.Name] = &c
	r.Events = append(r.Events, evs...)
	return nil
}

func (r *EPPPolicies) FamilySuggestionState(_ context.Context, ianaIDs []int) (*entities.RegistrarFamilySuggestionState, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.suggestionState(ianaIDs), nil
}

func (r *EPPPolicies) suggestionState(ianaIDs []int) *entities.RegistrarFamilySuggestionState {
	st := &entities.RegistrarFamilySuggestionState{}
	var catalogueMembers []entities.ClIDType
	for _, f := range r.families {
		c := *f
		c.Members, c.CatalogueMembers = slices.Clone(f.Members), slices.Clone(f.CatalogueMembers)
		st.Families = append(st.Families, &c)
		catalogueMembers = append(catalogueMembers, f.CatalogueMembers...)
	}
	slices.SortFunc(st.Families, func(a, b *entities.RegistrarFamily) int { return strings.Compare(a.Name, b.Name) })
	for _, reg := range r.Registrars {
		if slices.Contains(ianaIDs, reg.GurID) || slices.Contains(catalogueMembers, reg.ClID) {
			st.Registrars = append(st.Registrars, reg)
		}
	}
	for id := range r.dismissed {
		st.Dismissed = append(st.Dismissed, id)
	}
	slices.Sort(st.Dismissed)
	return st
}

func (r *EPPPolicies) ChangeFamilies(_ context.Context, ianaIDs []int, plan func(*entities.RegistrarFamilySuggestionState) ([]*entities.RegistrarFamily, []entities.DomainEvent, error)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	families, evs, err := plan(r.suggestionState(ianaIDs))
	if err != nil {
		return err // nothing saved, as in the transaction
	}
	changed := map[string]bool{}
	for _, f := range families {
		changed[f.Name] = true
	}
	for _, f := range families {
		for _, other := range r.families {
			if changed[other.Name] {
				continue
			}
			for _, m := range f.Members {
				if slices.Contains(other.Members, m) {
					return fmt.Errorf("%w: %s is in %s", entities.ErrRegistrarInFamily, m, other.Name)
				}
			}
		}
	}
	for _, f := range families {
		f.EPPPolicy = ""
		if before := r.families[f.Name]; before != nil {
			f.EPPPolicy = before.EPPPolicy
		}
		c := *f
		r.families[f.Name] = &c
	}
	r.Events = append(r.Events, evs...)
	return nil
}

func (r *EPPPolicies) DismissFamilySuggestions(_ context.Context, ids []string, _ time.Time, _ string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, id := range ids {
		r.dismissed[id] = true
	}
	return nil
}

func (r *EPPPolicies) RestoreFamilySuggestions(context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.dismissed = map[string]bool{}
	return nil
}

func (r *EPPPolicies) AssignFamilyPolicy(_ context.Context, family, policy string, events func(string) []entities.DomainEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	f, ok := r.families[family]
	if !ok {
		return fmt.Errorf("%w: %s", entities.ErrRegistrarFamilyNotFound, family)
	}
	if _, ok := r.policies[policy]; policy != "" && !ok && !entities.IsBuiltInEPPPolicy(policy) {
		return fmt.Errorf("%w: %s", entities.ErrEPPPolicyNotFound, policy)
	}
	before := f.EPPPolicy
	f.EPPPolicy = policy
	r.Events = append(r.Events, events(before)...)
	return nil
}

func (r *EPPPolicies) DeleteFamily(_ context.Context, name string, events func(*entities.RegistrarFamily) ([]entities.DomainEvent, error)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	before, ok := r.families[name]
	if !ok {
		return fmt.Errorf("%w: %s", entities.ErrRegistrarFamilyNotFound, name)
	}
	evs, err := events(before)
	if err != nil {
		return err // nothing deleted, as in the transaction
	}
	delete(r.families, name)
	r.Events = append(r.Events, evs...)
	return nil
}

func (r *EPPPolicies) FamilyDomainCounts(ctx context.Context, _ entities.RegistrarFamilyReportFilter) ([]*entities.RegistrarFamily, []entities.RegistrarFamilyDomainCount, error) {
	families, err := r.ListFamilies(ctx)
	if err != nil {
		return nil, nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return families, slices.Clone(r.DomainCounts), nil
}
