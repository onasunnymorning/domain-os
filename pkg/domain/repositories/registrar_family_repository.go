package repositories

import (
	"context"
	"time"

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
	// A member that was a catalogue member stays one; one added is not,
	// whatever f.CatalogueMembers says: it is set to what is stored.
	// events is called inside the transaction with the family being
	// replaced (nil when f is new) and returns the change's events; an
	// error from it saves nothing, so a caller can refuse to replace what
	// it finds.
	SaveFamily(ctx context.Context, f *entities.RegistrarFamily, events func(before *entities.RegistrarFamily) ([]entities.DomainEvent, error)) error
	// DeleteFamily deletes a family; its members belong to none. events is
	// as for SaveFamily: an error from it deletes nothing.
	DeleteFamily(ctx context.Context, name string, events func(before *entities.RegistrarFamily) ([]entities.DomainEvent, error)) error

	// FamilySuggestionState reads what catalogue suggestions are computed
	// from: every family, the registrars that have one of ianaIDs or are a
	// family's catalogue member, and the dismissed suggestion IDs.
	FamilySuggestionState(ctx context.Context, ianaIDs []int) (*entities.RegistrarFamilySuggestionState, error)
	// ChangeFamilies stores several families in one transaction. plan is
	// called inside it with the state as FamilySuggestionState reads it,
	// and returns the families to store, each whole (members and catalogue
	// members), and the change's events; an error from it stores nothing.
	// As in SaveFamily, a family's EPP policy is the stored one. A member
	// that is in a family plan did not return is
	// entities.ErrRegistrarInFamily.
	ChangeFamilies(ctx context.Context, ianaIDs []int, plan func(st *entities.RegistrarFamilySuggestionState) ([]*entities.RegistrarFamily, []entities.DomainEvent, error)) error
	// DismissFamilySuggestions records the suggestion IDs as dismissed;
	// one already dismissed stays as it was.
	DismissFamilySuggestions(ctx context.Context, ids []string, at time.Time, by string) error
	// RestoreFamilySuggestions forgets every dismissal.
	RestoreFamilySuggestions(ctx context.Context) error

	// FamilyDomainCounts counts the domains filter keeps by the family of
	// their sponsoring registrar; the entry with no family is the domains
	// of the registrars in none. A family with no such domain has no entry.
	// The families are returned with the counts, both as of one moment, so
	// a registrar that changes family meanwhile is counted, and listed, in
	// one of them.
	FamilyDomainCounts(ctx context.Context, filter entities.RegistrarFamilyReportFilter) ([]*entities.RegistrarFamily, []entities.RegistrarFamilyDomainCount, error)
}
