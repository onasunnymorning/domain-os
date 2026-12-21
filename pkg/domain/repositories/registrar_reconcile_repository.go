package repositories

import (
	"context"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// RegistrarReconcileRepository is what the reconcile job reads and writes
// (ADR 0028, decisions 7 and 8). Its writes run in the transaction the
// context carries (Transactor), so a status, the case it opens and the
// event recording them commit together.
type RegistrarReconcileRepository interface {
	// ListDirectoryLinked returns the registrars that have an IANA ID, by
	// ClID. Only the ClID, name, IANA ID and the two statuses are filled.
	ListDirectoryLinked(ctx context.Context) ([]*entities.RegistrarListItem, error)
	// SetIANAStatus writes what the directory says about the registrar's
	// accreditation and nothing else of the registrar. An unknown
	// registrar is entities.ErrRegistrarNotFound.
	SetIANAStatus(ctx context.Context, clid string, status entities.IANARegistrarStatus) error
	// SponsoredGTLDDomains counts the registrar's domains in each generic
	// TLD, by TLD, leaving out TLDs where it has none.
	SponsoredGTLDDomains(ctx context.Context, clid string) ([]entities.TerminationCaseTLDCount, error)
	// OpenTerminationCase stores the case unless the registrar already has
	// an open one. It returns the registrar's open case and whether this
	// call opened it.
	OpenTerminationCase(ctx context.Context, c *entities.RegistrarTerminationCase) (*entities.RegistrarTerminationCase, bool, error)
	// ListTerminationCases returns the cases, newest first; openOnly
	// leaves out the closed ones.
	ListTerminationCases(ctx context.Context, openOnly bool) ([]*entities.RegistrarTerminationCase, error)
	// GetTerminationCase returns the case with this ID; none is
	// entities.ErrTerminationCaseNotFound.
	GetTerminationCase(ctx context.Context, id int64) (*entities.RegistrarTerminationCase, error)
	// SaveTerminationDestinations writes the case's destinations, and
	// when and by whom they were set, and nothing else of it. A case that
	// was closed meanwhile is entities.ErrTerminationCaseClosed; one that
	// is gone, entities.ErrTerminationCaseNotFound.
	SaveTerminationDestinations(ctx context.Context, c *entities.RegistrarTerminationCase) error
}
