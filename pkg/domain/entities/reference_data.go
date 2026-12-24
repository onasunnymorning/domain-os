package entities

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"golang.org/x/net/idna"
)

// Ecosystem reference data (ADR 0027): what ICANN and IANA publish about
// TLDs and their operators, kept as a read-only copy beside the registry's
// own data. It suggests and never decides: nothing here is read on a
// protocol path, and nothing is applied without an administrator accepting
// it.

// The sources. A source's name keys its row in reference_sets, its outcome
// in a refresh and its facts in a lookup.
const (
	// ReferenceSourceICANNGTLDs is ICANN's gtlds.json: every gTLD with a
	// Registry Agreement, past or present.
	ReferenceSourceICANNGTLDs = "icann-gtlds"
)

// ReferenceSources lists every source this version knows, in the order a
// refresh fetches them and a status reports them.
func ReferenceSources() []string {
	return []string{ReferenceSourceICANNGTLDs, ReferenceSourceIANATLDs, ReferenceSourceIANARDAPBootstrap, ReferenceSourceIANARDAP, ReferenceSourceICANNGTLDApplications, ReferenceSourcePublicSuffixList, ReferenceSourceIANARegistrars, ReferenceSourceICANNRegistrars, ReferenceSourceICANNSpec5}
}

var (
	ErrReferenceSourceUnknown  = errors.New("unknown reference data source")
	ErrReferenceSourceDisabled = errors.New("the reference data source is disabled for this installation")
	ErrReferenceFetch          = errors.New("reference data fetch failed")
	ErrReferenceResponseLarge  = errors.New("reference data response larger than the configured limit")
	// ErrReferenceNotFound is a publisher's answer that it has nothing at
	// the address asked for (HTTP 404). It comes wrapped with
	// ErrReferenceFetch.
	ErrReferenceNotFound       = errors.New("the reference data source has nothing at that address")
	ErrReferenceMalformed      = errors.New("malformed reference data")
	ErrReferenceEntryInvalid   = errors.New("invalid reference data entry")
	ErrReferenceEntriesRejects = errors.New("too many reference data entries rejected")
	// ErrReferenceNotModified is a publisher's answer that what it has is
	// what was fetched before (HTTP 304).
	ErrReferenceNotModified = errors.New("the reference data source has not changed")
	// ErrReferenceStale is a repository's answer that a fetched set does not
	// supersede the stored one; only the fetch time was recorded.
	ErrReferenceStale = errors.New("the reference data set does not supersede the one stored")
	// ErrReferenceShrunk is a repository's refusal to replace a stored list
	// with a fetched one that is empty or much shorter: nothing was
	// written (INV-05).
	ErrReferenceShrunk = errors.New("the fetched list is empty or much shorter than the one stored")
)

// ReferenceMaxShrinkPercent is how much shorter than the stored list a
// fetched list may be and still replace it without being forced. The IANA
// registrar list and the Spec 5 labels only grow or lose a handful of
// entries between fetches; a list a tenth shorter is far likelier to be a
// truncated or wrong file than a real change.
const ReferenceMaxShrinkPercent = 10

// CheckReferenceReplacement decides whether a fetched list of fetched
// entries may replace a stored list of stored entries. An empty list never
// may: it would replace everything with nothing. A first load (nothing
// stored) always may. Otherwise a list more than ReferenceMaxShrinkPercent
// shorter is refused unless allowShrink says an operator has looked at it.
// A refusal is ErrReferenceShrunk.
func CheckReferenceReplacement(stored, fetched int, allowShrink bool) error {
	if fetched <= 0 {
		return fmt.Errorf("%w: the fetched list is empty", ErrReferenceShrunk)
	}
	if stored <= 0 || allowShrink {
		return nil
	}
	if fetched*100 < stored*(100-ReferenceMaxShrinkPercent) {
		return fmt.Errorf("%w: %d entries fetched, %d stored", ErrReferenceShrunk, fetched, stored)
	}
	return nil
}

// ReferenceSetStatus is one source's freshness: when the publisher generated
// what is stored, when this installation last fetched it, from where, and
// how many entries it holds.
type ReferenceSetStatus struct {
	Source      string    `json:"source"`
	GeneratedAt time.Time `json:"generatedAt"`
	// FetchedAt is when this installation last fetched the source, whether
	// or not that fetch brought a new generation.
	FetchedAt time.Time `json:"fetchedAt"`
	URL       string    `json:"url"`
	Entries   int       `json:"entries"`
	// Rejected counts the entries of the fetched file left out of the
	// stored set.
	Rejected int `json:"rejected,omitempty"`
	// ETag is the validator the publisher's server gave with what is stored,
	// for the sources fetched with one. It is sent back to that server and
	// to nobody else.
	ETag string `json:"-"`
}

// Supersedes reports whether a fetched set should replace the stored one:
// there is none, or the publisher generated the fetched one later. The same
// generation fetched again does not, and an older one never replaces a
// newer one.
func (s ReferenceSetStatus) Supersedes(stored *ReferenceSetStatus) bool {
	return stored == nil || s.GeneratedAt.After(stored.GeneratedAt)
}

// ReferenceSourceStatus is a source with what is stored of it; Stored is nil
// for a source never fetched. Enabled is false when the installation turned
// the source off (ADR 0027 decision 6). Uploaded is true for a source an
// administrator uploads instead of the registry fetching it (decision 7);
// such a source is always enabled, and its stored times are the upload's.
type ReferenceSourceStatus struct {
	Source   string              `json:"source"`
	Enabled  bool                `json:"enabled"`
	Uploaded bool                `json:"uploaded,omitempty"`
	Stored   *ReferenceSetStatus `json:"stored"`
}

// GTLDContract is one entry of ICANN's gtlds.json: a gTLD and the Registry
// Agreement behind it. An agreement that was terminated stays listed, with
// no operator.
type GTLDContract struct {
	// Name is the TLD as an A-label, lower-case, without a dot.
	Name string `json:"name"`
	// ULabel is the Unicode form of an IDN TLD, empty otherwise.
	ULabel string `json:"uLabel,omitempty"`
	// RegistryOperator is the contracted party's name as ICANN writes it;
	// empty for a terminated agreement.
	RegistryOperator string `json:"registryOperator,omitempty"`
	// OperatorCountryCode is published empty for every entry today; it is
	// kept only when it is a two-letter code.
	OperatorCountryCode string `json:"operatorCountryCode,omitempty"`
	// ApplicationID is the 2012 round application the TLD came from; empty
	// for a legacy gTLD.
	ApplicationID      string     `json:"applicationId,omitempty"`
	ContractSignedOn   *time.Time `json:"contractSignedOn,omitempty"`
	DelegatedOn        *time.Time `json:"delegatedOn,omitempty"`
	RemovedOn          *time.Time `json:"removedOn,omitempty"`
	ContractTerminated bool       `json:"contractTerminated"`
	// Specification13 is true for a brand TLD (.BRAND, Specification 13 of
	// the Registry Agreement); nil where ICANN does not say (a terminated
	// agreement).
	Specification13 *bool `json:"specification13,omitempty"`
	// ThirdOrLowerLevelRegistration is true where the registry registers
	// names below the second level; nil where ICANN does not say.
	ThirdOrLowerLevelRegistration *bool `json:"thirdOrLowerLevelRegistration,omitempty"`
}

// NewGTLDContract validates and normalises an entry (INV-08): the name is
// required and must be one DNS label; text is trimmed; an IDN name with no
// U-label gets the one its A-label decodes to; a country code that is not
// two letters is dropped, not refused.
func NewGTLDContract(c GTLDContract) (*GTLDContract, error) {
	name, err := NormalizeReferenceTLDName(c.Name)
	if err != nil {
		return nil, err
	}
	c.Name = name
	c.ULabel = strings.TrimSpace(c.ULabel)
	if c.ULabel == "" && strings.HasPrefix(name, "xn--") {
		if u, err := idna.ToUnicode(name); err == nil && u != name {
			c.ULabel = u
		}
	}
	c.RegistryOperator = strings.TrimSpace(c.RegistryOperator)
	c.OperatorCountryCode = strings.ToUpper(strings.TrimSpace(c.OperatorCountryCode))
	if len(c.OperatorCountryCode) != 2 {
		// ICANN publishes the field empty today, so its form is not known.
		// Whatever is not a two-letter code is left out; the entry stands.
		c.OperatorCountryCode = ""
	}
	c.ApplicationID = strings.TrimSpace(c.ApplicationID)
	if len(c.RegistryOperator) > 255 || len(c.ApplicationID) > 32 || len(c.ULabel) > 255 {
		return nil, fmt.Errorf("%w: %s: a field is longer than this registry stores", ErrReferenceEntryInvalid, name)
	}
	return &c, nil
}

// Active reports whether the agreement is in force and the TLD is in the
// root: not terminated, delegated and not removed.
func (c GTLDContract) Active() bool {
	return !c.ContractTerminated && c.DelegatedOn != nil && c.RemovedOn == nil
}

// NormalizeReferenceTLDName turns what a caller or a publisher wrote for a
// TLD into the A-label the reference tables are keyed by: trimmed, without
// a leading or trailing dot, lower-case, and converted from Unicode when it
// is an IDN. It refuses anything that is not one DNS label.
func NormalizeReferenceTLDName(raw string) (string, error) {
	name := strings.ToLower(strings.Trim(strings.TrimSpace(raw), "."))
	if name == "" {
		return "", fmt.Errorf("%w: empty TLD name", ErrReferenceEntryInvalid)
	}
	if strings.Contains(name, ".") {
		return "", fmt.Errorf("%w: %q is not a top-level domain", ErrReferenceEntryInvalid, raw)
	}
	ascii, err := idna.Lookup.ToASCII(name)
	if err != nil {
		return "", fmt.Errorf("%w: %q: %w", ErrReferenceEntryInvalid, raw, err)
	}
	if len(ascii) > 63 {
		return "", fmt.Errorf("%w: %q is longer than a DNS label", ErrReferenceEntryInvalid, raw)
	}
	return ascii, nil
}

// GTLDContractSet is gtlds.json as fetched: the entries, when ICANN
// generated the file, and where and when it was fetched.
type GTLDContractSet struct {
	Contracts   []GTLDContract
	GeneratedAt time.Time
	FetchedAt   time.Time
	URL         string
	// Rejected counts the entries left out because they were not valid.
	Rejected int
}

// NewGTLDContractSet builds the set from entries already validated. It
// refuses a file with no generation time, one with no entries, one that
// lost more entries than it kept, and one that names a TLD twice. The entries are sorted by name.
func NewGTLDContractSet(contracts []GTLDContract, rejected int, generatedAt time.Time, url string, now time.Time) (*GTLDContractSet, error) {
	if generatedAt.IsZero() {
		return nil, fmt.Errorf("%w: gtlds.json has no updatedOn", ErrReferenceMalformed)
	}
	if len(contracts) == 0 {
		// An empty file would replace everything stored with nothing.
		return nil, fmt.Errorf("%w: gtlds.json lists no gTLD", ErrReferenceMalformed)
	}
	if rejected > len(contracts) {
		return nil, fmt.Errorf("%w: %d rejected, %d kept", ErrReferenceEntriesRejects, rejected, len(contracts))
	}
	sorted := make([]GTLDContract, len(contracts))
	copy(sorted, contracts)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	for i := 1; i < len(sorted); i++ {
		if sorted[i].Name == sorted[i-1].Name {
			return nil, fmt.Errorf("%w: %s is listed twice", ErrReferenceMalformed, sorted[i].Name)
		}
	}
	return &GTLDContractSet{Contracts: sorted, GeneratedAt: generatedAt.UTC(), FetchedAt: now.UTC(), URL: url, Rejected: rejected}, nil
}

// Status is the set's freshness as it would be stored.
func (s *GTLDContractSet) Status() ReferenceSetStatus {
	return ReferenceSetStatus{Source: ReferenceSourceICANNGTLDs, GeneratedAt: s.GeneratedAt, FetchedAt: s.FetchedAt, URL: s.URL, Entries: len(s.Contracts), Rejected: s.Rejected}
}

// TLDReference is everything the reference sources say about one TLD, each
// fact beside the freshness of the source it came from (ADR 0027 decision
// 3). A source that does not list the TLD leaves its fact nil; a source
// never fetched leaves its status nil too, which is how a caller tells "not
// a contracted gTLD" from "not known yet".
type TLDReference struct {
	// Name is the name looked up, as an A-label: a TLD, or a zone below one
	// (co.uk), about which only the Public Suffix List says anything.
	Name string `json:"name"`
	// GTLDContract is the entry of ICANN's gtlds.json, nil when the TLD is
	// not listed there.
	GTLDContract *GTLDContract `json:"gtldContract"`
	// ICANNGTLDs is the freshness of gtlds.json, nil when never fetched.
	ICANNGTLDs *ReferenceSetStatus `json:"icannGtlds"`
	// RootTLD is what IANA publishes about the TLD, nil when it is not in
	// the root list. Its RDAP base URL and its record each come from their
	// own source, below; the record also carries its own fetch time.
	RootTLD *RootTLD `json:"rootTld"`
	// IANATLDs is the freshness of the root list, nil when never fetched.
	IANATLDs *ReferenceSetStatus `json:"ianaTlds"`
	// IANARDAPBootstrap is the freshness of the RDAP bootstrap file.
	IANARDAPBootstrap *ReferenceSetStatus `json:"ianaRdapBootstrap"`
	// IANARDAP is the last walk of IANA's RDAP service: when it finished
	// and how many TLDs have a record.
	IANARDAP *ReferenceSetStatus `json:"ianaRdap"`
	// GTLDApplications are the 2026 round applications for the string,
	// whatever their status (each carries its own): withdrawn and
	// deactivated ones are history, and only an active one may feed a
	// suggestion. Nil when the applications were never uploaded, empty when
	// nobody applied for the string.
	GTLDApplications []GTLDApplication `json:"gtldApplications"`
	// ICANNGTLDApplications is the freshness of the uploaded applications,
	// nil when never uploaded. Its times are the upload's.
	ICANNGTLDApplications *ReferenceSetStatus `json:"icannGtldApplications"`
	// PublicSuffix is what the Public Suffix List says about the name:
	// whether it is listed, by which rule, and for a top-level domain the
	// second-level zones listed under it. Nil when the list was never
	// fetched. The list is a community list, not an authority (ADR 0027
	// decision 9), and it is the one source that also answers for a name
	// that is not top-level, such as co.uk.
	PublicSuffix *PublicSuffixFacts `json:"publicSuffix"`
	// PublicSuffixList is the freshness of the Public Suffix List, nil when
	// never fetched.
	PublicSuffixList *ReferenceSetStatus `json:"publicSuffixList"`
	// SuggestedType is the TLD type the sources suggest (SuggestTLDType),
	// empty when they suggest none. A suggestion: the administrator decides.
	SuggestedType TLDType `json:"suggestedType,omitempty"`
}

// ReferenceOperator is an organisation the reference sources know as an
// operator of TLDs, or as one that has applied to become one. Contracted
// says which: true for a party holding a Registry Agreement in force
// (ICANN's gtlds.json), false for one known only as an applicant of the
// 2026 round, which operates nothing yet.
type ReferenceOperator struct {
	Name string `json:"name"`
	// Contracted is true when the organisation holds a Registry Agreement
	// in force; an applicant that holds none is not a contracted operator.
	Contracted bool `json:"contracted"`
	// TLDs are the operator's contracted gTLDs, by name.
	TLDs []GTLDContract `json:"tlds"`
	// Applications are the organisation's active applications of the 2026
	// round, by string. Applications that were withdrawn or deactivated are
	// not counted here.
	Applications []ReferenceOperatorApplication `json:"applications"`
}
