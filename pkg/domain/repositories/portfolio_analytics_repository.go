package repositories

import (
	"context"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// PortfolioAnalyticsRepository counts registrations, deletions and domains
// under management. It reads; it never writes.
//
// Both methods confine themselves to the TLDs of the scope: an operator scope
// sees its own TLDs, the platform scope sees every TLD.
type PortfolioAnalyticsRepository interface {
	// PortfolioMovements returns one row per TLD and registrar that had a
	// registration or a deletion in the window, or a domain under management
	// at its end. NetAdds is left for the caller to derive.
	PortfolioMovements(ctx context.Context, scope entities.RegistryScope, q queries.PortfolioAnalyticsQuery) ([]entities.RegistrarMovement, error)

	// PortfolioSeries returns registrations and deletions per bucket, for the
	// buckets in which something happened, ordered by start. NetAdds and
	// DomainsUnderManagement are left for the caller to derive.
	PortfolioSeries(ctx context.Context, scope entities.RegistryScope, q queries.PortfolioAnalyticsQuery) ([]entities.MovementBucket, error)
}
