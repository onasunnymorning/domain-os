package entities

import (
	"errors"
	"fmt"
	"sort"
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
	// the pilot's backfill (30 TLDs, 13 months) is 390.
	RegistryReportSelectionMax = 500
	// registryReportsDueMax is how many months past the last one stored a
	// scheduled run asks for, per TLD.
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

// RegistryReportRef names one report: a TLD's, for one month.
type RegistryReportRef struct {
	// TLD is the TLD's A-label.
	TLD   string      `json:"tld"`
	Month ReportMonth `json:"month"`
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
// from from to to, both included, for every TLD, ordered by TLD and then
// by month. The TLDs are normalised to A-labels and listed once each.
//
// It refuses (ErrRegistryReportSelectionInvalid) no TLD, a month that is
// not valid, a range that ends before it starts or after the last month
// that has ended at now, and more than RegistryReportSelectionMax reports;
// and a TLD that is not one DNS label (ErrReferenceEntryInvalid).
func NewRegistryReportRefs(tlds []string, from, to ReportMonth, now time.Time) ([]RegistryReportRef, error) {
	if len(tlds) == 0 {
		return nil, fmt.Errorf("%w: no TLD", ErrRegistryReportSelectionInvalid)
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
		if months*len(names) > RegistryReportSelectionMax {
			return nil, fmt.Errorf("%w: more than %d reports in one run", ErrRegistryReportSelectionInvalid, RegistryReportSelectionMax)
		}
	}
	refs := make([]RegistryReportRef, 0, months*len(names))
	for _, name := range names {
		for m := from; !to.Before(m); m = m.Next() {
			refs = append(refs, RegistryReportRef{TLD: name, Month: m})
		}
	}
	return refs, nil
}

// RegistryReportsDue is what a scheduled run asks for: for every TLD that
// has a transactions report stored, the months after the latest one stored
// up to the last month that has ended at now, ordered by TLD and then by
// month. A TLD is followed once a backfill has stored a report for it; a
// TLD with nothing stored is not asked for.
//
// The latest month counts whatever state its versions are in: a month that
// was received and quarantined or withdrawn was still published by ICANN,
// and the next one is due. At most a year of months is listed per TLD. The
// list as a whole has no limit: a run that stops each TLD at its first
// month that is not there makes about one request per TLD, and a limit on
// the list would leave the same TLDs, the last by name, out of every run.
func RegistryReportsDue(coverage []RegistryReportCoverage, now time.Time) []RegistryReportRef {
	latest := map[string]ReportMonth{}
	for _, c := range coverage {
		if c.Kind != RegistryReportKindTransactions || len(c.Versions) == 0 {
			continue
		}
		if have, ok := latest[c.TLD]; !ok || have.Before(c.Month) {
			latest[c.TLD] = c.Month
		}
	}
	names := make([]string, 0, len(latest))
	for name := range latest {
		names = append(names, name)
	}
	sort.Strings(names)
	last := LastEndedReportMonth(now)
	refs := []RegistryReportRef{}
	for _, name := range names {
		asked := 0
		for m := latest[name].Next(); !last.Before(m) && asked < registryReportsDueMax; m = m.Next() {
			refs = append(refs, RegistryReportRef{TLD: name, Month: m})
			asked++
		}
	}
	return refs
}
