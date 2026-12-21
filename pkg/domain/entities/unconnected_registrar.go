package entities

import (
	"errors"
	"fmt"
	"time"
)

// The rules for a registrar that is not connected (ADR 0028, decision 5).
//
// A registrar that is provisioned or onboarding sponsors domains and nobody
// at the registrar can act on them. It is treated in the registrant's
// favour, within bounds: its domains go on auto-renewing, the charges
// accruing to it, for a limited time and up to a number of renewals. Past
// either bound the registrar's expiry processing is held: its domains are
// neither renewed nor expired until somebody decides, and an event says so.

// Events the rules raise.
const (
	// RegistrarEventAutoRenewHeld: a registrar that is not connected
	// passed a bound, and its domains are no longer renewed or expired.
	RegistrarEventAutoRenewHeld = "registrar.auto_renew_held"
	// RegistrarEventPollQueueWarning: the poll queue of a registrar that
	// is not connected has reached the warning threshold.
	RegistrarEventPollQueueWarning = "registrar.poll_queue_warning"
	// RegistrarEventUnconnectedRulesUpdated: the bounds were set, which
	// also released every hold.
	RegistrarEventUnconnectedRulesUpdated = "registrar.unconnected_rules_updated"
)

// Refusals.
var (
	// ErrInvalidUnconnectedRegistrarRules: the bounds are out of range.
	ErrInvalidUnconnectedRegistrarRules = errors.New("invalid rules for registrars that are not connected")
	// ErrAutoRenewHeld: the registrar is not connected and has passed a
	// bound, so its domains are neither renewed nor expired.
	ErrAutoRenewHeld = errors.New("auto renew is held for this registrar: it is not connected and has passed a bound")
)

// Bounds on the bounds: a typo should not switch the rule off or make it
// fire for ten years.
const (
	MaxUnconnectedAutoRenewDays  = 730
	MaxUnconnectedAutoRenewLimit = 1_000_000
	MaxPollQueueWarning          = 10_000_000
)

// UnconnectedRegistrarRules are the bounds, one set for the platform. They
// are business settings (ADR 0018): stored in a typed table and changed
// through the admin API.
type UnconnectedRegistrarRules struct {
	// AutoRenewDays is for how many days after it was created a registrar
	// that is not connected has its domains auto-renewed. 0 holds at once.
	AutoRenewDays int `json:"autoRenewDays"`
	// AutoRenewLimit is how many auto-renewals such a registrar gets in
	// all. 0 holds at once.
	AutoRenewLimit int `json:"autoRenewLimit"`
	// PollQueueWarning is the number of queued poll messages at which a
	// registrar that is not connected is reported.
	PollQueueWarning int `json:"pollQueueWarning"`
	// UpdatedAt is when the rules were last set; zero for the defaults.
	UpdatedAt time.Time `json:"updatedAt"`
}

// DefaultUnconnectedRegistrarRules are the rules of an installation that
// has set none: 90 days, 500 renewals, a warning at 1,000 poll messages.
func DefaultUnconnectedRegistrarRules() UnconnectedRegistrarRules {
	return UnconnectedRegistrarRules{AutoRenewDays: 90, AutoRenewLimit: 500, PollQueueWarning: 1000}
}

// Validate refuses bounds that are negative or absurdly large.
func (r UnconnectedRegistrarRules) Validate() error {
	switch {
	case r.AutoRenewDays < 0 || r.AutoRenewDays > MaxUnconnectedAutoRenewDays:
		return fmt.Errorf("%w: autoRenewDays must be between 0 and %d", ErrInvalidUnconnectedRegistrarRules, MaxUnconnectedAutoRenewDays)
	case r.AutoRenewLimit < 0 || r.AutoRenewLimit > MaxUnconnectedAutoRenewLimit:
		return fmt.Errorf("%w: autoRenewLimit must be between 0 and %d", ErrInvalidUnconnectedRegistrarRules, MaxUnconnectedAutoRenewLimit)
	case r.PollQueueWarning < 1 || r.PollQueueWarning > MaxPollQueueWarning:
		return fmt.Errorf("%w: pollQueueWarning must be between 1 and %d", ErrInvalidUnconnectedRegistrarRules, MaxPollQueueWarning)
	}
	return nil
}

// UnconnectedRegistrarState is what the rules keep about one registrar.
type UnconnectedRegistrarState struct {
	ClID string `json:"clid"`
	// AutoRenewals counts the auto-renewals made for the registrar while
	// it was not connected.
	AutoRenewals int `json:"autoRenewals"`
	// HeldAt is when its expiry processing was held; nil when it is not.
	HeldAt *time.Time `json:"heldAt,omitempty"`
	// HeldReason says which bound it passed.
	HeldReason string `json:"heldReason,omitempty"`
	// ExpiredDomains is how many of its domains are past their expiry
	// date and waiting on the hold. Only a listing of held registrars
	// fills it.
	ExpiredDomains int `json:"expiredDomains,omitempty"`
}

// AutoRenewHold is the answer of the rules for one more auto-renewal.
type AutoRenewHold struct {
	// Held is true when the renewal must not be made.
	Held bool
	// Reason says which bound was passed, for the event and the operator.
	Reason string
}

// AutoRenewDecision says whether one more auto-renewal may be made for rar,
// which has had renewals of them while it was not connected. A connected
// registrar is never held: the rules are not about it. The time bound runs
// from the day the registrar was created.
func (r UnconnectedRegistrarRules) AutoRenewDecision(rar *Registrar, renewals int, now time.Time) AutoRenewHold {
	if rar.IsConnected() {
		return AutoRenewHold{}
	}
	// A registrar with no creation date on record is not held on time:
	// the zero time would put every such registrar past the bound.
	if until := rar.CreatedAt.AddDate(0, 0, r.AutoRenewDays); !rar.CreatedAt.IsZero() && !now.Before(until) {
		return AutoRenewHold{Held: true, Reason: fmt.Sprintf(
			"registrar %s is %s and was created more than %d days ago", rar.ClID, rar.Connection.OrProvisioned(), r.AutoRenewDays)}
	}
	if renewals >= r.AutoRenewLimit {
		return AutoRenewHold{Held: true, Reason: fmt.Sprintf(
			"registrar %s is %s and has had %d auto-renewals, the limit", rar.ClID, rar.Connection.OrProvisioned(), r.AutoRenewLimit)}
	}
	return AutoRenewHold{}
}

// HeldFilter says what a listing of expiring domains does with the domains
// of a registrar whose expiry processing is held.
type HeldFilter string

const (
	// HeldInclude lists every expiring domain, held or not. It is the
	// default: a listing shows what is there.
	HeldInclude HeldFilter = ""
	// HeldExclude leaves the held ones out. The expiry loop asks for
	// this: it must neither renew nor expire them.
	HeldExclude HeldFilter = "exclude"
	// HeldOnly lists the held ones alone: the domains waiting on a
	// registrar to connect or on the bounds to change.
	HeldOnly HeldFilter = "only"
)

// ErrInvalidHeldFilter: the filter is not include, exclude or only.
var ErrInvalidHeldFilter = errors.New("invalid held filter: use include, exclude or only")

// ParseHeldFilter reads the filter as a caller writes it; empty and
// "include" both mean HeldInclude.
func ParseHeldFilter(s string) (HeldFilter, error) {
	switch HeldFilter(s) {
	case HeldInclude, "include":
		return HeldInclude, nil
	case HeldExclude:
		return HeldExclude, nil
	case HeldOnly:
		return HeldOnly, nil
	}
	return HeldInclude, ErrInvalidHeldFilter
}
