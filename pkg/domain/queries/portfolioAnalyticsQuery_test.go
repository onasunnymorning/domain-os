package queries

import (
	"testing"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/stretchr/testify/require"
)

func TestNewPortfolioAnalyticsQuery(t *testing.T) {
	march := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		tld     string
		from    time.Time
		to      time.Time
		bucket  entities.AnalyticsBucket
		wantErr error
	}{
		{name: "a month by day", from: march, to: march.AddDate(0, 1, 0), bucket: entities.AnalyticsBucketDay},
		{name: "exactly the longest window", from: march, to: march.AddDate(0, 0, entities.MaxAnalyticsWindowDays), bucket: entities.AnalyticsBucketMonth},
		{name: "one second past the longest window", from: march, to: march.AddDate(0, 0, entities.MaxAnalyticsWindowDays).Add(time.Second), bucket: entities.AnalyticsBucketDay, wantErr: entities.ErrAnalyticsWindowTooLong},
		{name: "no start", to: march, bucket: entities.AnalyticsBucketDay, wantErr: entities.ErrInvalidAnalyticsWindow},
		{name: "no end", from: march, bucket: entities.AnalyticsBucketDay, wantErr: entities.ErrInvalidAnalyticsWindow},
		{name: "ends where it starts", from: march, to: march, bucket: entities.AnalyticsBucketDay, wantErr: entities.ErrInvalidAnalyticsWindow},
		{name: "ends before it starts", from: march, to: march.Add(-time.Hour), bucket: entities.AnalyticsBucketDay, wantErr: entities.ErrInvalidAnalyticsWindow},
		{name: "unknown bucket", from: march, to: march.AddDate(0, 1, 0), bucket: "week", wantErr: entities.ErrInvalidAnalyticsBucket},
		{name: "no bucket", from: march, to: march.AddDate(0, 1, 0), wantErr: entities.ErrInvalidAnalyticsBucket},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewPortfolioAnalyticsQuery(tt.tld, tt.from, tt.to, tt.bucket)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestNewPortfolioAnalyticsQueryNormalizes(t *testing.T) {
	cet := time.FixedZone("CET", 3600)
	from := time.Date(2026, 3, 1, 0, 30, 0, 0, cet) // 23:30 UTC the day before

	q, err := NewPortfolioAnalyticsQuery("  .Example ", from, from.AddDate(0, 0, 7), entities.AnalyticsBucketDay)
	require.NoError(t, err)
	require.Equal(t, "example", q.TLD)
	require.Equal(t, time.UTC, q.From.Location())
	require.Equal(t, time.Date(2026, 2, 28, 23, 30, 0, 0, time.UTC), q.From)
}

func TestPortfolioAnalyticsQueryBucketStarts(t *testing.T) {
	day := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, time.UTC) }

	t.Run("whole days", func(t *testing.T) {
		q, err := NewPortfolioAnalyticsQuery("", day(3, 1), day(3, 4), entities.AnalyticsBucketDay)
		require.NoError(t, err)
		require.Equal(t, []time.Time{day(3, 1), day(3, 2), day(3, 3)}, q.BucketStarts())
	})

	t.Run("a window that opens and closes mid-day touches both days", func(t *testing.T) {
		q, err := NewPortfolioAnalyticsQuery("", day(3, 1).Add(15*time.Hour), day(3, 3).Add(time.Hour), entities.AnalyticsBucketDay)
		require.NoError(t, err)
		require.Equal(t, []time.Time{day(3, 1), day(3, 2), day(3, 3)}, q.BucketStarts())
	})

	t.Run("months, across a short month", func(t *testing.T) {
		q, err := NewPortfolioAnalyticsQuery("", day(1, 31), day(4, 1), entities.AnalyticsBucketMonth)
		require.NoError(t, err)
		require.Equal(t, []time.Time{day(1, 1), day(2, 1), day(3, 1)}, q.BucketStarts())
	})

	t.Run("a year by day stays within the bound", func(t *testing.T) {
		q, err := NewPortfolioAnalyticsQuery("", day(1, 1), day(1, 1).AddDate(0, 0, entities.MaxAnalyticsWindowDays), entities.AnalyticsBucketDay)
		require.NoError(t, err)
		require.Len(t, q.BucketStarts(), entities.MaxAnalyticsWindowDays)
	})
}
