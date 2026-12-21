package interfaces

import (
	"context"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// ReferenceFetcher downloads the ecosystem reference sources (ADR 0027).
// *reference.Sources satisfies it; tests use a fake.
type ReferenceFetcher interface {
	// Enabled reports whether the installation fetches this source.
	Enabled(source string) bool
	// FetchGTLDContracts downloads ICANN's gtlds.json. stored is what the
	// installation holds of it, nil when nothing; a publisher with nothing
	// newer answers entities.ErrReferenceNotModified.
	FetchGTLDContracts(ctx context.Context, stored *entities.ReferenceSetStatus) (*entities.GTLDContractSet, error)
}

// ReferenceService keeps the reference data fresh and answers from it. The
// refresh workflow and the admin API both go through it. What it returns
// suggests and never decides (ADR 0027 decision 2).
type ReferenceService interface {
	// Status reports every known source: whether it is enabled and what is
	// stored of it.
	Status(ctx context.Context) ([]entities.ReferenceSourceStatus, error)
	// Refresh fetches every enabled source and stores each one its
	// publisher has regenerated since it was last stored. One source
	// failing does not stop the others; the result says what each did, and
	// the error joins the failures.
	Refresh(ctx context.Context) (*queries.ReferenceRefreshResult, error)
	// LookupTLD returns what the sources say about a TLD, given as an
	// A-label or in Unicode. A TLD no source lists is not an error: its
	// facts are nil. entities.ErrReferenceEntryInvalid when name is not a
	// top-level domain.
	LookupTLD(ctx context.Context, name string) (*entities.TLDReference, error)
	// SearchOperators returns one page of the operators the sources know,
	// by name, with one item past the page size when there is a next page.
	SearchOperators(ctx context.Context, query queries.ListReferenceOperatorsQuery) ([]entities.ReferenceOperator, error)
}
