package repositories

import (
	"context"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// RegistrarFamilyRepository stores registrar families
// (entities.RegistrarFamily, ADR 0025). Changes are serialised with each
// other and with EPP policy changes (EPPPolicyRepository), and write their
// outbox events in the same transaction; the events functions are given the
// stored family before the change, nil if there was none.
type RegistrarFamilyRepository interface {
	// ListFamilies returns every family with its members, by name.
	ListFamilies(ctx context.Context) ([]*entities.RegistrarFamily, error)
	// GetFamily returns a family, or entities.ErrRegistrarFamilyNotFound.
	GetFamily(ctx context.Context, name string) (*entities.RegistrarFamily, error)
	// GetFamilyOf returns the family clid is a member of, nil if it is in
	// none.
	GetFamilyOf(ctx context.Context, clid entities.ClIDType) (*entities.RegistrarFamily, error)
	// SaveFamily creates or replaces f, its members included. A member of
	// another family is entities.ErrRegistrarInFamily. A registrar's
	// deletion removes it from its family. The family's EPP policy is not
	// the save's to change: the stored one is kept, and set on f before
	// events is called, so f is the family as stored.
	// events is called inside the transaction with the family being
	// replaced (nil when f is new) and returns the change's events; an
	// error from it saves nothing, so a caller can refuse to replace what
	// it finds.
	SaveFamily(ctx context.Context, f *entities.RegistrarFamily, events func(before *entities.RegistrarFamily) ([]entities.DomainEvent, error)) error
	// DeleteFamily deletes a family; its members belong to none. events is
	// as for SaveFamily: an error from it deletes nothing.
	DeleteFamily(ctx context.Context, name string, events func(before *entities.RegistrarFamily) ([]entities.DomainEvent, error)) error
}
