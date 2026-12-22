package entities

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Explore's public read surface (ADR 0029, "The public read service"): what
// a search is, which applications a search finds, how an organisation is
// addressed, and which month a selection of TLDs can be compared for. The
// numbers themselves are NewExploreComparison's and nothing here calculates
// one.

const (
	// ExploreSearchMinRunes and ExploreSearchMaxRunes bound a search. One
	// character is enough only for an IANA ID.
	ExploreSearchMinRunes = 2
	ExploreSearchMaxRunes = 64
	// ExploreSearchGroupMax is how many results a search returns per group.
	ExploreSearchGroupMax = 10
	// ExploreListMax bounds every other list Explore returns: an
	// organisation's applications and TLDs, a registrar's TLDs, the
	// applications for one string. No answer is the whole of a dataset
	// (ADR 0029, D3).
	ExploreListMax = 200
	// ExploreRelatedMax bounds the applications a registrar's page relates
	// it to.
	ExploreRelatedMax = 20
	// ExploreLeadingRegistrars is how many registrars a TLD's page shows.
	ExploreLeadingRegistrars = 10

	// GTLDApplicationStatusDeactivated is the status of an application
	// ICANN deactivated: mostly replacement strings that were not chosen.
	GTLDApplicationStatusDeactivated = "Deactivated"
	// GTLDApplicationTypeReplacement is the type of an application for a
	// replacement string.
	GTLDApplicationTypeReplacement = "Replacement String"
)

var (
	// ErrExploreNotFound: Explore has no application, TLD, organisation or
	// registrar by that identifier.
	ErrExploreNotFound = errors.New("not found in Explore")
	// ErrExploreSearchInvalid refuses a search that is empty, too short,
	// too long or holds control characters. Its message never carries the
	// text searched for.
	ErrExploreSearchInvalid = errors.New("invalid Explore search")
)

// ExploreSearchable reports whether a search finds the application (ADR
// 0029, D8): a deactivated application and an application for a
// replacement string are left out of every search and list, and are
// reachable by their application ID only.
func (a GTLDApplication) ExploreSearchable() bool {
	return !strings.EqualFold(a.Status, GTLDApplicationStatusDeactivated) && !strings.EqualFold(a.Type, GTLDApplicationTypeReplacement)
}

// ExploreSearch is a search as Explore reads it: the text to match names
// against, and what the text could be an exact identifier of. The order in
// which the identifiers are tried is the service's; what the text may be
// is decided here.
type ExploreSearch struct {
	// Text is the search in lower case, trimmed, without a leading dot.
	Text string
	// ApplicationID is the text as an application ID is written, in upper
	// case; empty when the text cannot be one.
	ApplicationID string
	// IANAID is the text as an IANA ID; 0 when it is not a positive number.
	IANAID int
	// Label is the text as a TLD's A-label, whether it was written as an
	// A-label or a U-label; empty when it is not one DNS label.
	Label string
}

// NewExploreSearch reads a search (INV-08). A leading dot is dropped, so
// ".accounting" and "accounting" are one search. The error never repeats
// what was typed: a search is not logged or stored anywhere (ADR 0029).
func NewExploreSearch(raw string) (ExploreSearch, error) {
	text := strings.TrimSpace(raw)
	text = strings.TrimSpace(strings.TrimPrefix(text, "."))
	if !utf8.ValidString(text) || strings.IndexFunc(text, unicode.IsControl) >= 0 {
		return ExploreSearch{}, fmt.Errorf("%w: it holds characters a name cannot have", ErrExploreSearchInvalid)
	}
	s := ExploreSearch{Text: strings.ToLower(text)}
	if id, err := strconv.Atoi(text); err == nil && id > 0 && len(text) <= 9 {
		s.IANAID = id
	}
	n := utf8.RuneCountInString(text)
	if n > ExploreSearchMaxRunes || (n < ExploreSearchMinRunes && s.IANAID == 0) {
		return ExploreSearch{}, fmt.Errorf("%w: a search has %d to %d characters", ErrExploreSearchInvalid, ExploreSearchMinRunes, ExploreSearchMaxRunes)
	}
	if len(text) <= gtldApplicationIDMax && strings.IndexFunc(text, unicode.IsSpace) < 0 {
		s.ApplicationID = strings.ToUpper(text)
	}
	if label, err := NormalizeReferenceTLDName(text); err == nil {
		s.Label = label
	}
	return s, nil
}

// exploreSlugWords bounds the readable part of an organisation's slug.
const exploreSlugWords = 48

// ExploreOrganisationSlug is the address of an organisation's page. An
// applicant and a registry operator have a name and no identifier, and two
// records are one organisation only when the name is written identically
// (ADR 0029, D6). So the slug is made from the exact name: a readable part
// (lower-case letters and digits, anything else a hyphen) and the first
// ten hex digits of the name's SHA-256, which is what tells "Example, LLC"
// from "Example LLC". The same name always gives the same slug; nothing
// else does, short of a collision in forty bits among a few thousand names.
func ExploreOrganisationSlug(name string) string {
	sum := sha256.Sum256([]byte(name))
	tag := hex.EncodeToString(sum[:5])
	var b strings.Builder
	hyphen := true // no leading hyphen
	for _, r := range strings.ToLower(name) {
		if b.Len() >= exploreSlugWords {
			break
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			hyphen = false
			continue
		}
		if !hyphen {
			b.WriteByte('-')
			hyphen = true
		}
	}
	words := strings.TrimRight(b.String(), "-")
	if words == "" {
		return tag
	}
	return words + "-" + tag
}

// ExploreRegistrarTLD is what the latest published report of one TLD says
// of one registrar: a reported count, with the file it came from.
type ExploreRegistrarTLD struct {
	TLD          string
	Month        ReportMonth
	ReportedName string
	Domains      int64
	Class        RegistryReportRowClass
	// File is the published version the count was read from.
	File RegistryReportFile
}

// ExploreMonthState says what is stored of one TLD's report for the month
// a comparison asked for.
type ExploreMonthState string

const (
	ExploreMonthPublished    ExploreMonthState = "published"
	ExploreMonthQuarantined  ExploreMonthState = "quarantined"
	ExploreMonthWithdrawn    ExploreMonthState = "withdrawn"
	ExploreMonthNotPublished ExploreMonthState = "not_published"
	// ExploreMonthUnknownTLD: the name is not a gTLD in ICANN's list.
	ExploreMonthUnknownTLD ExploreMonthState = "unknown_tld"
)

// ExploreAvailabilityReason says why a selection cannot be compared.
type ExploreAvailabilityReason string

const (
	ExploreReasonUnknownTLD      ExploreAvailabilityReason = "unknown_tld"
	ExploreReasonQuarantined     ExploreAvailabilityReason = "quarantined"
	ExploreReasonWithdrawn       ExploreAvailabilityReason = "withdrawn"
	ExploreReasonNotYetPublished ExploreAvailabilityReason = "not_yet_published"
	ExploreReasonNoCommonMonth   ExploreAvailabilityReason = "no_common_month"
)

// ExploreTLDAvailability is which months one selected TLD can be compared
// for.
type ExploreTLDAvailability struct {
	TLD string
	// Known is false for a name ICANN's list of gTLDs does not have.
	Known bool
	// Months are the months with a published report, oldest first.
	Months []ReportMonth
	// State is what is stored for the month asked for; empty when no month
	// was asked for.
	State ExploreMonthState
}

// Latest is the TLD's latest month with a published report.
func (t ExploreTLDAvailability) Latest() (ReportMonth, bool) {
	if len(t.Months) == 0 {
		return ReportMonth{}, false
	}
	return t.Months[len(t.Months)-1], true
}

// ExploreAvailability is which month a selection of TLDs can be compared
// for. Months are never mixed (ADR 0029 decision 7), so the only month a
// selection has is one that every selected TLD has a published report for.
type ExploreAvailability struct {
	// Selection is the selected TLDs as A-labels, each once, in the order
	// asked for.
	Selection []string
	// Requested is the month asked for, nil when none was.
	Requested *ReportMonth
	// Common is the latest month every selected TLD has a published report
	// for, nil when there is none.
	Common *ReportMonth
	TLDs   []ExploreTLDAvailability
	// RequestedPublished is true when a month was asked for and every
	// selected TLD has a published report for it.
	RequestedPublished bool
	// Reason says why there is no month to compare: set when Common is nil.
	Reason ExploreAvailabilityReason
}

// NewExploreAvailability works out which month a selection can be compared
// for, from what is stored. known says whether a name is a gTLD in ICANN's
// list; coverage is what is stored of the selected TLDs' reports and may
// hold more. It returns ErrExploreSelectionInvalid for a selection
// NewExploreComparison would refuse, and ErrReportMonthInvalid for a
// requested month that is not one.
func NewExploreAvailability(selection []string, requested *ReportMonth, known func(tld string) bool, coverage []RegistryReportCoverage) (*ExploreAvailability, error) {
	tlds, err := normalizeExploreSelection(selection)
	if err != nil {
		return nil, err
	}
	if requested != nil && !requested.Valid() {
		return nil, fmt.Errorf("%w: %s", ErrReportMonthInvalid, requested)
	}
	a := &ExploreAvailability{Selection: tlds, Requested: requested, TLDs: make([]ExploreTLDAvailability, len(tlds))}
	at := make(map[string]int, len(tlds))
	for i, tld := range tlds {
		at[tld] = i
		a.TLDs[i] = ExploreTLDAvailability{TLD: tld, Known: known(tld), Months: []ReportMonth{}}
		switch {
		case !a.TLDs[i].Known:
			a.TLDs[i].State = ExploreMonthUnknownTLD
		case requested != nil:
			a.TLDs[i].State = ExploreMonthNotPublished
		}
	}
	for _, c := range coverage {
		i, ok := at[c.TLD]
		if !ok || c.Kind != RegistryReportKindTransactions || !a.TLDs[i].Known {
			continue
		}
		t := &a.TLDs[i]
		if c.Published != nil {
			t.Months = append(t.Months, c.Month)
		}
		if requested == nil || c.Month != *requested {
			continue
		}
		switch {
		case c.Published != nil:
			t.State = ExploreMonthPublished
		case c.State == RegistryReportFileQuarantined:
			t.State = ExploreMonthQuarantined
		case c.State == RegistryReportFileWithdrawn:
			t.State = ExploreMonthWithdrawn
		}
	}
	shared := map[ReportMonth]int{}
	a.RequestedPublished = requested != nil
	for i := range a.TLDs {
		t := &a.TLDs[i]
		sort.Slice(t.Months, func(x, y int) bool { return t.Months[x].Before(t.Months[y]) })
		for _, m := range t.Months {
			shared[m]++
		}
		if t.State != ExploreMonthPublished {
			a.RequestedPublished = false
		}
	}
	for m, n := range shared {
		if n == len(tlds) && (a.Common == nil || a.Common.Before(m)) {
			month := m
			a.Common = &month
		}
	}
	if a.Common == nil {
		a.Reason = a.reason()
	}
	return a, nil
}

// reason is why the selection has no month: the first selected TLD that
// stands in the way says it.
func (a *ExploreAvailability) reason() ExploreAvailabilityReason {
	for _, t := range a.TLDs {
		if !t.Known {
			return ExploreReasonUnknownTLD
		}
	}
	for _, t := range a.TLDs {
		switch t.State {
		case ExploreMonthQuarantined:
			return ExploreReasonQuarantined
		case ExploreMonthWithdrawn:
			return ExploreReasonWithdrawn
		}
	}
	for _, t := range a.TLDs {
		latest, ok := t.Latest()
		if !ok || (a.Requested != nil && latest.Before(*a.Requested)) {
			return ExploreReasonNotYetPublished
		}
	}
	return ExploreReasonNoCommonMonth
}

// ExploreSelection returns a selection of TLDs as NewExploreComparison
// reads it: A-labels, each once, in the order given. It returns
// ErrExploreSelectionInvalid for one that is empty, over
// ExploreSelectionMax, or holds a name that is not a TLD.
func ExploreSelection(selection []string) ([]string, error) {
	return normalizeExploreSelection(selection)
}
