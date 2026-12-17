package entities

import (
	"errors"
	"fmt"
	"time"
)

// Claims coverage (ADR 0026 decision 1). Claims is not a phase: a TLD has
// one claims window (LaunchPlan.Claims) and a name released from
// reservation has a window of its own (NameClaimsCoverage). One rule,
// TLD.ClaimsRequiredAt, says whether a registration needs a claims notice.

// ErrInvalidNameClaimsCoverage: a released name's coverage that does not
// hold together.
var ErrInvalidNameClaimsCoverage = errors.New("invalid claims coverage for a released name")

// NameClaimsCoverage is the claims window of one name released from
// reservation once the TLD's Claims Period had started: under claims for
// ClaimsPeriodDays from its own release (TMCH Requirements §2.4.3).
type NameClaimsCoverage struct {
	Name         DomainName `json:"name"`
	ReleasedAt   time.Time  `json:"releasedAt"`
	CoveredUntil time.Time  `json:"coveredUntil"`
}

// NewNameClaimsCoverage is the coverage of name, released at releasedAt.
func NewNameClaimsCoverage(name string, releasedAt time.Time) (*NameClaimsCoverage, error) {
	dn, err := NewDomainName(name)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidNameClaimsCoverage, err)
	}
	if dn.ParentDomain() == "" {
		return nil, fmt.Errorf("%w: %w", ErrInvalidNameClaimsCoverage, ErrTLDAsDomain)
	}
	if releasedAt.IsZero() {
		return nil, fmt.Errorf("%w: no release time", ErrInvalidNameClaimsCoverage)
	}
	releasedAt = releasedAt.UTC()
	return &NameClaimsCoverage{Name: *dn, ReleasedAt: releasedAt, CoveredUntil: releasedAt.AddDate(0, 0, ClaimsPeriodDays)}, nil
}

// Validate checks the coverage holds together: a name under a TLD, a
// release time, and a window that runs at least ClaimsPeriodDays from the
// release (TMCH Requirements §2.4.3). A shorter one would end the name's
// claims early; a longer one is the operator's to give.
func (c *NameClaimsCoverage) Validate() error {
	if c == nil {
		return fmt.Errorf("%w: none given", ErrInvalidNameClaimsCoverage)
	}
	if err := c.Name.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidNameClaimsCoverage, err)
	}
	if c.Name.ParentDomain() == "" {
		return fmt.Errorf("%w: %w", ErrInvalidNameClaimsCoverage, ErrTLDAsDomain)
	}
	if c.ReleasedAt.IsZero() {
		return fmt.Errorf("%w: no release time", ErrInvalidNameClaimsCoverage)
	}
	if c.CoveredUntil.Before(c.ReleasedAt.AddDate(0, 0, ClaimsPeriodDays)) {
		return fmt.Errorf("%w: covered for less than %d days from its release", ErrInvalidNameClaimsCoverage, ClaimsPeriodDays)
	}
	return nil
}

// Covers reports whether the name is under claims at the instant:
// [ReleasedAt, CoveredUntil).
func (c *NameClaimsCoverage) Covers(at time.Time) bool {
	return c != nil && !at.Before(c.ReleasedAt) && at.Before(c.CoveredUntil)
}

// ReleaseNeedsClaimsCoverage reports whether a name released from
// reservation at the instant gets a window of its own: the TLD has a claims
// window and it had started by then (TMCH Requirements §2.4.3). A name
// released before the window opens is covered by the window itself.
func (t *TLD) ReleaseNeedsClaimsCoverage(at time.Time) bool {
	return t.LaunchPlan != nil && t.LaunchPlan.Claims != nil && !at.Before(t.LaunchPlan.Claims.Starts)
}

// claimsWindowCovers reports whether the TLD's claims window covers a
// registration in phase at the instant: never in a sunrise.
func (t *TLD) claimsWindowCovers(phase *Phase, at time.Time) bool {
	if phase != nil && phase.IsSunrise() {
		return false
	}
	return t.LaunchPlan != nil && t.LaunchPlan.Claims != nil && t.LaunchPlan.Claims.Covers(at)
}

// ClaimsRequiredAt is the one rule for whether a registration in phase at
// the instant needs an accepted claims notice: the label is on the DNL
// list, and the TLD's claims window covers the instant or the name's own
// does. A registration in a sunrise rests on a signed mark and never needs
// one. Otherwise the phase does not matter, so a Limited Registration
// Period, an early-access phase and GA are covered alike.
//
// listed is the label's entry on the DNL list, nil when it is not listed. A
// label listed less than ClaimsGracePeriod ago needs no notice yet (RFC
// 9361 §5.3.2): the registrar could not have known. name is the released
// name's coverage, nil when it has none.
func (t *TLD) ClaimsRequiredAt(phase *Phase, listed *DNLEntry, name *NameClaimsCoverage, at time.Time) bool {
	if listed == nil || (phase != nil && phase.IsSunrise()) {
		return false
	}
	if at.Sub(listed.InsertedAt) < ClaimsGracePeriod {
		return false
	}
	return t.claimsWindowCovers(phase, at) || name.Covers(at)
}

// VerifyClaims is what a registration of label in phase at now must pass
// when it is under claims (ClaimsRequiredAt): it comes from a registrar
// that completed TMCH integration testing (ErrRegistrarNotTMCHTested), it
// carries a notice (ErrClaimsNoticeRequired), and the notice verifies under
// the plan's ruleset (ClaimsNotice.Verify). A registration not under claims
// passes whatever it carries.
func (t *TLD) VerifyClaims(phase *Phase, listed *DNLEntry, name *NameClaimsCoverage, registrar *Registrar, notice *ClaimsNotice, label string, now time.Time) error {
	if !t.ClaimsRequiredAt(phase, listed, name, now) {
		return nil
	}
	if registrar == nil || !registrar.TMCHTested() {
		return ErrRegistrarNotTMCHTested
	}
	if notice == nil {
		return fmt.Errorf("%w: %s", ErrClaimsNoticeRequired, label)
	}
	// A name covered only by its own window may belong to a TLD with no
	// plan left to name a round; the current round is the stricter reading
	// of none.
	ruleset := RPMRuleset2026
	if t.LaunchPlan != nil {
		ruleset = t.LaunchPlan.Ruleset
	}
	return notice.Verify(ruleset, label, now)
}

// ClaimsCoverageState is how much of a phase the claims window covers.
type ClaimsCoverageState string

const (
	// ClaimsCoverageNotApplicable: a sunrise, whose registrations rest on a
	// signed mark.
	ClaimsCoverageNotApplicable ClaimsCoverageState = "not-applicable"
	// ClaimsCoverageNone: no part of the phase is under claims.
	ClaimsCoverageNone ClaimsCoverageState = "none"
	// ClaimsCoverageThroughout: the whole phase is under claims.
	ClaimsCoverageThroughout ClaimsCoverageState = "throughout"
	// ClaimsCoveragePartly: part of the phase is; From and Until say which.
	ClaimsCoveragePartly ClaimsCoverageState = "partly"
)

// ClaimsCoverage is the claims coverage of one phase, as an operator reads
// a launch: phase by phase. It is derived from the claims window and the
// phase's own window every time it is asked and stored nowhere, so two
// phases in force at one instant can never disagree.
type ClaimsCoverage struct {
	State ClaimsCoverageState `json:"state" example:"partly"`
	// From is when coverage begins, set when that is after the phase starts.
	From *time.Time `json:"from,omitempty"`
	// Until is when coverage ends, set when that is before the phase ends.
	Until *time.Time `json:"until,omitempty"`
}

// ClaimsCoverageOf is the claims coverage of a phase of the TLD.
func (t *TLD) ClaimsCoverageOf(phase *Phase) ClaimsCoverage {
	if phase.IsSunrise() {
		return ClaimsCoverage{State: ClaimsCoverageNotApplicable}
	}
	if t.LaunchPlan == nil || t.LaunchPlan.Claims == nil {
		return ClaimsCoverage{State: ClaimsCoverageNone}
	}
	w := t.LaunchPlan.Claims
	// No overlap: the window ends at or before the phase starts, or starts
	// at or after the phase ends.
	if (w.Ends != nil && !w.Ends.After(phase.Starts)) || (phase.Ends != nil && !w.Starts.Before(*phase.Ends)) {
		return ClaimsCoverage{State: ClaimsCoverageNone}
	}
	c := ClaimsCoverage{State: ClaimsCoverageThroughout}
	if w.Starts.After(phase.Starts) {
		from := w.Starts
		c.State, c.From = ClaimsCoveragePartly, &from
	}
	if w.Ends != nil && (phase.Ends == nil || w.Ends.Before(*phase.Ends)) {
		until := *w.Ends
		c.State, c.Until = ClaimsCoveragePartly, &until
	}
	return c
}
