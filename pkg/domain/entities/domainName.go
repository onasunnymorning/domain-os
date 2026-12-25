package entities

import (
	"encoding/json"
	"strings"

	"errors"

	"golang.org/x/net/idna"
)

const (
	DOMAIN_MAX_LEN = 253
	DOMAIN_MIN_LEN = 1
)

var (
	ErrinvalIdDomainNameLength = errors.New("invalid domain name length. Domain name must be between 1 and 253 characters long")
	ErrInvalidDomainName       = errors.New("invalid domain name")
)

// A domainname is an alias for a string
type DomainName string

// NewDomainName returns a pointer to a DomainName struct or an error (ErrInvalidDomainName) if the domain name is invalid
// It normalizes the input string before validating it and Trims leading and trailing dots
// A single label is also a valid domain name
func NewDomainName(name string) (*DomainName, error) {
	n := NormalizeString(strings.ToLower(name))
	d := DomainName(strings.Trim(n, ".")) // trim leading and trailing dots
	if err := d.Validate(); err != nil {
		return nil, err
	}
	return &d, nil
}

// Validate returns an error indicating if the domain name is valid or not
// A domain name is a FQDN (Fully Qualified Domain Name) and can contain letters, digits and hyphens
// A domain name can be between 1 and 253 characters long
// A domain consists of valid labels separated by dots
func (d *DomainName) Validate() error {
	if len(d.String()) > DOMAIN_MAX_LEN || len(d.String()) < DOMAIN_MIN_LEN {
		return ErrinvalIdDomainNameLength
	}

	// Verify that each label is valid
	for _, label := range d.GetLabels() {
		if err := label.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// Returns the parent domain of the domain name
func (d *DomainName) ParentDomain() string {
	labels := strings.Split(string(*d), ".")
	return strings.Join(labels[1:], ".")
}

// IsUnderTLD reports whether d belongs to tld: either d is the TLD itself (an
// apex record) or it is one label directly beneath it.
//
// "One label beneath" and not merely "ends with the TLD", for the same reason
// the database CHECK is written that way: where a registry runs both `uk` and
// `co.uk` as TLDs, x.co.uk is a `co.uk` name, and calling it a `uk` name files
// it under the wrong operator (ADR-0006). Comparison is case-insensitive and
// tolerates a trailing dot on either side, because a deposit may carry one.
//
// Both NewDomain and NewNNDN derive TLDName with ParentDomain(), so this is the
// same rule read back rather than a second, looser one. See issue #415.
func (d *DomainName) IsUnderTLD(tld DomainName) bool {
	name := strings.ToLower(strings.Trim(d.String(), "."))
	parent := strings.ToLower(strings.Trim(tld.String(), "."))
	if parent == "" || name == "" {
		return false
	}
	if name == parent {
		return true
	}
	suffix := "." + parent
	if !strings.HasSuffix(name, suffix) {
		return false
	}
	label := strings.TrimSuffix(name, suffix)
	return label != "" && !strings.Contains(label, ".")
}

// GlueDomainIn returns the name registered in tld that d, a host name, sits at
// or below: the only delegation in tld's zone under which an address of d is
// glue. ns1.sub.example.org in org gives example.org. It reports false when d
// is not below tld, which is a host out of the zone's bailiwick (RFC 9499,
// section 7): the zone publishes no address for it, whatever uses it.
//
// The name is found by position, one label beneath the TLD, as IsUnderTLD
// defines a TLD's names: where both uk and co.uk are TLDs, ns1.x.co.uk gives
// co.uk in uk, which is no registered name there, and x.co.uk in co.uk.
//
// This is the name half of the glue rule. The other half is about the zone
// and is held by DomainRepository.GetActiveDomainGlue: the returned domain is
// delegated, and so is some domain of the TLD that uses the host.
func (d *DomainName) GlueDomainIn(tld DomainName) (DomainName, bool) {
	name := strings.ToLower(strings.Trim(d.String(), "."))
	parent := strings.ToLower(strings.Trim(tld.String(), "."))
	suffix := "." + parent
	if parent == "" || !strings.HasSuffix(name, suffix) {
		return "", false
	}
	below := strings.TrimSuffix(name, suffix)
	label := below[strings.LastIndex(below, ".")+1:]
	if label == "" {
		return "", false
	}
	return DomainName(label + suffix), true
}

// IsAtOrAbove reports whether host is d itself or a name below it: a host of
// d in RFC 5732 section 1.1's sense, at any depth. Comparison is
// case-insensitive.
func (d *DomainName) IsAtOrAbove(host DomainName) bool {
	name, h := strings.ToLower(d.String()), strings.ToLower(host.String())
	return name != "" && (h == name || strings.HasSuffix(h, "."+name))
}

// Returns the first label of the domain name
func (d *DomainName) Label() string {
	labels := strings.Split(string(*d), ".")
	return labels[0]
}

// Returns the domain name as a string
func (d *DomainName) String() string {
	return string(*d)
}

// UnmarshalJSON implements json.Unmarshaler interface for DomainName
func (d *DomainName) UnmarshalJSON(bytes []byte) error {
	var name string
	err := json.Unmarshal(bytes, &name)
	if err != nil {
		return err
	}
	*d = DomainName(name)
	return nil
}

// ToUnicode returns the Unicode representation of the domain name
func (d *DomainName) ToUnicode() (string, error) {
	s, err := idna.ToUnicode(d.String())
	if err != nil {
		return "", ErrInvalidDomainName
	}
	return s, nil
}

// IsIDN returns true if the domainname is an IDN. It returns false if it is a non-IDN domain.
// If the unicode (U-label) string of a domain is different than the ascii (A-label) then we determine we are dealing with an IDN domain.
func (d *DomainName) IsIDN() (bool, error) {
	unicode, err := d.ToUnicode()
	if err != nil {
		return false, err
	}
	return unicode != d.String(), nil
}

// GetLabels returns a slice of Labels from the domain name
func (d *DomainName) GetLabels() []Label {
	labelStrings := strings.Split(d.String(), ".")
	l := make([]Label, len(labelStrings))
	for i, label := range labelStrings {
		l[i] = Label(label)
	}
	return l
}
