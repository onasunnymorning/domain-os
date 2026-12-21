package entities

import "errors"

var (
	// ErrDirectoryRegistrarNotFound is the refusal to provision a registrar
	// whose IANA ID is not in the directory (ADR 0028): the directory is
	// the only source a registrar is provisioned from.
	ErrDirectoryRegistrarNotFound = errors.New("no registrar with this IANA ID in the directory")
	// ErrDirectoryRegistrarReserved is the refusal to provision one of
	// IANA's reserved IDs. They are not registrars; the ones this platform
	// uses have accounts of their own.
	ErrDirectoryRegistrarReserved = errors.New("this IANA ID is reserved and cannot be provisioned as a registrar")
	// ErrProvisionedConnected is the refusal to provision a registrar as
	// connected: it is provisioned as a sponsor of record, or straight into
	// onboarding, and connects once onboarding is complete.
	ErrProvisionedConnected = errors.New("a registrar is provisioned as 'provisioned' or 'onboarding', never as 'connected'")
)

// RegistrarProvision is what the directory decides about a registrar
// provisioned from one of its entries: its ClID and the two statuses. The
// name is the entry's too, unless a registrar already holds it.
type RegistrarProvision struct {
	ClID       ClIDType
	Status     RegistrarStatus
	IANAStatus IANARegistrarStatus
}

// Provision says how the entry becomes a registrar on this platform (ADR
// 0028). An accredited registrar may transact once it is connected; one
// whose accreditation IANA lists as terminated is a sponsor of record that
// may not, which is what a deposit naming it needs. A reserved ID is
// refused, except the ones this platform keeps an account for.
func (r IANARegistrar) Provision() (*RegistrarProvision, error) {
	p := &RegistrarProvision{IANAStatus: r.Status, Status: RegistrarStatusReadonly}
	switch r.Status {
	case IANARegistrarStatusAccredited:
		p.Status = RegistrarStatusOK
	case IANARegistrarStatusTerminated:
		p.Status = RegistrarStatusTerminated
	case IANARegistrarStatusReserved:
		if !IsSpecialReservedGurID(r.GurID) {
			return nil, ErrDirectoryRegistrarReserved
		}
		p.Status = RegistrarStatusOK
	}
	clid, err := r.CreateClID()
	if err != nil {
		return nil, errors.Join(ErrInvalidRegistrar, err)
	}
	p.ClID = clid
	return p, nil
}

// ProvisionConnection reads the connection state a registrar is provisioned
// in: provisioned when unset, or onboarding. Connected is
// ErrProvisionedConnected.
func ProvisionConnection(s string) (RegistrarConnection, error) {
	if s == "" {
		return RegistrarConnectionProvisioned, nil
	}
	c, err := ParseRegistrarConnection(s)
	if err != nil {
		return "", err
	}
	if c == RegistrarConnectionConnected {
		return "", ErrProvisionedConnected
	}
	return c, nil
}
