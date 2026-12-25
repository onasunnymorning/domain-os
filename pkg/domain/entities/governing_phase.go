package entities

import (
	"errors"
	"fmt"
	"time"
)

var (
	// ErrQuotePhaseNotApplicable refuses a quote that names a phase for a
	// transaction other than a registration: a phase is chosen only when a
	// name is registered, and every later transaction is priced by the
	// phase that governs the domain (TLD.GoverningPhaseAt).
	ErrQuotePhaseNotApplicable = errors.New("a phase can be named only in a quote for a registration")
	// ErrQuotePhaseEnded refuses a registration quote in a phase that has
	// ended: nothing registers there any more.
	ErrQuotePhaseEnded = errors.New("the phase named has ended")
)

// GoverningPhaseAt is the phase whose contact policy, lifecycle and prices a
// transaction on the existing domain d follows at now (ADR 0030).
//
// It is the GA phase in force. GA phases do not overlap, so a launch phase
// that runs beside it never competes. When no GA phase is in force (a TLD
// in sunrise before General Registration, or a quiet period between two
// phases), it is the phase d was registered in, d.RegistrationPhaseName,
// whether or not that phase still runs: the rules the name was taken under
// keep applying until a GA phase takes over. A domain that records no phase
// (an import, or a registration from before the phase was recorded) then
// has none: ErrNoActivePhase.
func (t *TLD) GoverningPhaseAt(d *Domain, now time.Time) (*Phase, error) {
	if phase, err := t.GAPhaseAt(now); err == nil {
		return phase, nil
	}
	if d == nil || d.RegistrationPhaseName == "" {
		return nil, ErrNoActivePhase
	}
	phase, err := t.FindPhaseByName(d.RegistrationPhaseName)
	if err != nil {
		return nil, fmt.Errorf("%w: %s was registered in %s, which the TLD no longer has", ErrNoActivePhase, d.Name, d.RegistrationPhaseName)
	}
	p := *phase
	return &p, nil
}

// QuotePhaseAt is the phase a quote for transaction is priced in at now.
//
// With no phase named it is the phase that governs d when d is registered
// (GoverningPhaseAt), and the GA phase in force when it is not. A phase may
// be named only for a registration (ErrQuotePhaseNotApplicable), must be
// one of the TLD's (ErrPhaseNotFound) and must not have ended
// (ErrQuotePhaseEnded); one yet to start may be quoted, so that a launch can
// be priced before it opens. registered says whether d is a registered
// domain or a bare name.
func (t *TLD) QuotePhaseAt(name ClIDType, transaction TransactionType, d *Domain, registered bool, now time.Time) (*Phase, error) {
	if name == "" {
		if registered {
			return t.GoverningPhaseAt(d, now)
		}
		return t.GAPhaseAt(now)
	}
	if transaction != TransactionTypeRegistration {
		return nil, fmt.Errorf("%w: %s", ErrQuotePhaseNotApplicable, transaction)
	}
	phase, err := t.FindPhaseByName(name)
	if err != nil {
		return nil, err
	}
	if phase.HasEndedAt(now) {
		return nil, fmt.Errorf("%w: %s", ErrQuotePhaseEnded, name)
	}
	p := *phase
	return &p, nil
}

// DomainContacts are the contacts a domain names, one per role; empty is
// none.
type DomainContacts struct {
	Registrant, Admin, Tech, Billing ClIDType
}

// Contacts are the contacts d names.
func (d *Domain) Contacts() DomainContacts {
	return DomainContacts{Registrant: d.RegistrantID, Admin: d.AdminID, Tech: d.TechID, Billing: d.BillingID}
}

// CheckChange refuses a change to a domain's contacts that leaves it
// further from the policy than it was (ADR 0030): removing a contact the
// policy requires (ErrEPPContactRequired), or setting one it prohibits
// (ErrEPPContactProhibited). A role the change leaves as it was is never
// refused, so a domain that does not meet the policy (registered under
// another phase, or before the policy changed) can still be updated, and
// brought to the policy one role at a time.
func (p ContactDataPolicy) CheckChange(before, after DomainContacts) error {
	for _, c := range []struct {
		role          string
		policy        ContactDataPolicyType
		before, after ClIDType
	}{
		{"registrant", p.RegistrantContactDataPolicy, before.Registrant, after.Registrant},
		{"admin", p.AdminContactDataPolicy, before.Admin, after.Admin},
		{"tech", p.TechContactDataPolicy, before.Tech, after.Tech},
		{"billing", p.BillingContactDataPolicy, before.Billing, after.Billing},
	} {
		if c.before == c.after {
			continue
		}
		switch {
		case c.policy == ContactDataPolicyTypeMandatory && c.after == "":
			return fmt.Errorf("%w: %s", ErrEPPContactRequired, c.role)
		case c.policy == ContactDataPolicyTypeProhibited && c.after != "":
			return fmt.Errorf("%w: %s", ErrEPPContactProhibited, c.role)
		}
	}
	return nil
}
