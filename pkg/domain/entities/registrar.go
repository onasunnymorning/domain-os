package entities

import (
	"net/mail"
	"strings"
	"time"

	"errors"
)

const (
	// Terminated means the registrar once had an ICANN accreditation but it has been terminated. This only affects the registrar's ability to register new domains in Generic TLDs. The registrar can still manage existing domains until we transfer them out (usually upon ICANN request)
	RegistrarStatusTerminated RegistrarStatus = "terminated"
	// OK means the registrar has an active ICANN accreditation (ok is mapped to 'accredited' in this list https://www.iana.org/assignments/registrar-ids/registrar-ids.xhtml )
	RegistrarStatusOK RegistrarStatus = "ok"
	// Readonly means the registrar has an active ICANN accreditation but is in a readonly state. Interpreted as: the registrar can't register new domains, but can manage existing ones
	RegistrarStatusReadonly RegistrarStatus = "readonly"

	RegistrarPostalInfoTypeINT = "int"
	RegistrarPostalInfoTypeLOC = "loc"
)

var (
	ErrInvalidRegistrar                                 = errors.New("invalid registrar")
	ErrRegistrarNotFound                                = errors.New("registrar not found")
	ErrRegistrarMissingPostalInfo                       = errors.New("a registrar must have at least one postalInfo")
	ErrRegistrarMissingEmail                            = errors.New("missing email: a valid email is required")
	ErrRegistrarMissingName                             = errors.New("missing name: a valid name and unique name is required")
	ErrInvalidRegistrarStatus                           = errors.New("invalid registrar status: status must be one of 'ok', 'readonly', 'terminated'")
	ErrInvalidRegistrarIANAStatus                       = errors.New("invalid registrar status: status must be one of 'Reserved', 'Terminated', 'Accredited', 'Unknown'")
	ErrRegistrarPostalInfoTypeExists                    = errors.New("postalinfo of this type already exists")
	ErrRegistrarStatusPreventsAccreditation             = errors.New("registrar status prevents accreditation")
	ErrOnlyICANNAccreditedRegistrarsCanAccreditForGTLDs = errors.New("only ICANN accredited registrars can accredit for gTLDs")

	VALID_RAR_STATUSES = []RegistrarStatus{RegistrarStatusOK, RegistrarStatusReadonly, RegistrarStatusTerminated}
)

// RegistrarStatus is a type for registrar status as defined in RFC 9022(https://datatracker.ietf.org/doc/html/rfc9022#name-registrar-object:~:text=5.4.1.1.-,%3CrdeRegistrar%3Aregistrar%3E%20Element,-The%20%3Cregistrar%3E%20element)
type RegistrarStatus string

// String returns the string value of the RegistrarStatus
func (r *RegistrarStatus) String() string {
	return string(*r)
}

// IsValid checks if the RegistrarStatus is valid
func (r *RegistrarStatus) IsValid() bool {
	for _, status := range VALID_RAR_STATUSES {
		if strings.EqualFold(string(*r), string(status)) { // use strings package to compare case-insensitive
			return true
		}
	}
	return false
}

// Registrar object represents the sponsoring client for other objects and is typically referred to as the sponsoring registrar.
// Ref: https://www.rfc-editor.org/rfc/rfc9022.html#name-registrar-object
type Registrar struct {
	// ClID is the client identifier of the registrar and is used throughout the Registry to identify the sponsoring registrar.
	ClID ClIDType `json:"ClID" example:"my-regisrar-007" extensions:"x-order:0"`
	// Must match the Legal entity name. For ICANN Accredited registrars, must match the entity registered with ICANN for the corresponding GurID.
	Name string
	// A Nickname for the regisrar, can be used if the registrar has multiple brands or it is know in the industry as a different name than their legal entity.
	NickName string
	// The IANA Registrar ID for the registrar. This is the ID that is attributed in the IANA Registrar ID Registry if the Registrar is accredited by ICANN. Ref: https://www.iana.org/assignments/registrar-ids/registrar-ids.xhtml
	GurID int
	// The status of the registrar. It can be one of the following: "ok", "readonly", "terminated"
	Status RegistrarStatus
	// IANAStatus is the status of the registrar as defined by IANA here Ref: https://www.iana.org/assignments/registrar-ids/registrar-ids.xhtml
	// can be one of the following: "Accredited", "Reserved", "Terminated"
	IANAStatus IANARegistrarStatus
	// Connection is how far the registrar is from transacting here:
	// "provisioned", "onboarding" or "connected" (ADR 0028). A registrar is
	// created provisioned and only a connected one logs in over EPP. It has
	// one writer, RegistrarService.SetConnection.
	Connection RegistrarConnection
	// A flag that indicates whether the registrar has opted-in to automatically renew domains that are eligible for auto-renewal.
	Autorenew  bool
	PostalInfo [2]*RegistrarPostalInfo
	// The ABUSE phone number for the registrar
	Voice E164Type
	Fax   E164Type
	// The ABUSE email address for the registrar
	Email       string
	URL         URL
	WhoisInfo   WhoisInfo
	RdapBaseURL URL
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// TMCHTestedAt is when the registrar completed integration testing with
	// the Trademark Clearinghouse; nil while it has not. A registration
	// under claims from a registrar that has not is refused (TMCH
	// Requirements §1.4, ADR 0026).
	TMCHTestedAt *time.Time
	// The TLDs the registrar is accredited for
	TLDs []*TLD
}

// TMCHTested reports whether the registrar completed TMCH integration
// testing.
func (r *Registrar) TMCHTested() bool { return r.TMCHTestedAt != nil }

// ErrInvalidTMCHTestedAt: a TMCH test date that is no date, or one still to
// come.
var ErrInvalidTMCHTestedAt = errors.New("invalid TMCH test date: it must be a time that has passed")

// MarkTMCHTested records that the registrar completed TMCH integration
// testing at testedAt, in place of any date it had. The date is the
// operator's word for what the Clearinghouse confirmed, so it may lie in
// the past; it may not lie in the future, since a registrar is tested or it
// is not. It is kept to the second: it is a date someone confirmed, not a
// measurement, and the same date sent again has to compare equal to the
// one stored, which a store keeps less finely than a clock reads.
func (r *Registrar) MarkTMCHTested(testedAt, now time.Time) error {
	if testedAt.IsZero() || testedAt.After(now) {
		return ErrInvalidTMCHTestedAt
	}
	at := testedAt.UTC().Truncate(time.Second)
	r.TMCHTestedAt = &at
	return nil
}

// ClearTMCHTested records that the registrar has not completed TMCH
// integration testing: its registrations under claims are refused from
// then on.
func (r *Registrar) ClearTMCHTested() { r.TMCHTestedAt = nil }

// IsOperatorActingAsRegistrar reports whether the registrar is one of the
// accounts a Registry Operator registers its own names under (IANA IDs
// 9998 and 9999), which the rule that sunrise settles first exempts (TMCH
// Requirements §2.2.4).
func (r *Registrar) IsOperatorActingAsRegistrar() bool {
	_, ok := TLDScopedReservedGurIDs[r.GurID]
	return ok
}

// RegistrarListItem is a subset of the Registrar object that is used in lists (e.g. list all registrars) when the full object is not needed
type RegistrarListItem struct {
	ClID        ClIDType
	Name        string
	GurID       int
	Status      RegistrarStatus
	IANAStatus  IANARegistrarStatus
	Connection  RegistrarConnection
	Autorenew   bool
	DomainCount int
	TLDCount    int
	TLDList     []string
	// Family is the registrar's family (ADR 0025), nil when it is in none.
	// Only a list read from the repository carries it.
	Family *RegistrarFamilyRef `json:",omitempty"`
}

// GetListRegistrarItem returns a pointer to a ListRegistrarItem struct
// populated with the Registrar's ClID, Name, GurID, Status, and Autorenew fields.
func (r *Registrar) GetListRegistrarItem() *RegistrarListItem {
	// Map the entities.TLD slice to string names
	tldList := make([]string, len(r.TLDs))
	for i, t := range r.TLDs {
		tldList[i] = string(t.Name)
	}

	return &RegistrarListItem{
		ClID:        r.ClID,
		Name:        r.Name,
		GurID:       r.GurID,
		Status:      r.Status,
		IANAStatus:  r.IANAStatus,
		Connection:  r.Connection.OrProvisioned(),
		Autorenew:   r.Autorenew,
		DomainCount: 0,
		TLDCount:    len(r.TLDs),
		TLDList:     tldList,
	}
}

// NewRegistrar creates a new instance of Registrar
func NewRegistrar(clID, name, email string, gurid int, postalInfo [2]*RegistrarPostalInfo) (*Registrar, error) {
	r := &Registrar{
		ClID: ClIDType(NormalizeString(clID)),
		Name: NormalizeString(name),
		// By default, the nickname is the same as the name
		NickName: NormalizeString(name),
		GurID:    gurid,
		Email:    NormalizeEmail(email),
		// Create the status as readonly by default
		Status: RegistrarStatusReadonly,
		// Create the IANAStatus as Unknown by default
		IANAStatus: IANARegistrarStatusUnknown,
		// A new registrar is a sponsor of record until it is onboarded
		Connection: RegistrarConnectionProvisioned,
		// By default, autoresenew is true
		Autorenew: true,
	}

	// Add the postal info information
	for _, pi := range postalInfo {
		if pi != nil {
			err := r.AddPostalInfo(pi)
			if err != nil {
				return nil, err
			}
		}
	}

	if err := r.Validate(); err != nil {
		return nil, err
	}

	return r, nil
}

// Validate checks if the registrar object is valid
// It is valid when all of the following conditions are true:
// - ClID is valid
// - Name and Email are not empty
// - Status is one of the valid values
// - Email is valid
// - The postal info is valid
func (r *Registrar) Validate() error {
	if err := r.ClID.Validate(); err != nil {
		return err
	}
	if r.Name == "" {
		return ErrRegistrarMissingName
	}
	if r.Email == "" {
		return ErrRegistrarMissingEmail
	}
	// Status must be one of the valid values
	if r.Status != RegistrarStatusOK && r.Status != RegistrarStatusReadonly && r.Status != RegistrarStatusTerminated {
		return ErrInvalidRegistrarStatus
	}
	// This can be empty, but if it is not empty, it must be valid
	if r.IANAStatus != "" && !r.IANAStatus.IsValid() {
		return ErrInvalidRegistrarIANAStatus
	}
	// Unset reads as provisioned; anything else must be one of the three
	if r.Connection != "" && !r.Connection.IsValid() {
		return ErrInvalidRegistrarConnection
	}
	_, err := mail.ParseAddress(r.Email)
	if err != nil {
		return ErrInvalidEmail
	}
	validPostalInfoCount := 0
	for _, pi := range r.PostalInfo {
		if pi != nil {
			if err := pi.IsValid(); err != nil {
				return ErrInvalidRegistrarPostalInfo
			}
			validPostalInfoCount++
		}
	}

	// Distinct from an invalid one: RFC 9022 §7.1 makes postalInfo optional, so
	// a deposit that omits it is conformant and only this registry objects.
	// Saying which of the two it is keeps that visible in a validation report.
	if validPostalInfoCount == 0 {
		return ErrRegistrarMissingPostalInfo
	}

	return nil
}

// AddPostalInfo Adds Postal Info to a Registrar. It checks validtiy of the PostalInfo object and returns an error if it is invalid
// INT postalinfo are stored in the first position, LOC postalinfo in second position
// If a postalinfo of the same type already exists, it returns an error
// RemovePostalInfo can be used to remove a postalinfo prior to adding a new one of the same type
func (r *Registrar) AddPostalInfo(pi *RegistrarPostalInfo) error {
	// Fail fast if we get an  invalid PostalInfo object
	if err := pi.IsValid(); err != nil {
		return errors.Join(ErrInvalidRegistrarPostalInfo, err)

	}
	// In the 2-item array, store the 'int' postalinfo first, the 'loc' postalinfo in second position
	if pi.Type == "int" {
		if r.PostalInfo[0] != nil {
			return ErrRegistrarPostalInfoTypeExists
		}
		r.PostalInfo[0] = pi
	}
	if pi.Type == "loc" {
		if r.PostalInfo[1] != nil {
			return ErrRegistrarPostalInfoTypeExists
		}
		r.PostalInfo[1] = pi
	}
	return nil
}

// RemovePostalInfo Removes Postal Info from Registrar by specifying the type
func (r *Registrar) RemovePostalInfo(t string) error {
	if t != "int" && t != "loc" {
		return ErrInvalidPostalInfoEnumType
	}
	// Make this idempotent
	// The 'int' postalinfo is stored in the first position, the 'loc' postalinfor in second position
	if t == "int" {
		r.PostalInfo[0] = nil
	}
	if t == "loc" {
		r.PostalInfo[1] = nil
	}
	return nil
}

// Checks if a registrar is accredited for a particular TLD
func (r *Registrar) IsAccreditedFor(tld *TLD) (int, bool) {
	for i, a := range r.TLDs {
		if tld.Name == a.Name {
			return i, true
		}
	}
	return 0, false
}

// Accreditation is the process by which a registrar is granted the ability to register domain names in a particular TLD.
// In order for a Registrar to be able to accredit for a TLD, the Registrar.Status needs to be "ok".
// If the TLD is a Generic TLD, the Registrar.GurID must be set and the Registrar.IANAStatus must be "Accredited".
func (r *Registrar) AccreditFor(tld *TLD) error {
	_, isAccredited := r.IsAccreditedFor(tld)
	if isAccredited {
		return nil // Idempotent
	}
	if r.Status != "ok" {
		return ErrRegistrarStatusPreventsAccreditation
	}
	if (r.GurID == 0 || r.IANAStatus != IANARegistrarStatusAccredited) && tld.Type == TLDTypeGTLD {
		return ErrOnlyICANNAccreditedRegistrarsCanAccreditForGTLDs
	}

	r.TLDs = append(r.TLDs, tld)
	return nil
}

// DeAccreditation is the process by which a registrar is removed from the list of registrars that are allowed to register domain names in a particular TLD.
func (r *Registrar) DeAccreditFor(tld *TLD) error {
	index, isAccredited := r.IsAccreditedFor(tld)
	if !isAccredited {
		return nil // Idempotent
	}
	r.TLDs = append(r.TLDs[:index], r.TLDs[index+1:]...)
	return nil
}

// SetStatus sets the status of the registrar and returns an error if the status is invalid
func (r *Registrar) SetStatus(s RegistrarStatus) error {
	if !s.IsValid() {
		return ErrInvalidRegistrarStatus
	}
	r.Status = RegistrarStatus(strings.ToLower(string(s))) // When setting always use lowercase
	return nil
}

// DeepCopy creates a new Registrar with a copy of the original values
func (r Registrar) DeepCopy() Registrar {
	// First, do a shallow copy of all value fields:
	copyR := Registrar{
		ClID:        r.ClID,
		Name:        r.Name,
		NickName:    r.NickName,
		GurID:       r.GurID,
		Status:      r.Status,
		IANAStatus:  r.IANAStatus,
		Connection:  r.Connection,
		Autorenew:   r.Autorenew,
		Voice:       r.Voice,
		Fax:         r.Fax,
		Email:       r.Email,
		URL:         r.URL,       // If URL is a value type (no pointers), shallow copy is fine
		WhoisInfo:   r.WhoisInfo, // same reasoning
		RdapBaseURL: r.RdapBaseURL,
		CreatedAt:   r.CreatedAt, // time.Time is a value type
		UpdatedAt:   r.UpdatedAt,
		// TLDs omitted per request (would need its own deep copy logic if included)
	}

	if r.TMCHTestedAt != nil {
		tested := *r.TMCHTestedAt
		copyR.TMCHTestedAt = &tested
	}

	// Now deep-copy the PostalInfo array (which holds *RegistrarPostalInfo):
	for i, pi := range r.PostalInfo {
		if pi != nil {
			// Use RegistrarPostalInfo.DeepCopy() to ensure a new instance
			piCopy := pi.DeepCopy()
			// Since DeepCopy() returns a value, we need a new pointer:
			copyR.PostalInfo[i] = &piCopy
		}
	}

	return copyR
}
