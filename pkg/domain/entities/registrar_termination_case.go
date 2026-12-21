package entities

import (
	"errors"
	"time"
)

var (
	// ErrInvalidTerminationCase is the refusal to open a termination case
	// that names no registrar.
	ErrInvalidTerminationCase = errors.New("invalid registrar termination case")
	// ErrTerminationCaseNotFound is returned when no termination case has
	// the ID asked for.
	ErrTerminationCaseNotFound = errors.New("registrar termination case not found")
)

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
