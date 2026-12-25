package entities

import (
	"encoding/xml"
	"errors"
	"reflect"
	"strings"
	"time"
)

var (
	RdeContactCSVHeader           = []string{"ID", "RoID", "Voice", "Fax", "Email", "ClID", "CrRr", "CrDate", "UpRr", "UpDate"}
	RdeContactPostalInfoCSVHeader = []string{"Type", "Name", "Org", "Street1", "Street2", "Street3", "City", "StateProvince", "PostalCode", "CountryCode"}
)

// RDEContact  is a struct that facilitates the parsing of the Contact elements in the RDE XML
type RDEContact struct {
	XMLName    xml.Name               `xml:"contact" json:"-"`
	ID         string                 `xml:"id"`
	RoID       string                 `xml:"roid"`
	Status     []RDEContactStatus     `xml:"status"`
	PostalInfo []RDEContactPostalInfo `xml:"postalInfo"`
	Voice      string                 `xml:"voice"`
	Fax        string                 `xml:"fax"`
	Email      string                 `xml:"email"`
	ClID       string                 `xml:"clID"`
	CrRr       string                 `xml:"crRr"`
	CrDate     string                 `xml:"crDate"`
	UpRr       string                 `xml:"upRr"`
	UpDate     string                 `xml:"upDate"`
	Disclose   RDEDisclose            `xml:"disclose"`
}

// Islinked returns true if the contact is linked to a domain (contains status "linked")
func (c *RDEContact) IsLinked() bool {
	for _, status := range c.Status {
		if status.S == "linked" {
			return true
		}
	}
	return false
}

// ToCSV converts the RDEContact to a slice of strings ([]string) for CSV export. The fields are defined in RdeContactCSVHeader
func (c *RDEContact) ToCSV() []string {
	return []string{c.ID, c.RoID, c.Voice, c.Fax, c.Email, c.ClID, c.CrRr, c.CrDate, c.UpRr, c.UpDate}
}

// ToEntity converts the RDEContact to an Contact entity
func (c *RDEContact) ToEntity() (*Contact, error) {
	postalInfos := [2]*ContactPostalInfo{}
	for i, postal := range c.PostalInfo {
		postalInfo, err := postal.ToEntity()
		if err != nil {
			return nil, err
		}
		postalInfos[i] = postalInfo
	}
	disclose, err := c.Disclose.ToEntity()
	if err != nil {
		return nil, err // Untestable until implementation of Disclose.ToEntity()
	}
	// Since the Escrow specification (RFC 9022) does not specify the authInfo field, we generate a random one to import the data
	aInfo, err := GenerateAuthInfo()
	if err != nil {
		return nil, err // Only if the system's entropy source fails; never fall back to a fixed value
	}
	// Create a new contact object
	contact, err := NewContact(c.ID, c.RoID, c.Email, aInfo.String(), c.ClID)
	if err != nil {
		return nil, err
	}
	// Add the postal info and disclose to the contact
	for _, pi := range postalInfos {
		if pi == nil {
			continue
		}
		err = contact.AddPostalInfo(pi)
		if err != nil {
			// TODO: FIXME: this is related to ContactPostalInfo.ToEntity() overwriting the Type to loc if it's not ASCII. As a result of this we could end up with two loc postal infos...
			if errors.Is(err, ErrPostalInfoTypeExistsAlready) {
				continue
			}
			return nil, err
		}
	}
	contact.Disclose = *disclose

	// Set the optional fields
	if c.Voice != "" {
		v, err := NewE164Type(c.Voice)
		if err != nil {
			return nil, err
		}
		contact.Voice = *v
	}
	if c.Fax != "" {
		f, err := NewE164Type(c.Fax)
		if err != nil {
			return nil, err
		}
		contact.Fax = *f
	}
	if c.CrDate != "" {
		date, err := time.Parse(time.RFC3339, c.CrDate)
		if err != nil {
			return nil, errors.Join(ErrInvalidTimeFormat, err)
		}
		contact.CreatedAt = date
	}
	if c.UpDate != "" {
		date, err := time.Parse(time.RFC3339, c.UpDate)
		if err != nil {
			return nil, errors.Join(ErrInvalidTimeFormat, err)
		}
		contact.UpdatedAt = date
	}

	if c.CrRr != "" {
		crrr, err := NewClIDType(c.CrRr)
		if err != nil {
			return nil, err
		}
		contact.CrRr = crrr
	}
	if c.UpRr != "" {
		uprr, err := NewClIDType(c.UpRr)
		if err != nil {
			return nil, err
		}
		contact.UpRr = uprr
	}

	// Set the statuses
	cs, err := GetContactStatusFromRDEContactStatus(c.Status) // We use this instead of SetStatus because we can't guarantee the order of the statuses, which may break in case a prohibition is set first
	if err != nil {
		return nil, err
	}
	contact.Status = cs
	contact.SetOKStatusIfNeeded()

	// Validate the contact and return it
	if _, err := contact.IsValid(); err != nil {
		return nil, err
	}
	return contact, nil

}

// RDEContactPostalInfo is a struct that facilitates the parsing of the postalInfo element in the RDE XML
type RDEContactPostalInfo struct {
	XMLName xml.Name `xml:"postalInfo" json:"-"`
	Type    string   `xml:"type,attr"`
	Name    string   `xml:"name"`
	Org     string   `xml:"org"`
	Address RDEAddress
}

// ToCSV converts the RDEContactPostalInfo to a slice of strings ([]string) for CSV export. The fields are defined in RdeContactPostalInfoCSVHeader
func (p *RDEContactPostalInfo) ToCSV() []string {
	addr := p.Address.ToCSV()
	return append([]string{p.Type, p.Name, p.Org}, addr...)
}

// The fields RFC 5733 requires of postal info, as MissingFields names them.
const (
	PostalInfoFieldName        = "name"
	PostalInfoFieldCity        = "city"
	PostalInfoFieldCountryCode = "country code"
)

// MissingFields names the required fields the deposit left blank, in the
// order name, city, country code.
func (p *RDEContactPostalInfo) MissingFields() []string {
	var missing []string
	if NormalizeString(p.Name) == "" {
		missing = append(missing, PostalInfoFieldName)
	}
	if NormalizeString(p.Address.City) == "" {
		missing = append(missing, PostalInfoFieldCity)
	}
	if NormalizeString(p.Address.CountryCode) == "" {
		missing = append(missing, PostalInfoFieldCountryCode)
	}
	return missing
}

// ToDepositEntity is the postal info as the deposit has it, for an import
// that keeps what a deposit holds: a required field the deposit left blank
// stays blank, and is named in missing. Every field that has a value is
// held to the same rules as in ToEntity, and so is the move of an int form
// that is not ASCII to loc.
//
// With anything missing the result is not valid postal info (IsValid is
// false) and no contact rule accepts it: it is for storing only.
func (p *RDEContactPostalInfo) ToDepositEntity() (pi *ContactPostalInfo, missing []string, err error) {
	missing = p.MissingFields()
	if len(missing) == 0 {
		pi, err = p.ToEntity()
		return pi, nil, err
	}
	// The other fields are checked beside stand-ins for the blank ones,
	// which are taken out again before anything is returned.
	checked := *p
	checked.Address.Street = append([]string(nil), p.Address.Street...)
	for _, field := range missing {
		switch field {
		case PostalInfoFieldName:
			checked.Name = "x"
		case PostalInfoFieldCity:
			checked.Address.City = "x"
		case PostalInfoFieldCountryCode:
			checked.Address.CountryCode = "US"
		}
	}
	pi, err = checked.ToEntity()
	if err != nil {
		return nil, missing, err
	}
	for _, field := range missing {
		switch field {
		case PostalInfoFieldName:
			pi.Name = ""
		case PostalInfoFieldCity:
			pi.Address.City = ""
		case PostalInfoFieldCountryCode:
			pi.Address.CountryCode = ""
		}
	}
	return pi, missing, nil
}

// ToEntity converts the RDEContactPostalInfo to an ContactPostalInfo entity.
// A blank name, city or country code is refused: nothing is made up for it.
func (p *RDEContactPostalInfo) ToEntity() (*ContactPostalInfo, error) {
	addr, err := p.Address.ToEntity()
	if err != nil {
		return nil, err
	}
	// TODO: FIXME: remove this - if we get a dirty deposit that has non-ASCII characters in an INT postalinfo, we override the int postalinfo to loc
	asciiAddr, _ := addr.IsASCII()
	if !asciiAddr || !IsASCII(p.Name) || !IsASCII(p.Org) {
		p.Type = "loc"
	}

	cpi, err := NewContactPostalInfo(p.Type, p.Name, addr)
	if err != nil {
		return nil, err
	}
	if p.Org != "" {
		org, err := NewOptPostalLineType(p.Org)
		if err != nil {
			return nil, err
		}
		cpi.Org = *org
	}
	return cpi, nil
}

// RDEContactStatus is a struct that facilitates the parsing of the Status elements in the RDE XML
type RDEContactStatus struct {
	S string `xml:"s,attr"`
}

// RDEDisclose is a struct that facilitates the parsing of the disclose element in the RDE XML
type RDEDisclose struct {
	Flag  bool                 `xml:"flag,attr"`
	Name  []RDEContactWithType `xml:"name"`
	Org   []RDEContactWithType `xml:"org"`
	Addr  []RDEContactWithType `xml:"addr"`
	Voice []string             `xml:"voice"`
	Fax   []string             `xml:"fax"`
	Email []string             `xml:"email"`
}

// ToEntity converts the RDEDisclose to an Disclose entity
func (d *RDEDisclose) ToEntity() (*ContactDisclose, error) {
	// our main data policy is not to disclose
	cd := NewDiscloseStruct(false)
	// Since our default is not to disclose, and some elements need to be set to false, we might skip this as everything is already set to false
	// TODO: handle d.Flag == true. When the xml element is present the
	// corresponding Disclose property should be set to d.Flag; only the false
	// case is handled today, which the default above already covers.
	return cd, nil
}

type RDEContactWithType struct {
	Type string `xml:"type,attr"`
}

// GetContactStatusFromRDEContactStatus returns a ContactStatusType from a []RDEContactStatus slice
func GetContactStatusFromRDEContactStatus(statuses []RDEContactStatus) (ContactStatus, error) {
	var cs ContactStatus
	for _, status := range statuses {
		// pointer to struct - addressable
		ps := reflect.ValueOf(&cs)
		// struct
		s := ps.Elem()
		if s.Kind() == reflect.Struct {
			// exported field
			var f reflect.Value
			switch {
			case status.S == "":
				// <status s=""/> is well-formed XML and names no status, and
				// indexing its first byte to capitalise it panics. A deposit
				// carrying one is invalid, not unrepresentable: say so.
				return cs, ErrInvalidContactStatus
			case strings.ToLower(status.S) == "ok":
				f = s.FieldByName(strings.ToUpper(string(status.S))) // uppercase OK completely
			default:
				f = s.FieldByName(strings.ToUpper(string(status.S[0])) + status.S[1:]) // uppercase the first character to match the struct field
			}
			if f.IsValid() {
				// A Value can be changed only if it is
				// addressable and was not obtained by
				// the use of unexported struct fields.
				if f.CanSet() {
					// change value of N
					if f.Kind() == reflect.Bool {
						f.SetBool(true)
					}
				}
			} else {
				return cs, ErrInvalidContactStatus
			}
		}
	}
	return cs, nil
}
