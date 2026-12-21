package entities

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// RegistrarEventTerminationDestinationSet is raised when an operator
// records where a terminated registrar's gTLD domains are to land (ADR
// 0028, decision 8, step 3). It moves nothing: the bulk transfer that
// follows it is started from this event.
const RegistrarEventTerminationDestinationSet = "registrar.termination_destination_set"

var (
	// ErrInvalidTerminationCase is the refusal to open a termination case
	// that names no registrar.
	ErrInvalidTerminationCase = errors.New("invalid registrar termination case")
	// ErrTerminationCaseNotFound is returned when no termination case has
	// the ID asked for.
	ErrTerminationCaseNotFound = errors.New("registrar termination case not found")
	// ErrTerminationCaseClosed is the refusal to record a destination on
	// a case whose domains have already landed.
	ErrTerminationCaseClosed = errors.New("registrar termination case is closed")
	// ErrInvalidTerminationDestination is the refusal of a destination
	// that does not say, once for each gTLD of the case, which accredited
	// registrar other than the terminated one gains its domains.
	ErrInvalidTerminationDestination = errors.New("invalid termination destination")
	// ErrTerminationDestinationNotOnPlatform is the refusal of a gaining
	// registrar that is not a registrar here, when the request does not
	// carry what is needed to provision it from the directory.
	ErrTerminationDestinationNotOnPlatform = errors.New("gaining registrar is not on the platform")
)

// TerminationDestination is the registrar that gains a terminated
// registrar's domains in some or all of the case's gTLDs. ICANN names it,
// by IANA ID, and sometimes names a different one for different TLDs.
type TerminationDestination struct {
	GurID         int      `json:"GurID"`
	ClID          ClIDType `json:"ClID"`
	RegistrarName string   `json:"RegistrarName"`
	// TLDs are the gTLDs of the case this registrar gains, sorted. On a
	// case that had no gTLD domains it is empty.
	TLDs []string `json:"TLDs"`
}

// TerminationCaseTLDCount is how many domains a terminated registrar
// sponsored in one gTLD when its case was opened.
type TerminationCaseTLDCount struct {
	TLD     string `json:"TLD"`
	Domains int64  `json:"Domains"`
}

// RegistrarTerminationCase tracks a registrar whose accreditation IANA
// lists as terminated, from the day the reconcile job saw it until its
// gTLD domains have landed with a gaining registrar (ADR 0028, decision
// 8). Opening a case locks nothing and moves nothing: it records what has
// to move. A registrar has at most one open case.
type RegistrarTerminationCase struct {
	ID            int64     `json:"ID"`
	ClID          ClIDType  `json:"ClID"`
	GurID         int       `json:"GurID"`
	RegistrarName string    `json:"RegistrarName"`
	OpenedAt      time.Time `json:"OpenedAt"`
	// ClosedAt is nil while the case is open. Nothing closes a case yet:
	// the bulk-transfer workflow will, once what it moved matches Domains.
	ClosedAt *time.Time `json:"ClosedAt,omitempty"`
	// Domains is the registrar's gTLD portfolio when the case was opened,
	// one count a TLD, TLDs with no domains left out. It is the figure a
	// bulk transfer is reconciled against (INV-05).
	Domains []TerminationCaseTLDCount `json:"Domains"`
	// Destinations says where the domains are to land: empty until an
	// operator records it, then one gaining registrar for every TLD in
	// Domains. Recording it moves nothing.
	Destinations []TerminationDestination `json:"Destinations"`
	// DestinationSetAt and DestinationSetBy say when and by whom the
	// destination was last recorded.
	DestinationSetAt *time.Time `json:"DestinationSetAt,omitempty"`
	DestinationSetBy string     `json:"DestinationSetBy,omitempty"`
}

// NewRegistrarTerminationCase opens a case for the registrar with the
// domains it sponsors now. TLDs with no domains are left out.
func NewRegistrarTerminationCase(clid ClIDType, gurID int, name string, domains []TerminationCaseTLDCount, now time.Time) (*RegistrarTerminationCase, error) {
	if clid == "" {
		return nil, ErrInvalidTerminationCase
	}
	held := make([]TerminationCaseTLDCount, 0, len(domains))
	for _, d := range domains {
		if d.Domains > 0 && d.TLD != "" {
			held = append(held, d)
		}
	}
	return &RegistrarTerminationCase{
		ClID: clid, GurID: gurID, RegistrarName: name, OpenedAt: now.UTC(), Domains: held,
		Destinations: []TerminationDestination{},
	}, nil
}

// IsOpen reports whether the case is still waiting for its domains to land.
func (c *RegistrarTerminationCase) IsOpen() bool { return c.ClosedAt == nil }

// TotalDomains is the number of gTLD domains the case covers.
func (c *RegistrarTerminationCase) TotalDomains() int64 {
	var n int64
	for _, d := range c.Domains {
		n += d.Domains
	}
	return n
}

// HasDestination reports whether an operator has recorded where the
// case's domains are to land.
func (c *RegistrarTerminationCase) HasDestination() bool { return c.DestinationSetAt != nil }

// DestinationFor returns the registrar that gains the case's domains in
// tld, or nil while none is recorded for it.
func (c *RegistrarTerminationCase) DestinationFor(tld string) *TerminationDestination {
	tld = strings.ToLower(tld)
	for i := range c.Destinations {
		for _, t := range c.Destinations[i].TLDs {
			if t == tld {
				return &c.Destinations[i]
			}
		}
	}
	return nil
}

// SetDestinations records where the case's domains are to land, replacing
// what was recorded before: until the domains move, a destination can be
// corrected. The case must be open. Each destination names a registrar by
// IANA ID and ClID, never the terminated registrar and never the same one
// twice. Between them they cover every gTLD of the case exactly once and
// name no other: a single destination that lists no TLD gains them all.
func (c *RegistrarTerminationCase) SetDestinations(destinations []TerminationDestination, by string, now time.Time) error {
	if !c.IsOpen() {
		return ErrTerminationCaseClosed
	}
	if len(destinations) == 0 {
		return fmt.Errorf("%w: no gaining registrar named", ErrInvalidTerminationDestination)
	}
	caseTLDs := map[string]bool{}
	for _, d := range c.Domains {
		caseTLDs[strings.ToLower(d.TLD)] = true
	}
	covered := map[string]bool{}
	gaining := map[int]bool{}
	set := make([]TerminationDestination, 0, len(destinations))
	for _, d := range destinations {
		if d.GurID <= 0 || d.ClID == "" {
			return fmt.Errorf("%w: a gaining registrar is named by its IANA ID and must be a registrar here", ErrInvalidTerminationDestination)
		}
		if d.ClID == c.ClID || (c.GurID > 0 && d.GurID == c.GurID) {
			return fmt.Errorf("%w: %s is the terminated registrar", ErrInvalidTerminationDestination, d.ClID)
		}
		if gaining[d.GurID] {
			return fmt.Errorf("%w: IANA ID %d is named twice; list its TLDs together", ErrInvalidTerminationDestination, d.GurID)
		}
		gaining[d.GurID] = true

		tlds := make([]string, 0, len(d.TLDs))
		for _, t := range d.TLDs {
			tlds = append(tlds, strings.ToLower(strings.TrimSpace(t)))
		}
		if len(tlds) == 0 {
			// No TLD listed means all of them, which only one
			// destination can say.
			if len(destinations) > 1 {
				return fmt.Errorf("%w: IANA ID %d lists no TLD; with more than one gaining registrar each lists its TLDs", ErrInvalidTerminationDestination, d.GurID)
			}
			for t := range caseTLDs {
				tlds = append(tlds, t)
			}
		}
		for _, t := range tlds {
			if !caseTLDs[t] {
				return fmt.Errorf("%w: the case has no domains in %q", ErrInvalidTerminationDestination, t)
			}
			if covered[t] {
				return fmt.Errorf("%w: %q is given twice", ErrInvalidTerminationDestination, t)
			}
			covered[t] = true
		}
		sort.Strings(tlds)
		set = append(set, TerminationDestination{GurID: d.GurID, ClID: d.ClID, RegistrarName: d.RegistrarName, TLDs: tlds})
	}
	var missing []string
	for t := range caseTLDs {
		if !covered[t] {
			missing = append(missing, t)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return fmt.Errorf("%w: no gaining registrar for %s", ErrInvalidTerminationDestination, strings.Join(missing, ", "))
	}
	at := now.UTC()
	c.Destinations, c.DestinationSetAt, c.DestinationSetBy = set, &at, by
	return nil
}
