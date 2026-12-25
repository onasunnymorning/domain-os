package entities

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// RenewalPricingMode says what a domain registered in a phase renews at.
type RenewalPricingMode string

const (
	// RenewalPricingCurrent: the domain renews at whatever the phase that
	// governs it charges at the time. The default.
	RenewalPricingCurrent RenewalPricingMode = "current"
	// RenewalPricingLocked: the domain keeps the renewal price the phase
	// had for it when it was registered (ADR 0030).
	RenewalPricingLocked RenewalPricingMode = "locked"

	// MaxRenewalLockYears bounds a lock that ends on a date.
	MaxRenewalLockYears = 100
)

var (
	// ErrInvalidRenewalPricing refuses renewal pricing that names no known
	// mode, a locked mode with no known end, or lock years that do not go
	// with the end named.
	ErrInvalidRenewalPricing = errors.New("invalid renewal pricing")
	// ErrRenewalPriceNotFound refuses a registration in a phase that locks
	// the renewal price but has none for the name in its base currency:
	// the promise could not be kept.
	ErrRenewalPriceNotFound = errors.New("the phase locks the renewal price but has none in its base currency")
)

// RenewalPricing is a phase's rule for what the domains registered in it
// renew at (ADR 0030). The zero value is RenewalPricingCurrent.
type RenewalPricing struct {
	Mode RenewalPricingMode `json:"mode" example:"locked"`
	// LockEnds says when a locked price stops applying: on a transfer
	// (GFConditionTransfer), never while the domain exists
	// (GFConditionDelete), or LockYears after registration
	// (GFConditionDate). Empty unless locked.
	LockEnds string `json:"lockEnds,omitempty" example:"transfer"`
	// LockYears is how long the lock lasts when it ends on a date: 1 to
	// MaxRenewalLockYears. Zero otherwise.
	LockYears int `json:"lockYears,omitempty"`
}

// Locked reports whether registrations in the phase lock their renewal
// price.
func (rp RenewalPricing) Locked() bool { return rp.Mode == RenewalPricingLocked }

// Validate refuses pricing that does not hold together
// (ErrInvalidRenewalPricing). Nothing is corrected.
func (rp RenewalPricing) Validate() error {
	switch rp.Mode {
	case "", RenewalPricingCurrent:
		if rp.LockEnds != "" || rp.LockYears != 0 {
			return fmt.Errorf("%w: lockEnds and lockYears go with mode %s only", ErrInvalidRenewalPricing, RenewalPricingLocked)
		}
		return nil
	case RenewalPricingLocked:
	default:
		return fmt.Errorf("%w: mode must be %s or %s", ErrInvalidRenewalPricing, RenewalPricingCurrent, RenewalPricingLocked)
	}
	if !slices.Contains(ValidGFExpiryConditions, rp.LockEnds) {
		return fmt.Errorf("%w: lockEnds must be %s, %s or %s", ErrInvalidRenewalPricing, GFConditionTransfer, GFConditionDelete, GFConditionDate)
	}
	if rp.LockEnds == GFConditionDate {
		if rp.LockYears < 1 || rp.LockYears > MaxRenewalLockYears {
			return fmt.Errorf("%w: lockYears must be 1 to %d when lockEnds is %s", ErrInvalidRenewalPricing, MaxRenewalLockYears, GFConditionDate)
		}
		return nil
	}
	if rp.LockYears != 0 {
		return fmt.Errorf("%w: lockYears goes with lockEnds %s only", ErrInvalidRenewalPricing, GFConditionDate)
	}
	return nil
}

// SetRenewalPricing replaces the phase's renewal pricing as of now. Not on a
// phase that has ended (ErrUpdateHistoricPhase). A change reaches only the
// registrations made after it: a domain's lock is a copy of the price, taken
// when it was registered (Domain.LockRenewalPrice).
func (p *Phase) SetRenewalPricing(rp RenewalPricing, now time.Time) error {
	if err := rp.Validate(); err != nil {
		return err
	}
	if p.HasEndedAt(now) {
		return ErrUpdateHistoricPhase
	}
	if rp.Mode == "" {
		rp.Mode = RenewalPricingCurrent
	}
	p.RenewalPricing = rp
	return nil
}

// RenewalPriceFor is what the phase charges for one year's renewal of label
// in its base currency, fees aside: the premium list's renewal amount when
// label is among premium, the phase's renewal price otherwise. premium is
// the phase's premium labels for label, in any currency. A phase that
// has no such price in its base currency is ErrRenewalPriceNotFound.
func (p *Phase) RenewalPriceFor(label string, premium []*PremiumLabel) (uint64, string, error) {
	base := p.Policy.BaseCurrency
	listed := false
	for _, pl := range premium {
		if pl == nil || pl.Label != Label(label) {
			continue
		}
		listed = true
		if pl.Currency == base {
			return pl.RenewalAmount, base, nil
		}
	}
	if listed {
		return 0, "", fmt.Errorf("%w: %s is a premium name of %s with no price in %s", ErrRenewalPriceNotFound, label, p.Name, base)
	}
	price, err := p.GetPrice(base)
	if err != nil {
		return 0, "", fmt.Errorf("%w: %s has no price in %s", ErrRenewalPriceNotFound, p.Name, base)
	}
	return price.RenewalAmount, base, nil
}

// LockRenewalPrice records, on a domain just registered in phase, the
// renewal price it keeps (ADR 0030): nothing when the phase does not lock
// (RenewalPricing.Locked), else the phase's renewal price for the name
// (Phase.RenewalPriceFor) as the domain's grandfathering, ending as the
// phase says. It is a copy: later changes to the phase's prices, to its
// premium list or to its renewal pricing do not reach the domain.
func (d *Domain) LockRenewalPrice(phase *Phase, premium []*PremiumLabel) error {
	if phase == nil || !phase.RenewalPricing.Locked() {
		return nil
	}
	amount, currency, err := phase.RenewalPriceFor(d.Name.Label(), premium)
	if err != nil {
		return err
	}
	gf := DomainGrandFathering{
		GFAmount:          amount,
		GFCurrency:        currency,
		GFExpiryCondition: phase.RenewalPricing.LockEnds,
	}
	if phase.RenewalPricing.LockEnds == GFConditionDate {
		void := d.CreatedAt.AddDate(phase.RenewalPricing.LockYears, 0, 0)
		gf.GFVoidDate = &void
	}
	d.GrandFathering = gf
	return nil
}
