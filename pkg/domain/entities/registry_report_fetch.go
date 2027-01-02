package entities

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Fetching ICANN's monthly registry reports (ADR 0029 decision 8): which
// reports a run asks for, how far apart the requests are, and the answers
// that are not a report.

const (
	// RegistryReportFetchSpacing is the least time between two requests for
	// a report: the Crawl-delay of ICANN's robots.txt. An installation may
	// leave more, never less.
	RegistryReportFetchSpacing = 10 * time.Second
	// RegistryReportFetchSpacingMax is the most an installation may leave:
	// past it one run of a few TLDs would not finish in a day.
	RegistryReportFetchSpacingMax = 5 * time.Minute
	// RegistryReportSelectionMax is how many reports one run may ask for.
	// At the least spacing that is about an hour and a half of requests;
	// the pilot's backfill (30 TLDs, 13 months) is 390 for one kind of
	// report, and two runs for both.
	RegistryReportSelectionMax = 500
	// RegistryReportFromEarliest is what a backfill names as its first
	// month to ask for each TLD's reports from the month the TLD was
	// delegated, which is the first month ICANN has a report for
	// (NewRegistryReportRefsFromDelegation).
	RegistryReportFromEarliest = "earliest"
	// registryReportsDueMax is how many months past the last one stored a
	// scheduled run asks for, per TLD and kind.
	registryReportsDueMax = 12
)

var (
	// ErrRegistryReportNotPublished is the publisher's answer that it has
	// no report for the TLD and month (HTTP 404). ICANN publishes a month
	// about three months after it ends, so this is the expected answer for
	// a recent month and not a failure: nothing is stored and whatever is
	// published stands.
	ErrRegistryReportNotPublished = errors.New("the registry report is not published yet")
	// ErrRegistryReportSelectionInvalid refuses a selection of reports to
	// fetch: no TLD, a month range that ends before it starts or reaches
	// past the last month that has ended, or more reports than one run
	// asks for.
	ErrRegistryReportSelectionInvalid = errors.New("invalid selection of registry reports")
	// ErrRegistryReportDirectoryEmpty refuses to read a report while the
	// registrar directory is empty. Every registrar with domains would be
	// unidentified and every report quarantined, and bytes are read once.
	ErrRegistryReportDirectoryEmpty = errors.New("the registrar directory is empty, so a registry report cannot be read")
)

// RegistryReportRef names one report: a TLD's, of one kind, for one month.
type RegistryReportRef struct {
	// TLD is the TLD's A-label.
	TLD   string      `json:"tld"`
	Month ReportMonth `json:"month"`
	// Kind is one of RegistryReportKinds. Empty is read as the
	// transactions report, which was the only kind when a reference had
	// none.
	Kind string `json:"kind,omitempty"`
	// Leading is set by RegistryReportsDue for a report of a kind of which
	// the TLD has nothing stored yet. A scheduled run goes on past such a
	// report when ICANN does not have it or it is refused, until one of
	// that kind is stored: with nothing stored the next run would start at
	// the same month again, and never get past it.
	Leading bool `json:"leading,omitempty"`
}

// ReportKind is the kind of report the reference names.
func (r RegistryReportRef) ReportKind() string {
	if r.Kind == "" {
		return RegistryReportKindTransactions
	}
	return r.Kind
}

// String names the report, as a run's notes do.
func (r RegistryReportRef) String() string {
	return r.TLD + " " + r.ReportKind() + " " + r.Month.String()
}

// NormalizeRegistryReportKinds reads the kinds a selection asks for: each
// once, in the order of RegistryReportKinds, and all of them when none is
// named. It returns ErrRegistryReportKindInvalid for one that is not a
// kind.
func NormalizeRegistryReportKinds(kinds []string) ([]string, error) {
	asked := map[string]bool{}
	for _, raw := range kinds {
		kind, err := ParseRegistryReportKind(raw)
		if err != nil {
			return nil, err
		}
		asked[kind] = true
	}
	if len(asked) == 0 {
		return RegistryReportKinds(), nil
	}
	out := make([]string, 0, len(asked))
	for _, kind := range RegistryReportKinds() {
		if asked[kind] {
			out = append(out, kind)
		}
	}
	return out, nil
}

// Next is the month after m.
func (m ReportMonth) Next() ReportMonth {
	if m.Month == time.December {
		return ReportMonth{Year: m.Year + 1, Month: time.January}
	}
	return ReportMonth{Year: m.Year, Month: m.Month + 1}
}

// LastEndedReportMonth is the latest month that has ended at now, in UTC:
// the latest a report can cover.
func LastEndedReportMonth(now time.Time) ReportMonth {
	y, m, _ := now.UTC().Date()
	if m == time.January {
		return ReportMonth{Year: y - 1, Month: time.December}
	}
	return ReportMonth{Year: y, Month: m - 1}
}

// NewRegistryReportRefs is the selection a backfill asks for: every month
// from from to to, both included, of every kind named, for every TLD,
// ordered by TLD, then kind, then month. With no kind named it is every
// kind (NormalizeRegistryReportKinds). The TLDs are normalised to A-labels
// and listed once each.
//
// It refuses (ErrRegistryReportSelectionInvalid) no TLD, a month that is
// not valid, a range that ends before it starts or after the last month
// that has ended at now, and more than RegistryReportSelectionMax reports;
// a kind that is not one (ErrRegistryReportKindInvalid); and a TLD that is
// not one DNS label (ErrReferenceEntryInvalid).
func NewRegistryReportRefs(tlds, kinds []string, from, to ReportMonth, now time.Time) ([]RegistryReportRef, error) {
	if len(tlds) == 0 {
		return nil, fmt.Errorf("%w: no TLD", ErrRegistryReportSelectionInvalid)
	}
	asked, err := NormalizeRegistryReportKinds(kinds)
	if err != nil {
		return nil, err
	}
	if !from.Valid() || !to.Valid() {
		return nil, fmt.Errorf("%w: from %s to %s", ErrRegistryReportSelectionInvalid, from, to)
	}
	if to.Before(from) {
		return nil, fmt.Errorf("%w: the range ends (%s) before it starts (%s)", ErrRegistryReportSelectionInvalid, to, from)
	}
	if last := LastEndedReportMonth(now); last.Before(to) {
		return nil, fmt.Errorf("%w: %s has not ended; the last month a report can cover is %s", ErrRegistryReportSelectionInvalid, to, last)
	}
	seen := make(map[string]bool, len(tlds))
	names := make([]string, 0, len(tlds))
	for _, raw := range tlds {
		name, err := NormalizeReferenceTLDName(raw)
		if err != nil {
			return nil, err
		}
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	sort.Strings(names)
	months := 0
	for m := from; !to.Before(m); m = m.Next() {
		months++
		if months*len(names)*len(asked) > RegistryReportSelectionMax {
			return nil, fmt.Errorf("%w: more than %d reports in one run", ErrRegistryReportSelectionInvalid, RegistryReportSelectionMax)
		}
	}
	refs := make([]RegistryReportRef, 0, months*len(names)*len(asked))
	for _, name := range names {
		for _, kind := range asked {
			for m := from; !to.Before(m); m = m.Next() {
				refs = append(refs, RegistryReportRef{TLD: name, Month: m, Kind: kind})
			}
		}
	}
	return refs, nil
}

// IsRegistryReportFromEarliest reports whether a selection's first month
// asks for the earliest month there is (RegistryReportFromEarliest).
func IsRegistryReportFromEarliest(from string) bool {
	return strings.EqualFold(strings.TrimSpace(from), RegistryReportFromEarliest)
}

// FirstRegistryReportMonth is the first month a TLD delegated at delegatedOn
// can have a report for: the month of its delegation, in UTC, and no
// earlier than the first month a report can cover.
func FirstRegistryReportMonth(delegatedOn time.Time) ReportMonth {
	y, m, _ := delegatedOn.UTC().Date()
	if y < reportMonthFirstYear {
		return ReportMonth{Year: reportMonthFirstYear, Month: time.January}
	}
	return ReportMonth{Year: y, Month: m}
}

// NewRegistryReportRefsFromDelegation is the selection of a backfill that
// asks for everything there is: for every TLD, every month from the one it
// was delegated in (FirstRegistryReportMonth) to to, both included, of
// every kind named, ordered as NewRegistryReportRefs orders them. delegated
// holds the delegation date of each TLD by its A-label; whoever calls reads
// it from the stored reference data (ADR 0027), and nothing is asked of
// ICANN to find a first month.
//
// It refuses what NewRegistryReportRefs refuses, and
// (ErrRegistryReportSelectionInvalid) a TLD with no delegation date in
// delegated and a TLD delegated after to: both need a first month named.
func NewRegistryReportRefsFromDelegation(tlds, kinds []string, delegated map[string]time.Time, to ReportMonth, now time.Time) ([]RegistryReportRef, error) {
	if len(tlds) == 0 {
		return nil, fmt.Errorf("%w: no TLD", ErrRegistryReportSelectionInvalid)
	}
	var refs []RegistryReportRef
	seen := make(map[string]bool, len(tlds))
	for _, raw := range tlds {
		name, err := NormalizeReferenceTLDName(raw)
		if err != nil {
			return nil, err
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		on, ok := delegated[name]
		if !ok || on.IsZero() {
			return nil, fmt.Errorf("%w: no delegation date is stored for %s, so its earliest report is not known; name a first month", ErrRegistryReportSelectionInvalid, name)
		}
		from := FirstRegistryReportMonth(on)
		if to.Valid() && to.Before(from) {
			return nil, fmt.Errorf("%w: %s was delegated in %s, after the range ends (%s)", ErrRegistryReportSelectionInvalid, name, from, to)
		}
		own, err := NewRegistryReportRefs([]string{name}, kinds, from, to, now)
		if err != nil {
			return nil, err
		}
		if len(refs)+len(own) > RegistryReportSelectionMax {
			return nil, fmt.Errorf("%w: more than %d reports in one run", ErrRegistryReportSelectionInvalid, RegistryReportSelectionMax)
		}
		refs = append(refs, own...)
	}
	sort.SliceStable(refs, func(i, j int) bool { return refs[i].TLD < refs[j].TLD })
	return refs, nil
}

// RegistryReportsDue is what a scheduled run asks for: for every TLD that
// has a report stored, and for each kind of report, the months after the
// latest one stored of that kind, up to the last month that has ended at
// now, ordered by TLD, then kind, then month. A TLD is followed once a
// backfill has stored a report of either kind for it; a TLD with nothing
// stored is not asked for.
//
// A kind of which a followed TLD has nothing stored is asked for from the
// TLD's earliest stored month on: that is how a TLD followed for one kind
// comes to have the other. Those references are marked Leading, since no
// stored month says where the next run should start: a run does not stop
// at one ICANN does not have.
//
// The latest month counts whatever state its versions are in: a month that
// was received and quarantined or withdrawn was still published by ICANN,
// and the next one is due. At most a year of months is listed per TLD and
// kind. The list as a whole has no limit: a run that stops each TLD's kind
// at its first month that is not there makes about one request for each,
// and a limit on the list would leave the same TLDs, the last by name, out
// of every run.
func RegistryReportsDue(coverage []RegistryReportCoverage, now time.Time) []RegistryReportRef {
	type span struct{ earliest, latest ReportMonth }
	stored := map[string]map[string]span{}
	first := map[string]ReportMonth{}
	for _, c := range coverage {
		if len(c.Versions) == 0 {
			continue
		}
		if _, err := ParseRegistryReportKind(c.Kind); err != nil {
			continue
		}
		if have, ok := first[c.TLD]; !ok || c.Month.Before(have) {
			first[c.TLD] = c.Month
		}
		if stored[c.TLD] == nil {
			stored[c.TLD] = map[string]span{}
		}
		have, ok := stored[c.TLD][c.Kind]
		if !ok {
			have = span{earliest: c.Month, latest: c.Month}
		}
		if c.Month.Before(have.earliest) {
			have.earliest = c.Month
		}
		if have.latest.Before(c.Month) {
			have.latest = c.Month
		}
		stored[c.TLD][c.Kind] = have
	}
	names := make([]string, 0, len(first))
	for name := range first {
		names = append(names, name)
	}
	sort.Strings(names)
	last := LastEndedReportMonth(now)
	refs := []RegistryReportRef{}
	for _, name := range names {
		for _, kind := range RegistryReportKinds() {
			start, leading := first[name], true
			if have, ok := stored[name][kind]; ok {
				start, leading = have.latest.Next(), false
			}
			asked := 0
			for m := start; !last.Before(m) && asked < registryReportsDueMax; m = m.Next() {
				refs = append(refs, RegistryReportRef{TLD: name, Month: m, Kind: kind, Leading: leading})
				asked++
			}
		}
	}
	return refs
}
