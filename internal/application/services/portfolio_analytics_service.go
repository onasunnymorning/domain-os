package services

import (
	"context"
	"fmt"
	"sort"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// PortfolioAnalyticsService assembles portfolio analytics from the counts the
// repository returns.
type PortfolioAnalyticsService struct {
	repo repositories.PortfolioAnalyticsRepository
}

// NewPortfolioAnalyticsService returns a new PortfolioAnalyticsService.
func NewPortfolioAnalyticsService(repo repositories.PortfolioAnalyticsRepository) *PortfolioAnalyticsService {
	return &PortfolioAnalyticsService{repo: repo}
}

// PortfolioAnalytics implements interfaces.PortfolioAnalyticsService.
func (s *PortfolioAnalyticsService) PortfolioAnalytics(ctx context.Context, scope entities.RegistryScope, q queries.PortfolioAnalyticsQuery) (*entities.PortfolioAnalytics, error) {
	if err := scope.Validate(); err != nil {
		return nil, fmt.Errorf("PortfolioAnalytics: %w", err)
	}
	if err := q.Validate(); err != nil {
		return nil, fmt.Errorf("PortfolioAnalytics: %w", err)
	}

	rows, err := s.repo.PortfolioMovements(ctx, scope, q)
	if err != nil {
		return nil, fmt.Errorf("PortfolioAnalytics: movements: %w", err)
	}
	events, err := s.repo.PortfolioSeries(ctx, scope, q)
	if err != nil {
		return nil, fmt.Errorf("PortfolioAnalytics: series: %w", err)
	}

	out := &entities.PortfolioAnalytics{
		From:       q.From,
		To:         q.To,
		Bucket:     q.Bucket,
		TLD:        q.TLD,
		TLDs:       []entities.TLDMovement{},
		Registrars: make([]entities.RegistrarMovement, 0, len(rows)),
	}

	perTLD := map[string]*entities.TLDMovement{}
	active := map[string]struct{}{}
	for _, row := range rows {
		row.NetAdds = row.Registrations - row.Deletions
		out.Registrars = append(out.Registrars, row)

		t, ok := perTLD[row.TLD]
		if !ok {
			t = &entities.TLDMovement{TLD: row.TLD}
			perTLD[row.TLD] = t
		}
		t.Registrations += row.Registrations
		t.Deletions += row.Deletions
		t.DomainsUnderManagement += row.DomainsUnderManagement
		if row.DomainsUnderManagement > 0 {
			t.ActiveRegistrars++
			active[row.RegistrarClID] = struct{}{}
		}
	}

	for _, t := range perTLD {
		t.NetAdds = t.Registrations - t.Deletions
		out.TLDs = append(out.TLDs, *t)
		out.Totals.Registrations += t.Registrations
		out.Totals.Deletions += t.Deletions
		out.Totals.DomainsUnderManagement += t.DomainsUnderManagement
	}
	out.Totals.NetAdds = out.Totals.Registrations - out.Totals.Deletions
	out.ActiveRegistrars = len(active)

	sort.Slice(out.TLDs, func(i, j int) bool { return out.TLDs[i].TLD < out.TLDs[j].TLD })
	sort.Slice(out.Registrars, func(i, j int) bool {
		if out.Registrars[i].TLD != out.Registrars[j].TLD {
			return out.Registrars[i].TLD < out.Registrars[j].TLD
		}
		return out.Registrars[i].RegistrarClID < out.Registrars[j].RegistrarClID
	})

	out.Series = series(q, events, out.Totals)
	return out, nil
}

// series lays the buckets in which something happened over every bucket of the
// window, so a quiet day is a point at zero and not a gap, and walks the
// domains under management forward from where the window opened.
func series(q queries.PortfolioAnalyticsQuery, events []entities.MovementBucket, totals entities.Movement) []entities.MovementBucket {
	byStart := make(map[int64]entities.MovementBucket, len(events))
	for _, e := range events {
		byStart[e.Start.UTC().Unix()] = e
	}

	// What was under management when the window opened: what is there at its
	// end, less what the window added.
	dum := totals.DomainsUnderManagement - totals.NetAdds

	starts := q.BucketStarts()
	out := make([]entities.MovementBucket, 0, len(starts))
	for _, start := range starts {
		b := entities.MovementBucket{Start: start}
		if e, ok := byStart[start.Unix()]; ok {
			b.Registrations = e.Registrations
			b.Deletions = e.Deletions
		}
		b.NetAdds = b.Registrations - b.Deletions
		dum += b.NetAdds
		b.DomainsUnderManagement = dum
		out = append(out, b)
	}
	return out
}
