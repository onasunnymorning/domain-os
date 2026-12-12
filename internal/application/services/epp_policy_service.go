package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/onasunnymorning/domain-os/internal/appcontext"
	"github.com/onasunnymorning/domain-os/internal/application/commands"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// EPPPolicyService manages EPP policies and their assignment to registrars
// and registrar families (entities.EPPPolicy, ADR 0019), and gives EPP nodes
// the set they enforce. Every change is one repository transaction with its
// outbox event, which records the actor and the object before and after,
// read in the same transaction as the change (the repository serialises
// changes), so they are exact under concurrent changes.
type EPPPolicyService struct {
	repo       repositories.EPPPolicyRepository
	families   repositories.RegistrarFamilyRepository
	registrars repositories.RegistrarRepository
	outcomes   repositories.EPPCreateOutcomeRepository
	now        func() time.Time
}

// NewEPPPolicyService returns the service. families is read for the set
// and for a family's assignment; registrars checks that an assigned
// registrar exists; outcomes holds the registrars' daily create counts.
func NewEPPPolicyService(repo repositories.EPPPolicyRepository, families repositories.RegistrarFamilyRepository, registrars repositories.RegistrarRepository, outcomes repositories.EPPCreateOutcomeRepository) *EPPPolicyService {
	return &EPPPolicyService{repo: repo, families: families, registrars: registrars, outcomes: outcomes, now: time.Now}
}

// MaxCreateOutcomeDays is the longest span of days CreateOutcomes returns.
const MaxCreateOutcomeDays = 366

// CreateOutcomes returns a registrar's daily counts of domain creates that
// created a domain and that failed because the name is registered, from
// from to to (UTC days, inclusive). to before from, or a span over
// MaxCreateOutcomeDays, is entities.ErrInvalidCreateOutcomeRange.
func (s *EPPPolicyService) CreateOutcomes(ctx context.Context, clid string, from, to time.Time) ([]entities.EPPCreateOutcomes, error) {
	if to.Before(from) || to.Sub(from) > MaxCreateOutcomeDays*24*time.Hour {
		return nil, fmt.Errorf("%w: from must be on or before to, at most %d days apart", entities.ErrInvalidCreateOutcomeRange, MaxCreateOutcomeDays)
	}
	if _, err := s.registrars.GetByClID(ctx, clid, false); err != nil {
		return nil, err
	}
	out, err := s.outcomes.ListCreateOutcomes(ctx, entities.ClIDType(clid), from, to)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []entities.EPPCreateOutcomes{}
	}
	return out, nil
}

// PolicySet returns every policy, assignment and family, for an EPP node.
func (s *EPPPolicyService) PolicySet(ctx context.Context) (*entities.EPPPolicySet, error) {
	policies, err := s.repo.ListPolicies(ctx)
	if err != nil {
		return nil, fmt.Errorf("list EPP policies: %w", err)
	}
	assignments, err := s.repo.ListAssignments(ctx)
	if err != nil {
		return nil, fmt.Errorf("list EPP policy assignments: %w", err)
	}
	families, err := s.families.ListFamilies(ctx)
	if err != nil {
		return nil, fmt.Errorf("list registrar families: %w", err)
	}
	return entities.NewEPPPolicySet(policies, assignments, families, s.now().UTC()), nil
}

// ListPolicies returns every policy, the built-in ones included.
func (s *EPPPolicyService) ListPolicies(ctx context.Context) ([]*entities.EPPPolicy, error) {
	set, err := s.PolicySet(ctx)
	if err != nil {
		return nil, err
	}
	return set.Policies(), nil
}

// GetPolicy returns a policy. A built-in policy not yet stored is returned
// with its starting limits.
func (s *EPPPolicyService) GetPolicy(ctx context.Context, name string) (*entities.EPPPolicy, error) {
	p, err := s.repo.GetPolicy(ctx, name)
	if errors.Is(err, entities.ErrEPPPolicyNotFound) {
		for _, b := range entities.BuiltInEPPPolicies() {
			if b.Name == name {
				return b, nil
			}
		}
	}
	return p, err
}

// SavePolicy creates or replaces the named policy.
func (s *EPPPolicyService) SavePolicy(ctx context.Context, name string, cmd commands.SaveEPPPolicyCommand) (*entities.EPPPolicy, error) {
	p, err := entities.NewEPPPolicy(name, cmd.Description, cmd.Limits)
	if err != nil {
		return nil, err
	}
	// A built-in exists whether or not it is stored yet: a create never takes its name.
	if cmd.CreateOnly && entities.IsBuiltInEPPPolicy(name) {
		return nil, fmt.Errorf("%w: %s is built in", entities.ErrEPPPolicyExists, name)
	}
	p.UpdatedAt, p.UpdatedBy = saveTime(s.now()), actorOf(ctx)
	err = s.repo.SavePolicy(ctx, p, func(before *entities.EPPPolicy) ([]entities.DomainEvent, error) {
		if cmd.CreateOnly && before != nil {
			return nil, fmt.Errorf("%w: %s", entities.ErrEPPPolicyExists, name)
		}
		// The version a reader was given: the stored row, or, for a built-in
		// not stored yet, what GetPolicy returns (starting limits, zero
		// UpdatedAt). A first save of such a built-in therefore passes with
		// the zero time, and a second one, finding a row, is refused.
		storedAt := time.Time{}
		if before != nil {
			storedAt = before.UpdatedAt
		} else if !entities.IsBuiltInEPPPolicy(name) && cmd.ExpectedUpdatedAt != nil {
			return nil, fmt.Errorf("%w: %s", entities.ErrEPPPolicyChanged, name)
		}
		if cmd.ExpectedUpdatedAt != nil && !storedAt.Equal(*cmd.ExpectedUpdatedAt) {
			return nil, fmt.Errorf("%w: %s", entities.ErrEPPPolicyChanged, name)
		}
		return []entities.DomainEvent{s.event(ctx, entities.EventEPPPolicySaved, name, fmt.Sprintf("EPP policy %s saved", name), p, before, p)}, nil
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// saveTime is the UpdatedAt a save stamps: UTC at microsecond precision,
// which is what PostgreSQL keeps. The value returned by the save is then
// the value read back, so a client can send it in If-Match without a false
// precondition failure from truncation.
func saveTime(t time.Time) time.Time {
	return t.UTC().Truncate(time.Microsecond)
}

// DeletePolicy deletes a custom policy that nothing is assigned. The
// built-in policies cannot be deleted.
func (s *EPPPolicyService) DeletePolicy(ctx context.Context, name string) error {
	if entities.IsBuiltInEPPPolicy(name) {
		return fmt.Errorf("%w: %s", entities.ErrEPPPolicyBuiltIn, name)
	}
	return s.repo.DeletePolicy(ctx, name, func(before *entities.EPPPolicy) []entities.DomainEvent {
		return []entities.DomainEvent{s.event(ctx, entities.EventEPPPolicyDeleted, name, fmt.Sprintf("EPP policy %s deleted", name), before, before, nil)}
	})
}

// RegistrarPolicy is what applies to the registrar: its policy, and its
// family with the family's policy, if it has one.
func (s *EPPPolicyService) RegistrarPolicy(ctx context.Context, clid string) (*entities.EPPRegistrarPolicy, error) {
	if _, err := s.registrars.GetByClID(ctx, clid, false); err != nil {
		return nil, err
	}
	set, err := s.PolicySet(ctx)
	if err != nil {
		return nil, err
	}
	rp := set.ForRegistrar(entities.ClIDType(clid))
	return &rp, nil
}

// AssignPolicy assigns the registrar a policy, which must exist. "default"
// or none removes the assignment.
func (s *EPPPolicyService) AssignPolicy(ctx context.Context, clid string, cmd commands.AssignEPPPolicyCommand) (*entities.EPPRegistrarPolicy, error) {
	if _, err := s.registrars.GetByClID(ctx, clid, false); err != nil {
		return nil, err
	}
	policy := cmd.Policy
	if policy == entities.EPPPolicyDefault {
		policy = ""
	}
	if policy != "" {
		if _, err := s.GetPolicy(ctx, policy); err != nil {
			return nil, err
		}
	}
	after := entities.EPPPolicyAssignment{ClID: entities.ClIDType(clid), Policy: policy}
	err := s.repo.AssignPolicy(ctx, entities.ClIDType(clid), policy, func(prev string) []entities.DomainEvent {
		before := entities.EPPPolicyAssignment{ClID: entities.ClIDType(clid), Policy: prev}
		return []entities.DomainEvent{s.event(ctx, entities.EventEPPPolicyAssigned, clid,
			fmt.Sprintf("EPP policy %s assigned to %s", nameOrDefault(policy), clid), after, before, after)}
	})
	if err != nil {
		return nil, err
	}
	return s.RegistrarPolicy(ctx, clid)
}

// AssignFamilyPolicy assigns the family a policy, which must exist. None
// removes it: the family then only groups, and its members are not limited
// together. Unlike a registrar's, a family's "default" is an assignment:
// the default policy's family limits apply.
func (s *EPPPolicyService) AssignFamilyPolicy(ctx context.Context, family string, cmd commands.AssignFamilyEPPPolicyCommand) (*entities.RegistrarFamily, error) {
	policy := cmd.Policy
	if policy != "" {
		if _, err := s.GetPolicy(ctx, policy); err != nil {
			return nil, err
		}
	}
	after := entities.EPPFamilyPolicyAssignment{Family: family, Policy: policy}
	err := s.repo.AssignFamilyPolicy(ctx, family, policy, func(prev string) []entities.DomainEvent {
		before := entities.EPPFamilyPolicyAssignment{Family: family, Policy: prev}
		msg := fmt.Sprintf("EPP policy %s assigned to registrar family %s", policy, family)
		if policy == "" {
			msg = fmt.Sprintf("EPP policy removed from registrar family %s", family)
		}
		return []entities.DomainEvent{s.event(ctx, entities.EventEPPFamilyPolicyAssigned, family, msg, after, before, after)}
	})
	if err != nil {
		return nil, err
	}
	return s.families.GetFamily(ctx, family)
}

func (s *EPPPolicyService) event(ctx context.Context, eventType, subject, msg string, data, before, after interface{}) entities.DomainEvent {
	return changeEvent(ctx, eventType, subject, msg, data, before, after)
}

// changeEvent is the outbox event of an administrative change: the object
// after it as data, the actor, and the object before and after.
func changeEvent(ctx context.Context, eventType, subject, msg string, data, before, after interface{}) entities.DomainEvent {
	e := entities.NewDomainEvent(eppEventSource, eventType, subject, msg, data)
	if v, ok := appcontext.TraceID(ctx); ok {
		e.TraceID = v
	}
	if v, ok := appcontext.CorrelationID(ctx); ok {
		e.CorrelationID = v
	}
	e.Actor = actorOf(ctx)
	e.BeforeState, e.AfterState = before, after
	return e
}

func nameOrDefault(policy string) string {
	if policy == "" {
		return entities.EPPPolicyDefault
	}
	return policy
}
