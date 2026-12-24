package entities

import (
	"net"
	"net/mail"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// What to fill in when a registrar is onboarded (ADR 0027, "What is
// suggested for a registrar"): one proposal per field of the onboarding
// form, worked out from ICANN's list of accredited registrars and from the
// registrar's stored lookup. It suggests and never decides: every value
// says where it came from, and an administrator confirms what is sent.
//
// One rule sets the abuse contact apart from everything else. A report of
// abuse goes to that address, so a wrong one does harm: it is proposed only
// from an answer that named the registrar by its IANA ID. Anything else
// that looks like a contact (ICANN's public contact, the registrar's
// general email, an answer that gave no ID) is offered beside the field and
// never put in it.

// The fields of the onboarding form a suggestion speaks about.
const (
	RegistrarFieldEmail         = "email"
	RegistrarFieldVoice         = "voice"
	RegistrarFieldFax           = "fax"
	RegistrarFieldStreet1       = "street1"
	RegistrarFieldStreet2       = "street2"
	RegistrarFieldStreet3       = "street3"
	RegistrarFieldCity          = "city"
	RegistrarFieldStateProvince = "stateProvince"
	RegistrarFieldPostalCode    = "postalCode"
	RegistrarFieldCountryCode   = "countryCode"
	RegistrarFieldURL           = "url"
	RegistrarFieldWhoisServer   = "whoisServer"
)

// RegistrarSuggestionFields lists the fields a suggestion speaks about, in
// the order it gives them.
func RegistrarSuggestionFields() []string {
	return []string{
		RegistrarFieldEmail, RegistrarFieldVoice, RegistrarFieldFax,
		RegistrarFieldStreet1, RegistrarFieldStreet2, RegistrarFieldStreet3,
		RegistrarFieldCity, RegistrarFieldStateProvince, RegistrarFieldPostalCode, RegistrarFieldCountryCode,
		RegistrarFieldURL, RegistrarFieldWhoisServer,
	}
}

// RegistrarSuggestionNotAbuseContact marks a value offered for the abuse
// email or phone that its source does not call an abuse contact: ICANN's
// public contact, or the registrar's general email or phone.
const RegistrarSuggestionNotAbuseContact = "not-abuse-contact"

// RegistrarSuggestedValue is one value a source has for a field, in the
// form the registrar entity accepts.
type RegistrarSuggestedValue struct {
	Value string `json:"value"`
	// Source is where it came from: ReferenceSourceICANNRegistrars or one
	// of RegistrarLookupSources.
	Source string `json:"source"`
	// Verified says the source named the registrar by its IANA ID. ICANN's
	// list is keyed by that ID, so its values are verified.
	Verified bool `json:"verified"`
	// Kept says the value is from an answer kept from an earlier lookup.
	Kept bool `json:"kept,omitempty"`
	// AsOf is when the source said it.
	AsOf time.Time `json:"asOf,omitzero"`
	// Caveat is RegistrarSuggestionNotAbuseContact or empty.
	Caveat string `json:"caveat,omitempty"`
}

// RegistrarSuggestedField is what is suggested for one field.
type RegistrarSuggestedField struct {
	Field string `json:"field"`
	// Proposed is the value to put in the field for the administrator to
	// confirm; nil when nothing is good enough to put there.
	Proposed *RegistrarSuggestedValue `json:"proposed"`
	// Others are further values the administrator may pick instead, each
	// different from Proposed and from one another.
	Others []RegistrarSuggestedValue `json:"others"`
}

// RegistrarOnboardingSuggestion is what to fill in for one registrar.
type RegistrarOnboardingSuggestion struct {
	GurID int `json:"gurId"`
	// PostalInfoType is the type the proposed address can be stored as:
	// "int" when it is all ASCII, "loc" when it is not.
	PostalInfoType string `json:"postalInfoType"`
	// Fields has one entry per field of RegistrarSuggestionFields, in that
	// order, whether or not anything is suggested for it.
	Fields []RegistrarSuggestedField `json:"fields"`
}

// Field returns what is suggested for one field, nil for a name that is not
// a field.
func (s *RegistrarOnboardingSuggestion) Field(name string) *RegistrarSuggestedField {
	for i := range s.Fields {
		if s.Fields[i].Field == name {
			return &s.Fields[i]
		}
	}
	return nil
}

// registrarCandidate is a value on its way to a field: propose says it is
// good enough to be put in the field.
type registrarCandidate struct {
	RegistrarSuggestedValue
	propose bool
}

// NewRegistrarOnboardingSuggestion works out, field by field, what the
// reference data suggests for a registrar. It is the one place that decides
// it:
//
//   - The abuse email and phone are proposed only from a lookup answer that
//     is verified. Every other contact is offered and not proposed.
//   - The address is proposed from one answer, whole: the first that has a
//     city or a street, verified answers first. A country the address does
//     not give is ICANN's.
//   - The website is ICANN's unless a verified answer gave one.
//   - Where two services both qualify, the registrar's own RDAP service
//     goes before the registry's, and RDAP before WHOIS.
//
// A value is given in the form the registrar entity accepts (a phone as
// +CC.number, a website with its scheme), and one that cannot be put in
// that form is left out.
func NewRegistrarOnboardingSuggestion(ref RegistrarReference) *RegistrarOnboardingSuggestion {
	candidates := map[string][]registrarCandidate{}
	add := func(field, value string, v RegistrarSuggestedValue, propose bool) {
		if value == "" {
			return
		}
		v.Value = value
		candidates[field] = append(candidates[field], registrarCandidate{RegistrarSuggestedValue: v, propose: propose})
	}

	answers := registrarSuggestionAnswers(ref.Lookup)
	from := func(a RegistrarLookupAnswer) RegistrarSuggestedValue {
		return RegistrarSuggestedValue{Source: a.Source, Verified: a.Verified, Kept: a.Kept, AsOf: a.FetchedAt}
	}
	icann := RegistrarSuggestedValue{Source: ReferenceSourceICANNRegistrars, Verified: true}
	if ref.ICANNRegistrars != nil {
		icann.AsOf = ref.ICANNRegistrars.FetchedAt
	}
	notAbuse := func(v RegistrarSuggestedValue) RegistrarSuggestedValue {
		v.Caveat = RegistrarSuggestionNotAbuseContact
		return v
	}

	// The abuse contact: what a service calls one first, then what it does
	// not.
	for _, a := range answers {
		add(RegistrarFieldEmail, NormalizeReferenceEmail(a.Facts.AbuseEmail), from(a), a.Verified)
		add(RegistrarFieldVoice, NormalizeReferencePhone(a.Facts.AbusePhone), from(a), a.Verified)
	}
	if acc := ref.AccreditedRegistrar; acc != nil {
		add(RegistrarFieldEmail, NormalizeReferenceEmail(acc.ContactEmail), notAbuse(icann), false)
		add(RegistrarFieldVoice, NormalizeReferencePhone(acc.ContactPhone), notAbuse(icann), false)
	}
	for _, a := range answers {
		add(RegistrarFieldEmail, NormalizeReferenceEmail(a.Facts.Email), notAbuse(from(a)), false)
		add(RegistrarFieldVoice, NormalizeReferencePhone(a.Facts.Phone), notAbuse(from(a)), false)
	}

	// The address, whole, from the first answer that has one.
	chosen := -1
	for i, a := range answers {
		if a.Facts.City != "" || len(a.Facts.Street) > 0 {
			chosen = i
			break
		}
	}
	for i, a := range answers {
		propose := i == chosen
		for n, field := range []string{RegistrarFieldStreet1, RegistrarFieldStreet2, RegistrarFieldStreet3} {
			if n < len(a.Facts.Street) {
				add(field, registrarPostalLine(a.Facts.Street[n]), from(a), propose)
			}
		}
		cc := ""
		if code, err := NewCCType(a.Facts.CountryCode); err == nil {
			cc = code.String()
		}
		sp := registrarPostalLine(a.Facts.StateProvince)
		if cc != "" && CountryCodeForName(sp) == cc {
			// Some registries write the country where a state goes.
			sp = ""
		}
		pc := ""
		if code, err := NewPCType(a.Facts.PostalCode); err == nil {
			pc = code.String()
		}
		add(RegistrarFieldCity, registrarPostalLine(a.Facts.City), from(a), propose)
		add(RegistrarFieldStateProvince, sp, from(a), propose)
		add(RegistrarFieldPostalCode, pc, from(a), propose)
		add(RegistrarFieldCountryCode, cc, from(a), propose)
		add(RegistrarFieldFax, NormalizeReferencePhone(a.Facts.Fax), from(a), true)
		add(RegistrarFieldWhoisServer, registrarWhoisServer(a.Facts.WhoisServer), from(a), true)
	}

	// The website: a verified answer's, then ICANN's, then any other.
	for _, a := range answers {
		if a.Verified {
			add(RegistrarFieldURL, NormalizeReferenceURL(a.Facts.URL), from(a), true)
		}
	}
	if acc := ref.AccreditedRegistrar; acc != nil {
		add(RegistrarFieldURL, NormalizeReferenceURL(acc.URL), icann, true)
		if code, err := NewCCType(acc.CountryCode); err == nil {
			add(RegistrarFieldCountryCode, code.String(), icann, true)
		}
	}
	for _, a := range answers {
		if !a.Verified {
			add(RegistrarFieldURL, NormalizeReferenceURL(a.Facts.URL), from(a), true)
		}
	}

	s := &RegistrarOnboardingSuggestion{GurID: ref.GurID, PostalInfoType: PostalInfoEnumTypeINT}
	for _, name := range RegistrarSuggestionFields() {
		field := RegistrarSuggestedField{Field: name, Others: []RegistrarSuggestedValue{}}
		seen := map[string]bool{}
		for _, c := range candidates[name] {
			key := strings.ToLower(c.Value)
			if seen[key] {
				continue
			}
			if field.Proposed == nil && c.propose {
				value := c.RegistrarSuggestedValue
				field.Proposed = &value
				seen[key] = true
			}
		}
		for _, c := range candidates[name] {
			key := strings.ToLower(c.Value)
			if seen[key] {
				continue
			}
			seen[key] = true
			field.Others = append(field.Others, c.RegistrarSuggestedValue)
		}
		s.Fields = append(s.Fields, field)
	}
	for _, name := range []string{RegistrarFieldStreet1, RegistrarFieldStreet2, RegistrarFieldStreet3, RegistrarFieldCity, RegistrarFieldStateProvince, RegistrarFieldPostalCode} {
		if p := s.Field(name).Proposed; p != nil && !IsASCII(p.Value) {
			s.PostalInfoType = PostalInfoEnumTypeLOC
		}
	}
	return s
}

// registrarSuggestionAnswers is the answers of a lookup that say something,
// in the order a suggestion prefers them: verified before unverified, and
// within each the registrar's own RDAP service, the registry's, then WHOIS.
func registrarSuggestionAnswers(l *RegistrarLookup) []RegistrarLookupAnswer {
	var answers []RegistrarLookupAnswer
	for _, source := range []string{RegistrarLookupRegistrarRDAP, RegistrarLookupRegistryRDAP, RegistrarLookupRegistryWHOIS} {
		if a := l.Answer(source); a != nil && a.Outcome == RegistrarLookupAnswered && a.Facts != nil {
			answers = append(answers, *a)
		}
	}
	sort.SliceStable(answers, func(i, j int) bool { return answers[i].Verified && !answers[j].Verified })
	return answers
}

func registrarPostalLine(s string) string {
	s = NormalizeString(s)
	if utf8.RuneCountInString(s) > POSTAL_LINE_TYPE_MAX_LENGTH {
		return ""
	}
	return s
}

func registrarWhoisServer(s string) string {
	name, err := NewDomainName(s)
	if err != nil || !strings.Contains(name.String(), ".") {
		return ""
	}
	return name.String()
}

// NormalizeReferenceEmail is a published email address in the form a
// registrar's email is stored in: lower case, and nothing but the address.
// Empty when it is not one address.
func NormalizeReferenceEmail(s string) string {
	s = NormalizeEmail(strings.TrimPrefix(strings.TrimSpace(s), "mailto:"))
	if addr, err := mail.ParseAddress(s); err != nil || addr.Address != s {
		return ""
	}
	return s
}

// NormalizeReferenceURL is a published website in the form a registrar's
// URL is stored in. A bare host ("www.gandi.net", as WHOIS writes it) gets
// https; a scheme that was published is kept, since nothing here knows
// whether the site answers on the other. Empty when it is not an http or
// https URL on a host name: an IP address is not a registrar's website.
func NormalizeReferenceURL(s string) string {
	s = NormalizeString(s)
	if s == "" {
		return ""
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Hostname() == "" || net.ParseIP(u.Hostname()) != nil {
		return ""
	}
	u.Host = strings.ToLower(u.Host)
	if u.Path == "/" && u.RawQuery == "" {
		u.Path = ""
	}
	u.Fragment, u.RawFragment = "", ""
	out, err := NewURL(u.String())
	if err != nil || out.Validate() != nil {
		return ""
	}
	return out.String()
}

// twoDigitCallingCodes are the country calling codes of two digits. With
// the two of one digit (1 and 7), every other assigned code has three: the
// codes are a prefix code, so the digits of a number say where its country
// code ends.
var twoDigitCallingCodes = map[string]bool{
	"20": true, "27": true, "30": true, "31": true, "32": true, "33": true, "34": true, "36": true, "39": true,
	"40": true, "41": true, "43": true, "44": true, "45": true, "46": true, "47": true, "48": true, "49": true,
	"51": true, "52": true, "53": true, "54": true, "55": true, "56": true, "57": true, "58": true,
	"60": true, "61": true, "62": true, "63": true, "64": true, "65": true, "66": true,
	"81": true, "82": true, "84": true, "86": true,
	"90": true, "91": true, "92": true, "93": true, "94": true, "95": true, "98": true,
}

// threeDigitCallingZones are the first two digits of the country calling
// codes of three digits.
var threeDigitCallingZones = map[string]bool{
	"21": true, "22": true, "23": true, "24": true, "25": true, "26": true, "29": true,
	"35": true, "37": true, "38": true, "42": true, "50": true, "59": true,
	"67": true, "68": true, "69": true, "80": true, "85": true, "87": true, "88": true, "96": true, "97": true, "99": true,
}

// registrarPhoneSubscriberMin is the fewest digits a number has after its
// country code to be taken for a phone number.
const registrarPhoneSubscriberMin = 4

// NormalizeReferencePhone is a published phone number in the form EPP
// wants, +CC.number (E164Type). It reads an international number however
// it is punctuated ("+1 (425) 974-4689", "tel:+33.170377661", "0044 20
// 7946 0958", "+44 (0)20 7946 0958") and puts the dot after the country
// calling code, which the digits themselves decide: a dot the publisher put
// elsewhere ("+3.3170377880") is not believed. An extension is dropped,
// and of several numbers written together ("... 4689 / 4690") the first is
// read.
// Empty when the number has no international prefix, an unassigned country
// code, a character that belongs in no phone number, or too few or too
// many digits.
func NormalizeReferencePhone(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimSpace(strings.TrimPrefix(s, "tel:"))
	for _, mark := range []string{";", "ext", "x", "#", "/", ","} {
		if i := strings.Index(s, mark); i >= 0 {
			s = s[:i]
		}
	}
	s = strings.ReplaceAll(s, "(0)", "")
	switch {
	case strings.HasPrefix(s, "+"):
		s = s[1:]
	case strings.HasPrefix(s, "00"):
		s = s[2:]
	default:
		return ""
	}
	var digits strings.Builder
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digits.WriteRune(r)
		case strings.ContainsRune(" .-()", r):
		default:
			return ""
		}
	}
	d := digits.String()
	cc := ""
	switch {
	case len(d) < 3:
		return ""
	case d[0] == '1' || d[0] == '7':
		cc = d[:1]
	case twoDigitCallingCodes[d[:2]]:
		cc = d[:2]
	case threeDigitCallingZones[d[:2]]:
		cc = d[:3]
	default:
		return ""
	}
	number := d[len(cc):]
	if len(number) < registrarPhoneSubscriberMin {
		return ""
	}
	phone, err := NewE164Type("+" + cc + "." + number)
	if err != nil || phone.String() == "" {
		return ""
	}
	return phone.String()
}
