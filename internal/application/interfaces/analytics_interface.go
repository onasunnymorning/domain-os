package interfaces

import (
	"context"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// PortfolioAnalyticsService answers questions about how a portfolio of TLDs
// moved over a period.
type PortfolioAnalyticsService interface {
	// PortfolioAnalytics returns registrations, deletions, net adds and
	// domains under management for the TLDs in scope: in total, per TLD, per
	// registrar in each TLD, and as a series with one point per bucket.
	PortfolioAnalytics(ctx context.Context, scope entities.RegistryScope, q queries.PortfolioAnalyticsQuery) (*entities.PortfolioAnalytics, error)
}
