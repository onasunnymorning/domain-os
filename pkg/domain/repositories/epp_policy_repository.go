package repositories

import (
	"context"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// EPPPolicyRepository stores EPP policies and their assignment to
// registrars and to registrar families (entities.EPPPolicy). Every change
// is serialised with every other, and with changes to the families
// (RegistrarFamilyRepository): it reads what it replaces and writes its
// outbox events,
// built from that, in the same transaction, so each event's before and
// after are exact even under concurrent changes. The events functions are
// given the stored object before the change, nil (or "") if there was none.
type EPPPolicyRepository interface {
	// ListPolicies returns every stored policy, by name.
	ListPolicies(ctx context.Context) ([]*entities.EPPPolicy, error)
	// GetPolicy returns a policy, or entities.ErrEPPPolicyNotFound.
	GetPolicy(ctx context.Context, name string) (*entities.EPPPolicy, error)
	// SavePolicy creates or replaces p. events is called inside the
	// transaction with the policy being replaced (nil when p is new) and
	// returns the change's events; an error from it saves nothing, so a
	// caller can refuse to replace what it finds.
	SavePolicy(ctx context.Context, p *entities.EPPPolicy, events func(before *entities.EPPPolicy) ([]entities.DomainEvent, error)) error
	// DeletePolicy deletes a policy no registrar or family is assigned
	// (entities.ErrEPPPolicyInUse otherwise; entities.ErrEPPPolicyNotFound
	// if there is none).
	DeletePolicy(ctx context.Context, name string, events func(before *entities.EPPPolicy) []entities.DomainEvent) error

	// ListAssignments returns every registrar's assigned policy.
	ListAssignments(ctx context.Context) (map[entities.ClIDType]string, error)
	// AssignPolicy assigns policy, which must exist, to clid, which must be
	// a registrar; an empty policy removes the assignment, so the registrar
	// has "default". A registrar's deletion deletes its assignment.
	AssignPolicy(ctx context.Context, clid entities.ClIDType, policy string, events func(before string) []entities.DomainEvent) error

	// AssignFamilyPolicy assigns policy, which must exist, to the family
	// (entities.ErrRegistrarFamilyNotFound if there is none); an empty
	// policy removes it, so the family only groups. events is given the
	// policy assigned before, "" for none.
	AssignFamilyPolicy(ctx context.Context, family, policy string, events func(before string) []entities.DomainEvent) error
}
