package entities

import (
	"errors"
	"slices"
	"time"
)

const (
	GFConditionTransfer = "transfer"
	GFConditionDelete   = "delete"
	GFConditionDate     = "date"
)

var (
	// ErrInvalidExpiryCondition is an error that is returned when the expiry condition is invalid
	ErrInvalidGFExpiryCondition = errors.New("invalid expiry condition - must be transfer, delete or date")
	ValidGFExpiryConditions     = []string{GFConditionTransfer, GFConditionDelete, GFConditionDate}
)

// DomainGrandFathering is the renewal price a domain keeps whatever the
// phase that governs it charges: set by hand on the admin API, or at
// registration in a phase that locks its renewal price
// (Domain.LockRenewalPrice, ADR 0030). The amount is one year's price and
// the whole of what a renewal costs: a phase's fees are a registration's.
type DomainGrandFathering struct {
	GFAmount   uint64 `json:"Amount"`
	GFCurrency string `json:"Currency"`
	// GFExpiryCondition says what ends it: transfer (cleared when the
	// domain is transferred), delete (kept for as long as the domain
	// exists) or date (GFVoidDate).
	GFExpiryCondition string `json:"ExpiryCondition"`
	// GFVoidDate, whatever the condition, is the instant from which the
	// price no longer applies (Domain.IsGrandFatheredAt); nil is never.
	GFVoidDate *time.Time `json:"VoidDate"`
}

// NewDomainGrandFathering is a constructor for DomainGrandFathering
func NewDomainGrandFathering(amount uint64, currency string, expiryCondition string, expiryDate *time.Time) (*DomainGrandFathering, error) {
	if !slices.Contains(ValidGFExpiryConditions, expiryCondition) {
		return nil, ErrInvalidGFExpiryCondition
	}
	return &DomainGrandFathering{
		GFAmount:          amount,
		GFCurrency:        currency,
		GFExpiryCondition: expiryCondition,
		GFVoidDate:        expiryDate,
	}, nil
}
