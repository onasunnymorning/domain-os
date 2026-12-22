package repositories

import (
	"context"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// History of two reference sources that are replaced whole (ADR 0029).
// Both are written by ReferenceRepository, in the transaction that
// replaces the list; these ports only read.

// GTLDApplicationHistoryRepository reads what the uploads of the 2026 round
// applications observed over time.
type GTLDApplicationHistoryRepository interface {
	// ListGTLDApplicationObservations returns every state one application
	// was observed in, oldest first, each with the first and the last
	// upload that showed it. The last one is the application's present
	// state only if its LastObservedAt is the stored set's upload time
	// (ReferenceRepository.SourceStatus): an application a later upload no
	// longer lists keeps its observations. Empty for an ID no upload
	// listed.
	ListGTLDApplicationObservations(ctx context.Context, applicationID string) ([]entities.GTLDApplicationObservation, error)
}

// IANARegistrarNameRepository reads the names and statuses IANA's registrar
// list had over time.
type IANARegistrarNameRepository interface {
	// ListNames returns every name and status the list had for the given
	// IANA IDs, by ID and then oldest first. An ID the list never had has
	// none. entities.IANARegistrarNameAt picks the one for a time.
	ListNames(ctx context.Context, gurIDs []int) ([]entities.IANARegistrarName, error)
}
