package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// PortfolioAnalyticsRepository implements repositories.PortfolioAnalyticsRepository
// on the domains and domain_tombstones tables.
//
// A domain that exists is a row in domains; a domain that was purged is a row
// in domain_tombstones carrying when it was registered and when it was purged.
// Between them the two tables hold every domain there has ever been, which is
// what lets a count be taken as of a moment in the past.
type PortfolioAnalyticsRepository struct {
	db *gorm.DB
}

// NewPortfolioAnalyticsRepository returns a new PortfolioAnalyticsRepository.
func NewPortfolioAnalyticsRepository(db *gorm.DB) *PortfolioAnalyticsRepository {
	return &PortfolioAnalyticsRepository{db: db}
}

// tldCondition returns the SQL that confines a query on column to the TLDs of
// the scope and, when the query names one, to that TLD. It starts with AND or
// is empty. The operator scope is derived through tlds.ry_id (ADR-0006,
// guardrail 1).
func tldCondition(column string, scope entities.RegistryScope, q queries.PortfolioAnalyticsQuery) string {
	cond := ""
	if !scope.IsPlatform() {
		cond += " AND " + column + " IN (SELECT name FROM tlds WHERE ry_id = @operator)"
	}
	if q.TLD != "" {
		cond += " AND " + column + " = @tld"
	}
	return cond
}

func analyticsArgs(scope entities.RegistryScope, q queries.PortfolioAnalyticsQuery) []any {
	return []any{
		sql.Named("from", q.From),
		sql.Named("to", q.To),
		sql.Named("operator", scope.Operator().String()),
		sql.Named("tld", q.TLD),
	}
}

type movementRow struct {
	TLDName       string
	RegistrarClID string
	Registrations int64
	Deletions     int64
	Dum           int64
}

// PortfolioMovements implements repositories.PortfolioAnalyticsRepository.
func (r *PortfolioAnalyticsRepository) PortfolioMovements(ctx context.Context, scope entities.RegistryScope, q queries.PortfolioAnalyticsQuery) ([]entities.RegistrarMovement, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}

	// Live domains: registered in the window if created inside it, and under
	// management at its end if created before it.
	//
	// Purged domains: only those whose life overlaps the window matter
	// (registered before it ends, purged after it starts). Such a domain was
	// registered in the window, deleted in it, still there at its end, or
	// more than one of these.
	query := `
SELECT m.tld_name, m.registrar_cl_id,
       SUM(m.registrations) AS registrations,
       SUM(m.deletions)     AS deletions,
       SUM(m.dum)           AS dum
FROM (
    SELECT d.tld_name,
           d.cl_id AS registrar_cl_id,
           COUNT(*) FILTER (WHERE d.created_at >= @from) AS registrations,
           0 AS deletions,
           COUNT(*) AS dum
    FROM domains d
    WHERE d.created_at < @to` + tldCondition("d.tld_name", scope, q) + `
    GROUP BY d.tld_name, d.cl_id
    UNION ALL
    SELECT t.tld_name,
           COALESCE(t.registrar_cl_id, '') AS registrar_cl_id,
           COUNT(*) FILTER (WHERE t.registered_at >= @from) AS registrations,
           COUNT(*) FILTER (WHERE t.purged_at < @to) AS deletions,
           COUNT(*) FILTER (WHERE t.purged_at >= @to) AS dum
    FROM domain_tombstones t
    WHERE t.registered_at < @to AND t.purged_at >= @from` + tldCondition("t.tld_name", scope, q) + `
    GROUP BY t.tld_name, COALESCE(t.registrar_cl_id, '')
) m
GROUP BY m.tld_name, m.registrar_cl_id
ORDER BY m.tld_name, m.registrar_cl_id`

	var rows []movementRow
	if err := r.db.WithContext(ctx).Raw(query, analyticsArgs(scope, q)...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("portfolio movements: %w", err)
	}

	out := make([]entities.RegistrarMovement, 0, len(rows))
	for _, row := range rows {
		out = append(out, entities.RegistrarMovement{
			TLD:           row.TLDName,
			RegistrarClID: row.RegistrarClID,
			Movement: entities.Movement{
				Registrations:          row.Registrations,
				Deletions:              row.Deletions,
				DomainsUnderManagement: row.Dum,
			},
		})
	}
	return out, nil
}

type seriesRow struct {
	Bucket        time.Time
	Registrations int64
	Deletions     int64
}

// PortfolioSeries implements repositories.PortfolioAnalyticsRepository.
func (r *PortfolioAnalyticsRepository) PortfolioSeries(ctx context.Context, scope entities.RegistryScope, q queries.PortfolioAnalyticsQuery) ([]entities.MovementBucket, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}

	// The unit goes into the SQL text, so it is chosen here from the two known
	// values and never taken from the query as a string.
	unit := "day"
	switch q.Bucket {
	case entities.AnalyticsBucketDay:
	case entities.AnalyticsBucketMonth:
		unit = "month"
	default:
		return nil, entities.ErrInvalidAnalyticsBucket
	}
	bucket := func(column string) string {
		return "date_trunc('" + unit + "', " + column + " AT TIME ZONE 'UTC')"
	}

	query := `
SELECT s.bucket, SUM(s.registrations) AS registrations, SUM(s.deletions) AS deletions
FROM (
    SELECT ` + bucket("d.created_at") + ` AS bucket, COUNT(*) AS registrations, 0 AS deletions
    FROM domains d
    WHERE d.created_at >= @from AND d.created_at < @to` + tldCondition("d.tld_name", scope, q) + `
    GROUP BY 1
    UNION ALL
    SELECT ` + bucket("t.registered_at") + ` AS bucket, COUNT(*) AS registrations, 0 AS deletions
    FROM domain_tombstones t
    WHERE t.registered_at >= @from AND t.registered_at < @to` + tldCondition("t.tld_name", scope, q) + `
    GROUP BY 1
    UNION ALL
    SELECT ` + bucket("t.purged_at") + ` AS bucket, 0 AS registrations, COUNT(*) AS deletions
    FROM domain_tombstones t
    WHERE t.purged_at >= @from AND t.purged_at < @to` + tldCondition("t.tld_name", scope, q) + `
    GROUP BY 1
) s
GROUP BY s.bucket
ORDER BY s.bucket`

	var rows []seriesRow
	if err := r.db.WithContext(ctx).Raw(query, analyticsArgs(scope, q)...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("portfolio series: %w", err)
	}

	out := make([]entities.MovementBucket, 0, len(rows))
	for _, row := range rows {
		// date_trunc over AT TIME ZONE 'UTC' yields a timestamp without a
		// zone; its wall clock is UTC whatever location the driver attaches.
		b := row.Bucket
		start := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
		out = append(out, entities.MovementBucket{
			Start:    start,
			Movement: entities.Movement{Registrations: row.Registrations, Deletions: row.Deletions},
		})
	}
	return out, nil
}
