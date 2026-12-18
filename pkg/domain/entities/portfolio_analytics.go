package entities

import (
	"errors"
	"time"
)

var (
	// ErrInvalidAnalyticsWindow is returned when an analytics window has no
	// start, no end, or does not end after it starts.
	ErrInvalidAnalyticsWindow = errors.New("invalid analytics window")
	// ErrAnalyticsWindowTooLong is returned when an analytics window is longer
	// than MaxAnalyticsWindowDays.
	ErrAnalyticsWindowTooLong = errors.New("analytics window too long")
	// ErrInvalidAnalyticsBucket is returned when the bucket is not one of the
	// AnalyticsBucket values.
	ErrInvalidAnalyticsBucket = errors.New("invalid analytics bucket")
)

// MaxAnalyticsWindowDays bounds one analytics request. A year, with room for a
// leap day, is the longest period the operator workspace offers; a request for
// "compare with the previous period" is a second request, not a longer window.
const MaxAnalyticsWindowDays = 366

// AnalyticsBucket is the width of one point in an analytics series.
type AnalyticsBucket string

const (
	// AnalyticsBucketDay groups by UTC calendar day.
	AnalyticsBucketDay AnalyticsBucket = "day"
	// AnalyticsBucketMonth groups by UTC calendar month.
	AnalyticsBucketMonth AnalyticsBucket = "month"
)

// Validate reports whether b is a known bucket.
func (b AnalyticsBucket) Validate() error {
	switch b {
	case AnalyticsBucketDay, AnalyticsBucketMonth:
		return nil
	default:
		return ErrInvalidAnalyticsBucket
	}
}

// Movement is what happened to a set of domains over a window, and how many
// were under management when the window closed.
//
//   - Registrations: domains created inside the window, whether or not they
//     still exist.
//   - Deletions: domains purged inside the window.
//   - NetAdds: Registrations minus Deletions.
//   - DomainsUnderManagement: domains that existed at the end of the window.
//
// A domain counts as deleted when it is purged, not when it enters redemption
// or pending delete: until the purge it is still under management.
type Movement struct {
	Registrations          int64 `json:"registrations"`
	Deletions              int64 `json:"deletions"`
	NetAdds                int64 `json:"net_adds"`
	DomainsUnderManagement int64 `json:"domains_under_management"`
}

// RegistrarMovement is the Movement of one registrar's domains in one TLD.
//
// A domain is attributed to its sponsor today, or to its sponsor when it was
// purged. A transfer inside the window is therefore not a move between
// registrars here: the gaining registrar is credited with the registration.
type RegistrarMovement struct {
	TLD           string `json:"tld"`
	RegistrarClID string `json:"registrar_clid"`
	Movement
}

// TLDMovement is the Movement of one TLD.
type TLDMovement struct {
	TLD string `json:"tld"`
	// ActiveRegistrars counts the registrars with at least one domain under
	// management in the TLD at the end of the window.
	ActiveRegistrars int `json:"active_registrars"`
	Movement
}

// MovementBucket is one point of a series. DomainsUnderManagement is the count
// at the end of the bucket.
type MovementBucket struct {
	Start time.Time `json:"start"`
	Movement
}

// PortfolioAnalytics is the answer to a PortfolioAnalyticsQuery: the movement
// of a portfolio of TLDs over a window, in total, per TLD, per registrar in
// each TLD, and as a series.
type PortfolioAnalytics struct {
	From   time.Time       `json:"from"`
	To     time.Time       `json:"to"`
	Bucket AnalyticsBucket `json:"bucket"`
	// TLD is the TLD the request was narrowed to, empty for the portfolio.
	TLD string `json:"tld,omitempty"`

	Totals Movement `json:"totals"`
	// ActiveRegistrars counts the distinct registrars with at least one domain
	// under management at the end of the window.
	ActiveRegistrars int `json:"active_registrars"`

	TLDs       []TLDMovement       `json:"tlds"`
	Registrars []RegistrarMovement `json:"registrars"`
	Series     []MovementBucket    `json:"series"`
}
