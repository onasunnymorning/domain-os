package entities

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
)

// A registrar lookup (ADR 0027, "What is asked about one registrar"): what
// three public services say about one registrar, asked for by the worker
// when an administrator is about to onboard it. ICANN's list of accredited
// registrars has a registrar's country, website and public contact; it has
// neither its abuse contact nor its address. A registrar's own domain has
// the first: the registry that holds it and the registrar itself both
// publish, over RDAP, the sponsoring registrar with its IANA ID and its
// abuse contact. The registry WHOIS of .com and .net has the second, under
// the registrar's name.
//
// Like everything else in the reference tables it suggests and never
// decides: a lookup fills a form an administrator confirms.

// The services a lookup asks.
const (
	// RegistrarLookupRegistryRDAP is the RDAP service of the registry that
	// holds the registrar's own domain, as IANA's bootstrap file names it.
	RegistrarLookupRegistryRDAP = "registry-rdap"
	// RegistrarLookupRegistrarRDAP is the registrar's own RDAP service, as
	// IANA's registrar list names it.
	RegistrarLookupRegistrarRDAP = "registrar-rdap"
	// RegistrarLookupRegistryWHOIS is a registry's WHOIS service, asked for
	// its record of the registrar by name.
	RegistrarLookupRegistryWHOIS = "registry-whois"
)

// RegistrarLookupSources lists the services a lookup asks, in the order it
// asks them.
func RegistrarLookupSources() []string {
	return []string{RegistrarLookupRegistryRDAP, RegistrarLookupRegistrarRDAP, RegistrarLookupRegistryWHOIS}
}

// What became of asking one service.
const (
	// RegistrarLookupAnswered: the service answered about a registrar.
	RegistrarLookupAnswered = "answered"
	// RegistrarLookupNotFound: the service answered that it has nothing.
	RegistrarLookupNotFound = "not-found"
	// RegistrarLookupOtherRegistrar: the service answered about another
	// registrar (the domain asked about is sponsored elsewhere). What it
	// said is not kept.
	RegistrarLookupOtherRegistrar = "other-registrar"
	// RegistrarLookupFailed: the service did not answer, or not usably.
	RegistrarLookupFailed = "failed"
	// RegistrarLookupNotAsked: there was nothing to ask with (no website,
	// no RDAP service known) or the installation turned the service off.
	RegistrarLookupNotAsked = "not-asked"
)

var (
	// ErrReferenceRegistrarUnknown: IANA's list has no registrar with the
	// ID a lookup was asked for.
	ErrReferenceRegistrarUnknown = errors.New("IANA's registrar list has no registrar with that ID")
	// ErrRegistrarLookupAddress: an address a lookup was about to ask is
	// not one the worker may ask (not https, or not a public host name).
	ErrRegistrarLookupAddress = errors.New("the address is not one a registrar lookup may ask")
	// ErrRegistrarLookupNotStarted: the request to look a registrar up
	// could not be handed to the worker. Nothing was asked.
	ErrRegistrarLookupNotStarted = errors.New("the registrar lookup could not be started")
)

const (
	// DefaultRegistrarLookupInterval is how old a stored lookup may get
	// before it is asked for again.
	DefaultRegistrarLookupInterval = 7 * 24 * time.Hour
	// MinRegistrarLookupInterval is the shortest interval accepted.
	MinRegistrarLookupInterval = 24 * time.Hour
	// RegistrarLookupSpacing is the least time between two lookups of the
	// same registrar, whatever asks and however: a lookup that failed in
	// part, or one that is forced, still waits this long.
	RegistrarLookupSpacing = time.Hour
	// RegistrarLookupDomainsMax is how many names a lookup tries as the
	// registrar's own domain.
	RegistrarLookupDomainsMax = 2

	registrarLookupTextMax   = 255
	registrarLookupDetailMax = 500
	registrarLookupStreetMax = 3
	registrarWHOISNameMax    = 200
)

// RegistrarLookupFacts is what one service said about the registrar. Every
// value is as published: nothing here is in the form EPP wants.
type RegistrarLookupFacts struct {
	// Name is the registrar's name as the service writes it.
	Name string `json:"name,omitempty"`
	// AbuseEmail and AbusePhone are the abuse contact (RDAP only).
	AbuseEmail string `json:"abuseEmail,omitempty"`
	AbusePhone string `json:"abusePhone,omitempty"`
	// The registrar's own address, phone, fax and email (WHOIS only). No
	// person's name is ever kept.
	Street        []string `json:"street,omitempty"`
	City          string   `json:"city,omitempty"`
	StateProvince string   `json:"stateProvince,omitempty"`
	PostalCode    string   `json:"postalCode,omitempty"`
	CountryCode   string   `json:"countryCode,omitempty"`
	Phone         string   `json:"phone,omitempty"`
	Fax           string   `json:"fax,omitempty"`
	Email         string   `json:"email,omitempty"`
	URL           string   `json:"url,omitempty"`
	WhoisServer   string   `json:"whoisServer,omitempty"`
}

func (f RegistrarLookupFacts) empty() bool {
	return f.Name == "" && f.AbuseEmail == "" && f.AbusePhone == "" && len(f.Street) == 0 && f.City == "" && f.StateProvince == "" &&
		f.PostalCode == "" && f.CountryCode == "" && f.Phone == "" && f.Fax == "" && f.Email == "" && f.URL == "" && f.WhoisServer == ""
}

// RegistrarLookupAnswer is what became of asking one service.
type RegistrarLookupAnswer struct {
	// Source is which service: one of RegistrarLookupSources.
	Source string `json:"source"`
	// Asked is what was asked, as it may be shown: a URL without userinfo
	// or query, or a WHOIS server. Empty when nothing was asked.
	Asked string `json:"asked,omitempty"`
	// FetchedAt is when the service answered; zero when nothing was asked.
	FetchedAt time.Time `json:"fetchedAt,omitzero"`
	Outcome   string    `json:"outcome"`
	// Detail says why, for an outcome that is not an answer.
	Detail string `json:"detail,omitempty"`
	// NamedGurID is the IANA ID the service gave for the registrar it
	// answered about; zero when it gave none.
	NamedGurID int `json:"namedGurId,omitempty"`
	// Verified says the service named the registrar by the IANA ID the
	// lookup was for. An answer found by name only is never verified.
	Verified bool `json:"verified"`
	// Kept says the answer is from an earlier lookup: the service failed
	// when it was last asked, and what it said before was kept. FetchedAt
	// is when it said it.
	Kept  bool                  `json:"kept,omitempty"`
	Facts *RegistrarLookupFacts `json:"facts,omitempty"`
}

// NewRegistrarLookupAnswer validates and normalises one service's answer
// for the registrar gurID (INV-08). It decides what the answer is worth: an
// answer that names another IANA ID is about another registrar and loses
// its facts; one that names gurID is verified; one that names none stands
// unverified. Text is trimmed, an email with no @ is dropped, as is a
// country code that is not one, and a value longer than the registry stores
// refuses the answer with ErrReferenceEntryInvalid.
func NewRegistrarLookupAnswer(gurID int, a RegistrarLookupAnswer) (RegistrarLookupAnswer, error) {
	known := false
	for _, s := range RegistrarLookupSources() {
		known = known || s == a.Source
	}
	if !known {
		return RegistrarLookupAnswer{}, fmt.Errorf("%w: %q is not a service a registrar lookup asks", ErrReferenceEntryInvalid, a.Source)
	}
	a.Asked = referenceText(a.Asked)
	a.Detail = referenceText(a.Detail)
	if len(a.Detail) > registrarLookupDetailMax {
		a.Detail = a.Detail[:registrarLookupDetailMax]
	}
	a.FetchedAt = a.FetchedAt.UTC()
	// A new answer is never a kept one: only Keeping makes those.
	a.Verified, a.Kept = false, false
	switch a.Outcome {
	case RegistrarLookupNotFound, RegistrarLookupFailed, RegistrarLookupNotAsked:
		a.Facts, a.NamedGurID = nil, 0
		return a, nil
	case RegistrarLookupAnswered, RegistrarLookupOtherRegistrar:
	default:
		return RegistrarLookupAnswer{}, fmt.Errorf("%w: %q is not an outcome of a registrar lookup", ErrReferenceEntryInvalid, a.Outcome)
	}
	if a.NamedGurID < 0 || a.FetchedAt.IsZero() {
		return RegistrarLookupAnswer{}, fmt.Errorf("%w: an answer from %s needs the time it was given and no negative IANA ID", ErrReferenceEntryInvalid, a.Source)
	}
	if a.Source == RegistrarLookupRegistryWHOIS {
		// WHOIS finds a registrar by its name, and gives no ID to check.
		a.NamedGurID = 0
	}
	if a.NamedGurID != 0 && a.NamedGurID != gurID {
		a.Outcome, a.Facts = RegistrarLookupOtherRegistrar, nil
		a.Detail = fmt.Sprintf("the answer is about the registrar with IANA ID %d", a.NamedGurID)
		return a, nil
	}
	if a.Facts == nil {
		return RegistrarLookupAnswer{}, fmt.Errorf("%w: an answer from %s says nothing", ErrReferenceEntryInvalid, a.Source)
	}
	facts, err := newRegistrarLookupFacts(*a.Facts)
	if err != nil {
		return RegistrarLookupAnswer{}, fmt.Errorf("answer from %s: %w", a.Source, err)
	}
	if facts.empty() {
		a.Outcome, a.Facts, a.Detail = RegistrarLookupNotFound, nil, "the answer names no registrar"
		return a, nil
	}
	a.Outcome, a.Facts, a.Verified = RegistrarLookupAnswered, &facts, a.NamedGurID == gurID
	return a, nil
}

func newRegistrarLookupFacts(f RegistrarLookupFacts) (RegistrarLookupFacts, error) {
	email := func(s string) string {
		s = referenceText(s)
		if at := strings.Index(s, "@"); at <= 0 || at == len(s)-1 || strings.Contains(s, " ") {
			return ""
		}
		return s
	}
	f.Name, f.City, f.StateProvince, f.PostalCode = referenceText(f.Name), referenceText(f.City), referenceText(f.StateProvince), referenceText(f.PostalCode)
	f.AbusePhone, f.Phone, f.Fax = referenceText(strings.TrimPrefix(strings.TrimSpace(f.AbusePhone), "tel:")), referenceText(f.Phone), referenceText(f.Fax)
	f.AbuseEmail, f.Email = email(f.AbuseEmail), email(f.Email)
	f.URL, f.WhoisServer = referenceText(f.URL), strings.ToLower(referenceText(f.WhoisServer))
	f.CountryCode = strings.ToUpper(referenceText(f.CountryCode))
	if !alpha2Codes[f.CountryCode] {
		f.CountryCode = ""
	}
	var street []string
	for _, line := range f.Street {
		if line = referenceText(line); line != "" && len(street) < registrarLookupStreetMax {
			street = append(street, line)
		}
	}
	f.Street = street
	for _, v := range append([]string{f.Name, f.AbuseEmail, f.AbusePhone, f.City, f.StateProvince, f.PostalCode, f.Phone, f.Fax, f.Email, f.URL, f.WhoisServer}, f.Street...) {
		if len(v) > registrarLookupTextMax {
			return RegistrarLookupFacts{}, fmt.Errorf("%w: a value is longer than this registry stores", ErrReferenceEntryInvalid)
		}
	}
	return f, nil
}

// RegistrarLookup is the stored result of asking about one registrar: one
// answer per service, each with its own time.
type RegistrarLookup struct {
	GurID int `json:"gurId"`
	// Domain is the registrar's own domain the RDAP services were asked
	// about; empty when none was known.
	Domain string `json:"domain,omitempty"`
	// LookedUpAt is when the lookup was made. An answer kept from an
	// earlier lookup has an earlier FetchedAt.
	LookedUpAt time.Time               `json:"lookedUpAt"`
	Answers    []RegistrarLookupAnswer `json:"answers"`
}

// NewRegistrarLookup validates a lookup (INV-08): a positive IANA ID, the
// time it was made, and exactly one answer per service, put in the order of
// RegistrarLookupSources. Each answer is taken through
// NewRegistrarLookupAnswer.
func NewRegistrarLookup(gurID int, domain string, at time.Time, answers []RegistrarLookupAnswer) (*RegistrarLookup, error) {
	if gurID <= 0 || at.IsZero() {
		return nil, fmt.Errorf("%w: a registrar lookup needs an IANA ID and the time it was made", ErrReferenceEntryInvalid)
	}
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain != "" {
		name, err := NormalizeReferenceDomainName(domain)
		if err != nil {
			return nil, err
		}
		domain = name
	}
	l := &RegistrarLookup{GurID: gurID, Domain: domain, LookedUpAt: at.UTC()}
	for _, source := range RegistrarLookupSources() {
		found := 0
		for _, a := range answers {
			if a.Source != source {
				continue
			}
			found++
			answer, err := NewRegistrarLookupAnswer(gurID, a)
			if err != nil {
				return nil, err
			}
			l.Answers = append(l.Answers, answer)
		}
		if found != 1 {
			return nil, fmt.Errorf("%w: a registrar lookup has one answer from %s, not %d", ErrReferenceEntryInvalid, source, found)
		}
	}
	if len(answers) != len(l.Answers) {
		return nil, fmt.Errorf("%w: a registrar lookup has an answer from a service it does not ask", ErrReferenceEntryInvalid)
	}
	return l, nil
}

// Answer returns the lookup's answer from one service, nil when it has
// none.
func (l *RegistrarLookup) Answer(source string) *RegistrarLookupAnswer {
	if l == nil {
		return nil
	}
	for i := range l.Answers {
		if l.Answers[i].Source == source {
			return &l.Answers[i]
		}
	}
	return nil
}

// Complete reports whether every service either answered or had nothing to
// be asked when the lookup was made: no answer failed, and none is kept
// from an earlier lookup because the service failed this time.
func (l *RegistrarLookup) Complete() bool {
	for _, a := range l.Answers {
		if a.Outcome == RegistrarLookupFailed || a.Kept {
			return false
		}
	}
	return true
}

// DueAt is when the registrar may be looked up again. A complete lookup
// stands for interval; one a service failed is due after
// RegistrarLookupSpacing. force asks for a lookup that is not due, and
// still waits out the spacing: nothing looks a registrar up twice within
// it.
func (l *RegistrarLookup) DueAt(interval time.Duration, force bool) time.Time {
	if interval < MinRegistrarLookupInterval {
		interval = DefaultRegistrarLookupInterval
	}
	if force || !l.Complete() {
		interval = RegistrarLookupSpacing
	}
	return l.LookedUpAt.Add(interval)
}

// Keeping carries over from the lookup stored before what this one failed
// to get: where a service failed now and had answered then, the earlier
// answer stands, marked as kept and with the time it was given. A failure
// does not erase what was known, and does not pass for an answer either:
// a lookup with a kept answer is not complete, and is due again as soon as
// one a service failed.
func (l *RegistrarLookup) Keeping(previous *RegistrarLookup) *RegistrarLookup {
	if previous == nil || previous.GurID != l.GurID {
		return l
	}
	for i, a := range l.Answers {
		if a.Outcome != RegistrarLookupFailed {
			continue
		}
		if was := previous.Answer(a.Source); was != nil && was.Outcome == RegistrarLookupAnswered {
			kept := *was
			kept.Kept = true
			kept.Detail = "kept from an earlier lookup; asking again failed: " + a.Detail
			if len(kept.Detail) > registrarLookupDetailMax {
				kept.Detail = kept.Detail[:registrarLookupDetailMax]
			}
			l.Answers[i] = kept
		}
	}
	return l
}

// RegistrarLookupDomains is the names to try as a registrar's own domain,
// from its website: the host without a leading "www.", then that name's
// parents down to two labels, RegistrarLookupDomainsMax at most. The Public
// Suffix List is not consulted: a registry answers "not found" for a name
// that is not a registration, and the next one is tried. Empty when the
// website is not an http or https URL with a host name.
func RegistrarLookupDomains(website string) []string {
	website = strings.TrimSpace(website)
	if website != "" && !strings.Contains(website, "://") {
		// WHOIS writes a bare host: www.gandi.net.
		website = "https://" + website
	}
	u, err := url.Parse(website)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return nil
	}
	host, err := NormalizeReferenceDomainName(strings.TrimPrefix(strings.ToLower(u.Hostname()), "www."))
	if err != nil || net.ParseIP(host) != nil {
		return nil
	}
	labels := strings.Split(host, ".")
	var names []string
	for len(labels) >= 2 && len(names) < RegistrarLookupDomainsMax {
		names = append(names, strings.Join(labels, "."))
		labels = labels[1:]
	}
	return names
}

// RegistrarLookupRDAPURL is the address of a domain's record at an RDAP
// service: base, as IANA publishes it, with /domain/<name> added. The
// worker asks addresses that IANA's files name and nobody here chose, so an
// address is refused with ErrRegistrarLookupAddress unless it is https, on
// the default port, without userinfo, and on a host name that is not an IP
// address, a single label or a name of a private network. Whether the name
// resolves to a public address is for whatever connects to check.
func RegistrarLookupRDAPURL(base, domain string) (string, error) {
	name, err := NormalizeReferenceDomainName(domain)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" && u.Port() != "443" {
		return "", fmt.Errorf("%w: an RDAP service is asked over https on its default port", ErrRegistrarLookupAddress)
	}
	if err := RegistrarLookupHost(u.Hostname()); err != nil {
		return "", err
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/domain/" + name
	u.RawPath, u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = "", "", false, "", ""
	return u.String(), nil
}

// RegistrarLookupHost refuses a host a lookup may not ask: an IP address, a
// name of one label, or a name under a suffix kept for private use.
func RegistrarLookupHost(host string) error {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if host == "" || net.ParseIP(host) != nil || !strings.Contains(host, ".") {
		return fmt.Errorf("%w: %q is not a public host name", ErrRegistrarLookupAddress, host)
	}
	for _, suffix := range []string{".localhost", ".local", ".internal", ".lan", ".home", ".corp", ".test", ".invalid", ".example", ".arpa"} {
		if strings.HasSuffix(host, suffix) {
			return fmt.Errorf("%w: %q is not a public host name", ErrRegistrarLookupAddress, host)
		}
	}
	return nil
}

// RegistrarWHOISQuery is the line that asks a registry's WHOIS service for
// its record of a registrar, by name. The name is IANA's, written into a
// line of a text protocol: a name with a control character, or longer than
// any registrar's, is refused with ErrReferenceEntryInvalid.
func RegistrarWHOISQuery(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || len(name) > registrarWHOISNameMax {
		return "", fmt.Errorf("%w: a registrar's name is asked for in 1 to %d characters", ErrReferenceEntryInvalid, registrarWHOISNameMax)
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("%w: a registrar's name has no control characters", ErrReferenceEntryInvalid)
		}
	}
	return "registrar " + name, nil
}

// SameRegistrarName reports whether two spellings are one registrar's name:
// equal once case, spacing and the punctuation around a company form
// ("Gandi SAS", "GANDI S.A.S.", "Example, Inc.") are set aside.
func SameRegistrarName(a, b string) bool {
	fold := func(s string) string {
		return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
			if r == '.' || r == ',' {
				return -1
			}
			return r
		}, strings.ToLower(s))), " ")
	}
	return fold(a) != "" && fold(a) == fold(b)
}
