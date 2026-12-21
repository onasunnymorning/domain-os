package repositories

import (
	"context"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// ReferenceRepository stores the ecosystem reference data (ADR 0027): one
// header per source and one typed table per source's entries. A source is
// replaced whole.
//
// A Replace decides under the source's lock whether the fetched set
// supersedes the stored one (entities.ReferenceSetStatus.Supersedes). When
// it does not, it records the fetch time and returns
// entities.ErrReferenceStale without writing anything else, so two
// refreshes at once cannot put an older generation back.
type ReferenceRepository interface {
	// ReplaceGTLDContracts stores gtlds.json in place of the one stored.
	ReplaceGTLDContracts(ctx context.Context, set *entities.GTLDContractSet) error
	// GetGTLDContract returns the entry for a TLD by its A-label, nil when
	// the TLD is not listed.
	GetGTLDContract(ctx context.Context, name string) (*entities.GTLDContract, error)
	// ListGTLDOperators returns the operators holding an agreement in
	// force, by name, with their TLDs. It pages by cursor (INV-11): the
	// cursor is the last name of the page before.
	ListGTLDOperators(ctx context.Context, query queries.ListReferenceOperatorsQuery) ([]entities.ReferenceOperator, error)

	// MarkFetched records that a source was fetched at fetchedAt and found
	// unchanged; nothing else changes. A source never stored is left alone.
	MarkFetched(ctx context.Context, source string, fetchedAt time.Time) error
	// SourceStatus returns one source's stored freshness, nil when it was
	// never fetched.
	SourceStatus(ctx context.Context, source string) (*entities.ReferenceSetStatus, error)
	// Status returns the stored freshness of every source that was fetched.
	Status(ctx context.Context) ([]entities.ReferenceSetStatus, error)
}
