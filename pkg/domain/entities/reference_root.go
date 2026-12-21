package entities

import (
	"encoding/hex"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"golang.org/x/net/idna"
)

// IANA's root data (ADR 0027): every delegated TLD, ccTLDs included, which
// have no ICANN contract and so no entry in gtlds.json. Three files feed one
// table, reference_root_tlds, and each keeps its own freshness.

const (
	// ReferenceSourceIANATLDs is IANA's tlds-alpha-by-domain.txt: every TLD
	// delegated in the root zone.
	ReferenceSourceIANATLDs = "iana-tlds"
	// ReferenceSourceIANARDAPBootstrap is IANA's RDAP bootstrap file for
	// domains (RFC 9224): the RDAP service of each TLD that has one.
	ReferenceSourceIANARDAPBootstrap = "iana-rdap-bootstrap"
	// ReferenceSourceIANARDAP is IANA's own RDAP service for the root: one
	// record per TLD, with its manager, contacts, name servers and DS
	// records. It has no file, so it is walked one TLD at a time.
	ReferenceSourceIANARDAP = "iana-rdap"
)

// ReferenceSourceWalked reports whether a source is fetched one entry at a
// time by the worker's walk instead of as one file. A walk takes too long
// for a request, so a refresh on request leaves such a source to the worker.
func ReferenceSourceWalked(source string) bool {
	return source == ReferenceSourceIANARDAP
}

// What a root record may hold. A record past these is refused whole: the
// publisher's format has changed, or the answer is not what was asked for.
const (
	rootTextMax        = 255
	rootNameserversMax = 32
	rootDSRecordsMax   = 16
	rootDigestMax      = 128 // hex characters; SHA-512 is the longest in use
)

// RootTLD is what IANA publishes about one TLD in the root zone.
type RootTLD struct {
	// Name is the TLD as an A-label, lower-case, without a dot.
	Name string `json:"name"`
	// ULabel is the Unicode form of an IDN TLD, empty otherwise.
	ULabel string `json:"uLabel,omitempty"`
	// RDAPBaseURL is the TLD's RDAP service according to the bootstrap
	// file; empty when the file lists none (many ccTLDs).
	RDAPBaseURL string `json:"rdapBaseUrl,omitempty"`
	// Record is IANA's RDAP record of the TLD, nil until the walk has
	// fetched it.
	Record *RootTLDRecord `json:"record"`
}

// NewRootTLD validates a name of the root list (INV-08): one DNS label, as
// an A-label. An IDN gets the U-label its A-label decodes to.
func NewRootTLD(name string) (*RootTLD, error) {
	label, err := NormalizeReferenceTLDName(name)
	if err != nil {
		return nil, err
	}
	t := &RootTLD{Name: label}
	if strings.HasPrefix(label, "xn--") {
		if u, err := idna.ToUnicode(label); err == nil && u != label {
			t.ULabel = u
		}
	}
	return t, nil
}

// RootTLDContact is a contact of a TLD as IANA records it. It is a contact
// for the TLD, which is often the back-end provider's and not the
// operator's, so it is only ever offered as a suggestion that shows the
// organisation (ADR 0027).
type RootTLDContact struct {
	// Name is the contact's name, usually a role ("Managing Director").
	Name         string `json:"name,omitempty"`
	Organisation string `json:"organisation,omitempty"`
	Email        string `json:"email,omitempty"`
	Phone        string `json:"phone,omitempty"`
}

func (c RootTLDContact) empty() bool { return c == RootTLDContact{} }

// RootDSRecord is a DS record of a TLD in the root zone.
type RootDSRecord struct {
	KeyTag     int    `json:"keyTag"`
	Algorithm  int    `json:"algorithm"`
	DigestType int    `json:"digestType"`
	Digest     string `json:"digest"`
}

// RootTLDRecord is IANA's RDAP record of one TLD.
type RootTLDRecord struct {
	// Name is the TLD as an A-label.
	Name string `json:"name"`
	// Manager is the organisation the TLD is delegated to (the RDAP
	// registrant).
	Manager        string          `json:"manager,omitempty"`
	Administrative *RootTLDContact `json:"administrative,omitempty"`
	Technical      *RootTLDContact `json:"technical,omitempty"`
	Nameservers    []string        `json:"nameservers"`
	DSRecords      []RootDSRecord  `json:"dsRecords"`
	RegisteredOn   *time.Time      `json:"registeredOn,omitempty"`
	// RegistryURL is the registry's own site ("Registration URL").
	RegistryURL string `json:"registryUrl,omitempty"`
	// FetchedAt is when this record was fetched; each TLD's record has its
	// own age.
	FetchedAt time.Time `json:"fetchedAt"`
}

// NewRootTLDRecord validates and normalises one RDAP record (INV-08). The
// name and the fetch time are required. Text is trimmed; name servers are
// lower-cased, without a trailing dot, sorted and listed once. What is
// optional and not in the expected form (an email with no @, a URL that is
// not http or https, a text longer than this registry stores, a contact
// with nothing in it) is left out; a record with a list larger than this
// registry stores, or with a DS record that cannot be one, is refused.
func NewRootTLDRecord(r RootTLDRecord) (*RootTLDRecord, error) {
	name, err := NormalizeReferenceTLDName(r.Name)
	if err != nil {
		return nil, err
	}
	refuse := func(why string) (*RootTLDRecord, error) {
		return nil, fmt.Errorf("%w: %s: %s", ErrReferenceEntryInvalid, name, why)
	}
	if r.FetchedAt.IsZero() {
		return refuse("no fetch time")
	}
	r.Name = name
	r.FetchedAt = r.FetchedAt.UTC()
	r.Manager = strings.TrimSpace(r.Manager)
	r.RegistryURL = referenceWebURL(r.RegistryURL)
	r.Administrative = normalizeRootContact(r.Administrative)
	r.Technical = normalizeRootContact(r.Technical)
	r.Manager = rootText(r.Manager)
	r.RegistryURL = rootText(r.RegistryURL)

	seen := make(map[string]bool, len(r.Nameservers))
	nameservers := make([]string, 0, len(r.Nameservers))
	for _, ns := range r.Nameservers {
		ns = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(ns), "."))
		if ns == "" || seen[ns] {
			continue
		}
		if len(ns) > 253 || strings.ContainsAny(ns, " \t/") {
			return refuse(fmt.Sprintf("name server %q is not a host name", ns))
		}
		seen[ns] = true
		nameservers = append(nameservers, ns)
	}
	if len(nameservers) > rootNameserversMax {
		return refuse("more name servers than this registry stores")
	}
	sort.Strings(nameservers)
	r.Nameservers = nameservers

	if len(r.DSRecords) > rootDSRecordsMax {
		return refuse("more DS records than this registry stores")
	}
	ds := make([]RootDSRecord, 0, len(r.DSRecords))
	for _, d := range r.DSRecords {
		d.Digest = strings.ToUpper(strings.TrimSpace(d.Digest))
		if _, err := hex.DecodeString(d.Digest); err != nil || d.Digest == "" || len(d.Digest) > rootDigestMax {
			return refuse("a DS digest is not hexadecimal")
		}
		if d.KeyTag < 0 || d.KeyTag > 65535 || d.Algorithm < 0 || d.Algorithm > 255 || d.DigestType < 0 || d.DigestType > 255 {
			return refuse("a DS record is out of range")
		}
		ds = append(ds, d)
	}
	r.DSRecords = ds
	if r.RegisteredOn != nil {
		t := r.RegisteredOn.UTC()
		r.RegisteredOn = &t
	}
	return &r, nil
}

// rootText is an optional text of a record, left out when it is longer than
// this registry stores: one over-long field must not cost the TLD its whole
// record.
func rootText(text string) string {
	if len(text) > rootTextMax {
		return ""
	}
	return text
}

// normalizeRootContact trims a contact, drops an email that cannot be one,
// and returns nil for a contact with nothing left in it.
func normalizeRootContact(c *RootTLDContact) *RootTLDContact {
	if c == nil {
		return nil
	}
	out := RootTLDContact{
		Name:         rootText(strings.TrimSpace(c.Name)),
		Organisation: rootText(strings.TrimSpace(c.Organisation)),
		Email:        rootText(strings.TrimSpace(c.Email)),
		Phone:        rootText(strings.TrimSpace(c.Phone)),
	}
	if at := strings.Index(out.Email, "@"); at <= 0 || at == len(out.Email)-1 || strings.ContainsAny(out.Email, " \t\r\n") {
		out.Email = ""
	}
	if out.empty() {
		return nil
	}
	return &out
}

// referenceWebURL is a URL a publisher gave, kept only when it is an http
// or https URL with a host and no userinfo; anything else is empty. What it
// returns may be shown as a link.
func referenceWebURL(raw string) string {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return ""
	}
	return raw
}

// RootTLDList is tlds-alpha-by-domain.txt as fetched: the delegated TLDs,
// when IANA generated the list, and where and when it was fetched.
type RootTLDList struct {
	TLDs        []RootTLD
	GeneratedAt time.Time
	FetchedAt   time.Time
	URL         string
	// Rejected counts the lines left out because they were not a TLD.
	Rejected int
}

// NewRootTLDList builds the list from names already validated. It refuses a
// list with no generation time, an empty one, one that lost more lines than
// it kept, and one that names a TLD twice. The TLDs are sorted by name.
func NewRootTLDList(tlds []RootTLD, rejected int, generatedAt time.Time, url string, now time.Time) (*RootTLDList, error) {
	const file = "tlds-alpha-by-domain.txt"
	if err := checkReferenceSet(file, len(tlds), rejected, generatedAt); err != nil {
		return nil, err
	}
	sorted := make([]RootTLD, len(tlds))
	copy(sorted, tlds)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	for i := 1; i < len(sorted); i++ {
		if sorted[i].Name == sorted[i-1].Name {
			return nil, fmt.Errorf("%w: %s: %s is listed twice", ErrReferenceMalformed, file, sorted[i].Name)
		}
	}
	return &RootTLDList{TLDs: sorted, GeneratedAt: generatedAt.UTC(), FetchedAt: now.UTC(), URL: url, Rejected: rejected}, nil
}

// Status is the list's freshness as it would be stored.
func (l *RootTLDList) Status() ReferenceSetStatus {
	return ReferenceSetStatus{Source: ReferenceSourceIANATLDs, GeneratedAt: l.GeneratedAt, FetchedAt: l.FetchedAt, URL: l.URL, Entries: len(l.TLDs), Rejected: l.Rejected}
}

// RDAPService is one TLD's RDAP service in the bootstrap file.
type RDAPService struct {
	// Name is the TLD as an A-label.
	Name    string
	BaseURL string
}

// NewRDAPService validates one TLD's entry of the bootstrap file (INV-08):
// the name is one DNS label and the URL is an http or https URL (a few
// ccTLDs still publish http).
func NewRDAPService(name, baseURL string) (*RDAPService, error) {
	label, err := NormalizeReferenceTLDName(name)
	if err != nil {
		return nil, err
	}
	base := referenceWebURL(baseURL)
	if base == "" || len(base) > rootTextMax {
		return nil, fmt.Errorf("%w: %s: %q is not an RDAP base URL", ErrReferenceEntryInvalid, label, baseURL)
	}
	return &RDAPService{Name: label, BaseURL: base}, nil
}

// RDAPBootstrap is the RDAP bootstrap file for domains as fetched.
type RDAPBootstrap struct {
	Services    []RDAPService
	GeneratedAt time.Time
	FetchedAt   time.Time
	URL         string
	// Rejected counts the entries left out because they were not valid.
	Rejected int
}

// NewRDAPBootstrap builds the bootstrap set from entries already validated,
// with the refusals of NewRootTLDList. The entries are sorted by name.
func NewRDAPBootstrap(services []RDAPService, rejected int, generatedAt time.Time, url string, now time.Time) (*RDAPBootstrap, error) {
	const file = "the RDAP bootstrap file"
	if err := checkReferenceSet(file, len(services), rejected, generatedAt); err != nil {
		return nil, err
	}
	sorted := make([]RDAPService, len(services))
	copy(sorted, services)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	for i := 1; i < len(sorted); i++ {
		if sorted[i].Name == sorted[i-1].Name {
			return nil, fmt.Errorf("%w: %s: %s is listed twice", ErrReferenceMalformed, file, sorted[i].Name)
		}
	}
	return &RDAPBootstrap{Services: sorted, GeneratedAt: generatedAt.UTC(), FetchedAt: now.UTC(), URL: url, Rejected: rejected}, nil
}

// Status is the bootstrap file's freshness as it would be stored.
func (b *RDAPBootstrap) Status() ReferenceSetStatus {
	return ReferenceSetStatus{Source: ReferenceSourceIANARDAPBootstrap, GeneratedAt: b.GeneratedAt, FetchedAt: b.FetchedAt, URL: b.URL, Entries: len(b.Services), Rejected: b.Rejected}
}

// checkReferenceSet is what every fetched file must pass before it may
// replace a stored one: a generation time, at least one entry (an empty
// file would replace everything stored with nothing), and more entries
// kept than lost.
func checkReferenceSet(file string, kept, rejected int, generatedAt time.Time) error {
	if generatedAt.IsZero() {
		return fmt.Errorf("%w: %s has no generation time", ErrReferenceMalformed, file)
	}
	if kept == 0 {
		return fmt.Errorf("%w: %s lists nothing", ErrReferenceMalformed, file)
	}
	if rejected > kept {
		return fmt.Errorf("%w: %s: %d rejected, %d kept", ErrReferenceEntriesRejects, file, rejected, kept)
	}
	return nil
}

// SuggestTLDType is the type the reference sources suggest for the TLD, or
// empty when they suggest none. A TLD with a Registry Agreement is generic.
// A TLD in the root that has none, and is two letters or an IDN, is a
// country-code TLD: that is what tells an IDN ccTLD such as xn--p1ai from a
// gTLD, which the length of the name cannot. Without gtlds.json nothing is
// known to have no agreement, so nothing is suggested.
func (r TLDReference) SuggestTLDType() TLDType {
	switch {
	case r.GTLDContract != nil:
		return TLDTypeGTLD
	case r.RootTLD != nil && r.ICANNGTLDs != nil && (len(r.Name) == 2 || strings.HasPrefix(r.Name, "xn--")):
		return TLDTypeCCTLD
	default:
		return ""
	}
}
