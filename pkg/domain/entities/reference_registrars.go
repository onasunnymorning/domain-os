package entities

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/biter777/countries"
)

// ICANN's list of accredited registrars (ADR 0027): for each registrar
// accredited today, the country it is in, the contact ICANN publishes for
// it and its website. The directory of ADR 0028 (IANA's registrar IDs) says
// which registrars exist; this list says a little more about the accredited
// ones, and is only ever a suggestion for whoever onboards one.

// ReferenceSourceICANNRegistrars is ICANN's list of accredited registrars,
// as the CSV its site exports.
const ReferenceSourceICANNRegistrars = "icann-registrars"

// What an entry of the list may hold. An entry past these is refused: the
// publisher's format has changed, or the row is not what it seems.
const (
	accreditedRegistrarNameMax    = 255
	accreditedRegistrarCountryMax = 100
	accreditedRegistrarContactMax = 255
	accreditedRegistrarURLMax     = 255
)

// AccreditedRegistrar is one entry of ICANN's list of accredited
// registrars. Everything but the ID and the name may be empty: ICANN
// publishes "null" for what it does not have.
type AccreditedRegistrar struct {
	// GurID is the registrar's IANA ID.
	GurID int `json:"gurId"`
	// Name is the registrar's name as ICANN writes it.
	Name string `json:"name"`
	// Country is the country or territory as ICANN writes it ("Hong Kong,
	// China", "Viet Nam").
	Country string `json:"country,omitempty"`
	// CountryCode is the ISO 3166-1 alpha-2 code Country stands for, empty
	// when ICANN's spelling is not one this registry knows.
	CountryCode string `json:"countryCode,omitempty"`
	// ContactName, ContactPhone and ContactEmail are the public contact
	// ICANN lists: whoever the registrar named to ICANN, often a compliance
	// or support desk. It is not the registrar's abuse contact. The phone
	// is kept as published, which is in no one format.
	ContactName  string `json:"contactName,omitempty"`
	ContactPhone string `json:"contactPhone,omitempty"`
	ContactEmail string `json:"contactEmail,omitempty"`
	// URL is the registrar's website, with the scheme ICANN gives it.
	URL string `json:"url,omitempty"`
}

// icannCountryCodes are the spellings of ICANN's list that the country
// library does not know by name.
var icannCountryCodes = map[string]string{
	"hong kong, china":                                     "HK",
	"marshall islands, republic of the":                    "MH",
	"panama, republic of":                                  "PA",
	"taipei, chinese":                                      "TW",
	"united kingdom of great britain and northern ireland": "GB",
}

// CountryCodeForName is the ISO 3166-1 alpha-2 code of a country or
// territory written out in English, as ICANN's lists write it; empty when
// the name is not known. It reads names only: a two-letter code is not a
// name.
func CountryCodeForName(name string) string {
	name = strings.TrimSpace(name)
	if len(name) <= CCTYPE_LENGTH {
		return ""
	}
	if code, ok := icannCountryCodes[strings.ToLower(name)]; ok {
		return code
	}
	if code := countries.ByName(name).Alpha2(); alpha2Codes[code] {
		return code
	}
	return ""
}

// referenceNull is what ICANN's export writes for a value it does not have.
const referenceNull = "null"

func referenceText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if strings.EqualFold(s, referenceNull) {
		return ""
	}
	return s
}

// NewAccreditedRegistrar validates and normalises an entry (INV-08). The ID
// must be positive and the name present; text is trimmed and "null" is
// nothing. A website that is not an http or https URL with a host, and an
// email with no @, are dropped, not refused: the rest of the entry stands.
// The country code is worked out from the country's name.
func NewAccreditedRegistrar(a AccreditedRegistrar) (*AccreditedRegistrar, error) {
	if a.GurID <= 0 {
		return nil, fmt.Errorf("%w: accredited registrar %q has no IANA ID", ErrReferenceEntryInvalid, a.Name)
	}
	a.Name = referenceText(a.Name)
	if a.Name == "" {
		return nil, fmt.Errorf("%w: accredited registrar %d has no name", ErrReferenceEntryInvalid, a.GurID)
	}
	a.Country = referenceText(a.Country)
	a.CountryCode = CountryCodeForName(a.Country)
	a.ContactName = referenceText(a.ContactName)
	a.ContactPhone = referenceText(a.ContactPhone)
	a.ContactEmail = referenceText(a.ContactEmail)
	if at := strings.Index(a.ContactEmail, "@"); at <= 0 || at == len(a.ContactEmail)-1 || strings.Contains(a.ContactEmail, " ") {
		a.ContactEmail = ""
	}
	a.URL = referenceText(a.URL)
	if u, err := url.Parse(a.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		a.URL = ""
	}
	if len(a.Name) > accreditedRegistrarNameMax || len(a.Country) > accreditedRegistrarCountryMax || len(a.URL) > accreditedRegistrarURLMax ||
		len(a.ContactName) > accreditedRegistrarContactMax || len(a.ContactPhone) > accreditedRegistrarContactMax || len(a.ContactEmail) > accreditedRegistrarContactMax {
		return nil, fmt.Errorf("%w: accredited registrar %d: a field is longer than this registry stores", ErrReferenceEntryInvalid, a.GurID)
	}
	return &a, nil
}

// ParseRegistrarPublicContact splits the one column ICANN's export puts a
// registrar's public contact in, "Name +CC number email", into its parts.
// The email is the last word when it has an @; the phone runs from the
// first word that starts with + (or the first "null" where a phone would
// be) to the email; the name is what comes before. A part ICANN does not
// have is empty.
func ParseRegistrarPublicContact(contact string) (name, phone, email string) {
	words := strings.Fields(contact)
	if n := len(words); n > 0 && (strings.Contains(words[n-1], "@") || strings.EqualFold(words[n-1], referenceNull)) {
		email = referenceText(words[n-1])
		words = words[:n-1]
	}
	split := len(words)
	for i, w := range words {
		if strings.HasPrefix(w, "+") {
			split = i
			break
		}
	}
	if split == len(words) && split > 0 && strings.EqualFold(words[split-1], referenceNull) {
		// "Name null email": no phone.
		split--
	}
	return referenceText(strings.Join(words[:split], " ")), referenceText(strings.Join(words[split:], " ")), email
}

// AccreditedRegistrarSet is ICANN's list of accredited registrars as
// fetched.
type AccreditedRegistrarSet struct {
	Registrars []AccreditedRegistrar
	// GeneratedAt is the fetch time: ICANN's site builds the export for
	// each request and dates nothing in it.
	GeneratedAt time.Time
	FetchedAt   time.Time
	URL         string
	// Rejected counts the rows left out because they were not valid.
	Rejected int
}

// NewAccreditedRegistrarSet builds the set from entries already validated.
// An ID listed twice keeps its first entry and counts the other as
// rejected. It refuses a list with no entries and one that lost more
// entries than it kept. The entries are sorted by ID.
func NewAccreditedRegistrarSet(registrars []AccreditedRegistrar, rejected int, url string, now time.Time) (*AccreditedRegistrarSet, error) {
	kept := make([]AccreditedRegistrar, 0, len(registrars))
	seen := make(map[int]bool, len(registrars))
	for _, a := range registrars {
		if seen[a.GurID] {
			rejected++
			continue
		}
		seen[a.GurID] = true
		kept = append(kept, a)
	}
	if len(kept) == 0 {
		// An empty list would replace everything stored with nothing.
		return nil, fmt.Errorf("%w: the list of accredited registrars lists no registrar", ErrReferenceMalformed)
	}
	if rejected > len(kept) {
		return nil, fmt.Errorf("%w: the list of accredited registrars: %d rejected, %d kept", ErrReferenceEntriesRejects, rejected, len(kept))
	}
	sort.Slice(kept, func(i, j int) bool { return kept[i].GurID < kept[j].GurID })
	return &AccreditedRegistrarSet{Registrars: kept, GeneratedAt: now.UTC(), FetchedAt: now.UTC(), URL: url, Rejected: rejected}, nil
}

// Status is the set's freshness as it would be stored.
func (s *AccreditedRegistrarSet) Status() ReferenceSetStatus {
	return ReferenceSetStatus{Source: ReferenceSourceICANNRegistrars, GeneratedAt: s.GeneratedAt, FetchedAt: s.FetchedAt, URL: s.URL, Entries: len(s.Registrars), Rejected: s.Rejected}
}

// RegistrarReference is what the reference sources say about one registrar,
// by its IANA ID, beside the freshness of the source (ADR 0027 decision 3).
// It suggests and never decides: it may fill the form that onboards a
// registrar, and an administrator confirms what is sent.
type RegistrarReference struct {
	GurID int `json:"gurId"`
	// AccreditedRegistrar is the entry of ICANN's list, nil when the
	// registrar is not on it: it is not accredited today, or the list was
	// never fetched.
	AccreditedRegistrar *AccreditedRegistrar `json:"accreditedRegistrar"`
	// ICANNRegistrars is the freshness of the list, nil when never fetched,
	// which is how a caller tells "not accredited" from "not known yet".
	ICANNRegistrars *ReferenceSetStatus `json:"icannRegistrars"`
	// Lookup is what the public services said about the registrar when it
	// was last looked up, nil when it never was.
	Lookup *RegistrarLookup `json:"lookup"`
}
