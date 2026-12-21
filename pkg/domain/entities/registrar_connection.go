package entities

import (
	"errors"
	"strings"
)

// RegistrarConnection says how far a registrar is from transacting on the
// platform (ADR 0028). It is separate from Status, which is what the
// registrar may do once it is here, and from IANAStatus, which is what IANA
// publishes about its accreditation.
type RegistrarConnection string

const (
	// RegistrarConnectionProvisioned is a sponsor of record and nothing
	// more: it can hold domains and appears in RDAP and in escrow, and
	// nobody at the registrar has been given access.
	RegistrarConnectionProvisioned RegistrarConnection = "provisioned"
	// RegistrarConnectionOnboarding is a registrar whose contacts,
	// credentials, accreditations and policy are being set up.
	RegistrarConnectionOnboarding RegistrarConnection = "onboarding"
	// RegistrarConnectionConnected is a registrar whose onboarding is
	// complete. Only a connected registrar logs in over EPP.
	RegistrarConnectionConnected RegistrarConnection = "connected"
)

// ErrInvalidRegistrarConnection is the refusal of a connection state that
// is not one of the three.
var ErrInvalidRegistrarConnection = errors.New("invalid registrar connection: must be one of 'provisioned', 'onboarding', 'connected'")

// RegistrarConnections lists the connection states, in the order a
// registrar normally passes through them.
func RegistrarConnections() []RegistrarConnection {
	return []RegistrarConnection{RegistrarConnectionProvisioned, RegistrarConnectionOnboarding, RegistrarConnectionConnected}
}

// ParseRegistrarConnection reads a connection state as an operator or a
// query writes it, whatever its case.
func ParseRegistrarConnection(s string) (RegistrarConnection, error) {
	c := RegistrarConnection(strings.ToLower(strings.TrimSpace(s)))
	if !c.IsValid() {
		return "", ErrInvalidRegistrarConnection
	}
	return c, nil
}

// String returns the state as it is stored.
func (c RegistrarConnection) String() string { return string(c) }

// IsValid reports whether c is one of the three states.
func (c RegistrarConnection) IsValid() bool {
	switch c {
	case RegistrarConnectionProvisioned, RegistrarConnectionOnboarding, RegistrarConnectionConnected:
		return true
	}
	return false
}

// OrProvisioned returns c, or provisioned when c is unset: a registrar that
// nothing has connected is a sponsor of record only.
func (c RegistrarConnection) OrProvisioned() RegistrarConnection {
	if c == "" {
		return RegistrarConnectionProvisioned
	}
	return c
}

// IsConnected reports whether the registrar has completed onboarding and
// may log in over EPP.
func (r *Registrar) IsConnected() bool {
	return r.Connection == RegistrarConnectionConnected
}

// SetConnection moves the registrar to another connection state. Any state
// may follow any other: onboarding can be abandoned, and a connected
// registrar can be taken back to onboarding, which ends its EPP logins at
// the next attempt.
func (r *Registrar) SetConnection(c RegistrarConnection) error {
	if !c.IsValid() {
		return ErrInvalidRegistrarConnection
	}
	r.Connection = c
	return nil
}
