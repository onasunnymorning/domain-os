package queries

import (
	"fmt"
	"strings"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// PortfolioAnalyticsQuery asks for the movement of a portfolio over the window
// [From, To): From is included, To is not.
type PortfolioAnalyticsQuery struct {
	// TLD narrows the answer to one TLD. Empty means every TLD in scope.
	TLD string
	// From and To bound the window, in UTC.
	From time.Time
	To   time.Time
	// Bucket is the width of one point in the series.
	Bucket entities.AnalyticsBucket
}

// NewPortfolioAnalyticsQuery builds a validated query. The TLD is lower-cased
// and stripped of a leading dot; the times are converted to UTC.
func NewPortfolioAnalyticsQuery(tld string, from, to time.Time, bucket entities.AnalyticsBucket) (PortfolioAnalyticsQuery, error) {
	q := PortfolioAnalyticsQuery{
		TLD:    strings.TrimPrefix(strings.ToLower(strings.TrimSpace(tld)), "."),
		From:   from.UTC(),
		To:     to.UTC(),
		Bucket: bucket,
	}
	if err := q.Validate(); err != nil {
		return PortfolioAnalyticsQuery{}, err
	}
	return q, nil
}

// Validate checks the window and the bucket.
func (q PortfolioAnalyticsQuery) Validate() error {
	if q.From.IsZero() || q.To.IsZero() {
		return fmt.Errorf("%w: from and to are both required", entities.ErrInvalidAnalyticsWindow)
	}
	if !q.To.After(q.From) {
		return fmt.Errorf("%w: to must be after from", entities.ErrInvalidAnalyticsWindow)
	}
	if q.To.Sub(q.From) > entities.MaxAnalyticsWindowDays*24*time.Hour {
		return fmt.Errorf("%w: at most %d days", entities.ErrAnalyticsWindowTooLong, entities.MaxAnalyticsWindowDays)
	}
	if err := q.Bucket.Validate(); err != nil {
		return fmt.Errorf("%w: use %q or %q", err, entities.AnalyticsBucketDay, entities.AnalyticsBucketMonth)
	}
	return nil
}

// BucketStart returns the start of the bucket that t falls in.
func (q PortfolioAnalyticsQuery) BucketStart(t time.Time) time.Time {
	t = t.UTC()
	if q.Bucket == entities.AnalyticsBucketMonth {
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// NextBucket returns the start of the bucket after the one starting at start.
func (q PortfolioAnalyticsQuery) NextBucket(start time.Time) time.Time {
	if q.Bucket == entities.AnalyticsBucketMonth {
		return start.AddDate(0, 1, 0)
	}
	return start.AddDate(0, 0, 1)
}

// BucketStarts lists the start of every bucket the window touches, in order.
// The first and the last bucket may reach outside the window; only what
// happened inside the window is counted in them.
func (q PortfolioAnalyticsQuery) BucketStarts() []time.Time {
	var starts []time.Time
	for s := q.BucketStart(q.From); s.Before(q.To); s = q.NextBucket(s) {
		starts = append(starts, s)
	}
	return starts
}
