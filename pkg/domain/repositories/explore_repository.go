package repositories

import (
	"context"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// ExploreRepository holds the reads Explore's public service needs that no
// other port has (ADR 0029, "The public read service"). It only reads, and
// only reference tables: the 2026 round applications, ICANN's gTLD list,
// the registrar directory, the published registry reports and the peer
// links. Every list is bounded by the caller's limit; none returns a whole
// table.
//
// The searches match a text against names: where the name starts with it
// first, then where it holds it, each by name. The text is what a visitor
// typed, so an implementation keeps it out of its logs.
type ExploreRepository interface {
	// GetApplication returns the stored application with exactly this ID,
	// whatever its status; nil when the stored set does not have it.
	GetApplication(ctx context.Context, applicationID string) (*entities.GTLDApplication, error)
	// ListApplicationsByIDs returns the stored applications with these IDs,
	// by ID. An ID that is not stored is absent.
	ListApplicationsByIDs(ctx context.Context, applicationIDs []string) ([]entities.GTLDApplication, error)
	// SearchApplications matches the applied-for string, as A-label or
	// U-label, of the applications a search finds
	// (entities.GTLDApplication.ExploreSearchable).
	SearchApplications(ctx context.Context, text string, limit int) ([]entities.GTLDApplication, error)
	// SearchApplicants matches the applicant names of those applications,
	// each name once.
	SearchApplicants(ctx context.Context, text string, limit int) ([]string, error)
	// SearchContracts matches the A-label or U-label of the gTLDs in
	// ICANN's list.
	SearchContracts(ctx context.Context, text string, limit int) ([]entities.GTLDContract, error)
	// SearchOperators matches the registry operator names in ICANN's list,
	// each name once.
	SearchOperators(ctx context.Context, text string, limit int) ([]string, error)
	// SearchRegistrars matches the names in the registrar directory.
	SearchRegistrars(ctx context.Context, text string, limit int) ([]*entities.IANARegistrar, error)

	// OrganisationNames returns every applicant name of an application a
	// search finds and every registry operator name, each once. It is how
	// a slug is resolved (entities.ExploreOrganisationSlug); the names are
	// never returned to a visitor as a list.
	OrganisationNames(ctx context.Context) (applicants, operators []string, err error)
	// ListApplicationsByApplicant returns the applications a search finds
	// whose applicant is written exactly so, by string and ID.
	ListApplicationsByApplicant(ctx context.Context, applicant string, limit int) ([]entities.GTLDApplication, error)
	// ListContractsByOperator returns the gTLDs whose registry operator is
	// written exactly so, by name.
	ListContractsByOperator(ctx context.Context, operator string, limit int) ([]entities.GTLDContract, error)

	// ListRegistrarsByIDs returns the directory's entries for these IANA
	// IDs, by ID. An ID the directory does not have is absent.
	ListRegistrarsByIDs(ctx context.Context, ianaIDs []int) ([]*entities.IANARegistrar, error)
	// ListRegistrarTLDs returns, for each TLD whose latest published
	// transactions report gives the registrar at least one domain, that
	// report's row: most domains first, then by TLD. Each TLD's own latest
	// month is used, so the rows may be of different months and are never
	// to be added up.
	ListRegistrarTLDs(ctx context.Context, ianaID int, limit int) ([]entities.ExploreRegistrarTLD, error)
	// ListApprovedPeerLinksByPeers returns the approved peer links whose
	// peer is one of the given TLDs, by subject and peer.
	ListApprovedPeerLinksByPeers(ctx context.Context, peers []string, limit int) ([]entities.PeerLink, error)
}
