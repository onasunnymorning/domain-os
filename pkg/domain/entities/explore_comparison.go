package entities

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

// Explore's comparison (ADR 0029): which registrars sponsor domains in a
// selection of delegated TLDs in one month, from ICANN's monthly registry
// reports. NewExploreComparison is the only place these numbers are
// calculated: every surface that shows them (an API, a page, an assistant)
// calls it and none computes its own.
//
// The numbers describe activity in the selected TLDs. They say nothing
// about a string that is only applied for, and sponsorship says nothing
// about whether a registrar would sell another TLD.

// ExploreSelectionMax is how many TLDs one comparison may select.
const ExploreSelectionMax = 5

// exploreTopN is how many registrars the concentration figure covers.
const exploreTopN = 5

var (
	// ErrExploreSelectionInvalid refuses a selection that is empty, over
	// ExploreSelectionMax, or holds a name that is not a TLD.
	ErrExploreSelectionInvalid = errors.New("invalid selection of TLDs to compare")
	// ErrExploreReportAmbiguous refuses a comparison handed two reports for
	// one TLD and month: only one version of a report is published at a
	// time, and choosing between two here would hide that it was not so.
	ErrExploreReportAmbiguous = errors.New("two reports for one TLD and month")
)

// ExploreComparisonStatus says whether a comparison has numbers.
type ExploreComparisonStatus string

const (
	// ExploreComparisonComplete: every selected TLD has a usable report for
	// the month, and the numbers are calculated from all of them.
	ExploreComparisonComplete ExploreComparisonStatus = "complete"
	// ExploreComparisonUnavailable: at least one selected TLD has none, so
	// nothing is calculated. A partial sum is never shown as the answer.
	ExploreComparisonUnavailable ExploreComparisonStatus = "unavailable"
)

// ExploreUnavailableReason says why a TLD's month, and with it the
// comparison, is unavailable.
type ExploreUnavailableReason string

const (
	// ExploreReasonReportMissing: no report for the TLD and month was
	// given. Whether it is not yet published, withdrawn or never fetched is
	// the caller's to know and to say.
	ExploreReasonReportMissing ExploreUnavailableReason = "report_missing"
	// ExploreReasonReportQuarantined: the report has problems
	// (RegistryTransactionsReport.Quarantine), or its rows do not add up to
	// its reported total whatever its problems say, and is not used.
	ExploreReasonReportQuarantined ExploreUnavailableReason = "report_quarantined"
)

// ExploreShare is a part of a whole, kept as the two counts it is
// calculated from. With nothing to divide by it is unavailable, which is
// not the same as zero: a share of 0 of 120 is available and is 0.00%.
type ExploreShare struct {
	Available   bool  `json:"available"`
	Numerator   int64 `json:"numerator"`
	Denominator int64 `json:"denominator"`
}

// NewExploreShare is numerator of denominator, unavailable when the
// denominator is not positive.
func NewExploreShare(numerator, denominator int64) ExploreShare {
	if denominator <= 0 {
		return ExploreShare{}
	}
	return ExploreShare{Available: true, Numerator: numerator, Denominator: denominator}
}

// BasisPoints is the share in hundredths of a percent, rounded half up:
// 65 of 120 is 5417. It is false when the share is unavailable.
func (s ExploreShare) BasisPoints() (int64, bool) {
	if !s.Available {
		return 0, false
	}
	return (2*10000*s.Numerator + s.Denominator) / (2 * s.Denominator), true
}

// String is the share as shown: "54.17%", or "Unavailable". Rounded shares
// need not add up to 100.00%.
func (s ExploreShare) String() string {
	bp, ok := s.BasisPoints()
	if !ok {
		return "Unavailable"
	}
	return fmt.Sprintf("%d.%02d%%", bp/100, bp%100)
}

// MarshalJSON writes the share with its rounded value beside the counts,
// so that nothing that reads the JSON divides or rounds for itself:
// basisPoints and percent ("54.17%") are there when the share is available,
// and absent, not 0, when it is not.
func (s ExploreShare) MarshalJSON() ([]byte, error) {
	out := struct {
		Available   bool   `json:"available"`
		Numerator   int64  `json:"numerator"`
		Denominator int64  `json:"denominator"`
		BasisPoints *int64 `json:"basisPoints,omitempty"`
		Percent     string `json:"percent,omitempty"`
	}{Available: s.Available, Numerator: s.Numerator, Denominator: s.Denominator}
	if bp, ok := s.BasisPoints(); ok {
		out.BasisPoints, out.Percent = &bp, s.String()
	}
	return json.Marshal(out)
}

// ExploreCell is one registrar's count in one selected TLD.
type ExploreCell struct {
	Domains int64 `json:"domains"`
	// Reported is true when the TLD's report has a row for the registrar.
	// A reported 0 is a count the registry stated; an unreported 0 only
	// means the report does not list the registrar.
	Reported bool `json:"reported"`
}

// ExplorePeerCoverage is in how many of the selected TLDs a registrar
// sponsors at least one domain.
type ExplorePeerCoverage struct {
	Covered  int `json:"covered"`
	Selected int `json:"selected"`
}

// String is the coverage as shown: "2/2".
func (c ExplorePeerCoverage) String() string {
	return fmt.Sprintf("%d/%d", c.Covered, c.Selected)
}

// ExploreRegistrarRow is one registrar of a comparison.
type ExploreRegistrarRow struct {
	// Rank is the row's place: by sponsored domains, most first, then by
	// IANA ID, lowest first. No two rows share a rank.
	Rank   int `json:"rank"`
	IANAID int `json:"ianaId"`
	// ReportedName is the name in the report of the first selected TLD
	// that lists the registrar.
	ReportedName string `json:"reportedName"`
	// PerTLD holds the registrar's count in each selected TLD, in the
	// order of the comparison's Selection.
	PerTLD []ExploreCell `json:"perTld"`
	// SponsoredDomains is the sum over the selected TLDs.
	SponsoredDomains int64 `json:"sponsoredDomains"`
	// Share is SponsoredDomains of the comparison's SponsoredDomains.
	Share        ExploreShare        `json:"share"`
	PeerCoverage ExplorePeerCoverage `json:"peerCoverage"`
}

// ExploreTLDResult is one selected TLD's part of a comparison.
type ExploreTLDResult struct {
	TLD string `json:"tld"`
	// Available is false when the TLD has no usable report for the month;
	// Reason then says why and the counts are not set.
	Available bool                     `json:"available"`
	Reason    ExploreUnavailableReason `json:"reason,omitempty"`
	// ReportedTotal is the report's Totals row.
	ReportedTotal int64 `json:"reportedTotal"`
	// SponsoredDomains and SponsoringRegistrars count sponsor rows only.
	SponsoredDomains     int64 `json:"sponsoredDomains"`
	SponsoringRegistrars int   `json:"sponsoringRegistrars"`
	// ExcludedDomains is what the report gives to rows of any other class.
	ExcludedDomains int64 `json:"excludedDomains"`
}

// ExploreExcludedVolume is what the selected reports give to one class of
// row that is left out of the comparison.
type ExploreExcludedVolume struct {
	Class   RegistryReportRowClass `json:"class"`
	Domains int64                  `json:"domains"`
	// Rows is how many rows of the class the selected reports have.
	Rows int `json:"rows"`
}

// ExploreConcentration is the combined share of the largest registrars.
type ExploreConcentration struct {
	// Included is how many registrars the figure covers: five, or every
	// sponsoring registrar when there are fewer.
	Included int          `json:"included"`
	Domains  int64        `json:"domains"`
	Share    ExploreShare `json:"share"`
}

// ExploreReconciliation ties the comparison back to what the registries
// reported: ReportedTotal is the sum of the selected reports' Totals rows,
// and it equals EligibleDomains plus ExcludedDomains when Reconciles.
type ExploreReconciliation struct {
	ReportedTotal   int64 `json:"reportedTotal"`
	EligibleDomains int64 `json:"eligibleDomains"`
	ExcludedDomains int64 `json:"excludedDomains"`
	Reconciles      bool  `json:"reconciles"`
}

// ExploreComparison is the answer for one selection and one month.
type ExploreComparison struct {
	// Selection is the selected TLDs as A-labels, in the order asked for,
	// each once.
	Selection []string                `json:"selection"`
	Month     ReportMonth             `json:"month"`
	Status    ExploreComparisonStatus `json:"status"`
	// Reason is set when the comparison is unavailable: the reason of the
	// first selected TLD that has no usable report.
	Reason ExploreUnavailableReason `json:"reason,omitempty"`
	// TLDs has one entry per selected TLD, in Selection's order, whether
	// the comparison is complete or not.
	TLDs []ExploreTLDResult `json:"tlds"`

	// Everything below is set only when the comparison is complete.

	// SponsoredDomains is the sum of the sponsor rows of the selected
	// reports: the denominator of every share.
	SponsoredDomains int64 `json:"sponsoredDomains"`
	// SponsoringRegistrars is how many distinct registrars sponsor at least
	// one domain in any selected TLD.
	SponsoringRegistrars int `json:"sponsoringRegistrars"`
	// Rows has every registrar a selected report lists as a sponsor, ranked.
	// A registrar with no domains is listed, with 0, and is not counted in
	// SponsoringRegistrars.
	Rows    []ExploreRegistrarRow `json:"rows"`
	TopFive ExploreConcentration  `json:"topFive"`
	// Excluded has one entry per excluded class, in
	// RegistryReportExcludedClasses' order, also when its volume is 0.
	Excluded       []ExploreExcludedVolume `json:"excluded"`
	Reconciliation ExploreReconciliation   `json:"reconciliation"`
}

// MarshalJSON writes a complete comparison as it is. An unavailable one is
// written without any count: its selection, month, status and reason, and
// per TLD only whether it has a usable report and why not. A count that
// was never calculated must not leave as a 0, which would read as a
// reported zero.
func (c ExploreComparison) MarshalJSON() ([]byte, error) {
	if c.Status == ExploreComparisonComplete {
		type plain ExploreComparison // without this method
		return json.Marshal(plain(c))
	}
	type tld struct {
		TLD       string                   `json:"tld"`
		Available bool                     `json:"available"`
		Reason    ExploreUnavailableReason `json:"reason,omitempty"`
	}
	out := struct {
		Selection []string                 `json:"selection"`
		Month     ReportMonth              `json:"month"`
		Status    ExploreComparisonStatus  `json:"status"`
		Reason    ExploreUnavailableReason `json:"reason,omitempty"`
		TLDs      []tld                    `json:"tlds"`
	}{Selection: c.Selection, Month: c.Month, Status: c.Status, Reason: c.Reason, TLDs: make([]tld, len(c.TLDs))}
	for i, t := range c.TLDs {
		out.TLDs[i] = tld{TLD: t.TLD, Available: t.Available, Reason: t.Reason}
	}
	return json.Marshal(out)
}

// NewExploreComparison calculates the comparison for a selection of TLDs
// and one month from the reports given. reports may hold more than is
// asked for (other TLDs, other months): only the report of a selected TLD
// for exactly this month is used, so months are never mixed.
//
// When a selected TLD has no report for the month, or its report is
// quarantined or does not add up to its reported total, the comparison is
// unavailable: it says which TLD and why and
// carries no numbers. The other TLDs are not summed without it.
//
// The result depends only on the selection, the month and the contents of
// the reports used; the order of reports does not matter, and calling it
// again gives the same answer.
func NewExploreComparison(selection []string, month ReportMonth, reports []*RegistryTransactionsReport) (*ExploreComparison, error) {
	if !month.Valid() {
		return nil, fmt.Errorf("%w: %s", ErrReportMonthInvalid, month)
	}
	tlds, err := normalizeExploreSelection(selection)
	if err != nil {
		return nil, err
	}
	at := make(map[string]int, len(tlds))
	for i, tld := range tlds {
		at[tld] = i
	}
	selected := make([]*RegistryTransactionsReport, len(tlds))
	for _, report := range reports {
		if report == nil || report.Month != month {
			continue
		}
		i, ok := at[report.TLD]
		if !ok {
			continue
		}
		if selected[i] != nil {
			return nil, fmt.Errorf("%w: %s %s", ErrExploreReportAmbiguous, report.TLD, month)
		}
		selected[i] = report
	}

	c := &ExploreComparison{Selection: tlds, Month: month, Status: ExploreComparisonComplete, TLDs: make([]ExploreTLDResult, len(tlds))}
	for i, tld := range tlds {
		c.TLDs[i] = ExploreTLDResult{TLD: tld, Available: true}
		var reason ExploreUnavailableReason
		switch {
		case selected[i] == nil:
			reason = ExploreReasonReportMissing
		case selected[i].Quarantine() || !selected[i].Reconciles():
			// Reconciles is asked as well as Quarantine: a report that
			// was not built by its constructor (read back from storage,
			// say) may not add up and carry no problem saying so.
			reason = ExploreReasonReportQuarantined
		default:
			continue
		}
		c.TLDs[i].Available, c.TLDs[i].Reason = false, reason
		if c.Status == ExploreComparisonComplete {
			c.Status, c.Reason = ExploreComparisonUnavailable, reason
		}
	}
	if c.Status != ExploreComparisonComplete {
		// The TLDs that do have a report keep only their name: showing
		// their counts beside a missing one invites adding them up.
		return c, nil
	}

	rows := map[int]*ExploreRegistrarRow{}
	excluded := map[RegistryReportRowClass]*ExploreExcludedVolume{}
	for i, report := range selected {
		tld := &c.TLDs[i]
		tld.ReportedTotal = report.ReportedTotal
		for _, row := range report.Rows {
			if row.Class != RegistryReportRowSponsor {
				// A class this version does not know is unidentified, so
				// that every excluded domain is listed under some class.
				class := row.Class
				switch class {
				case RegistryReportRowRegistry, RegistryReportRowTest, RegistryReportRowMonitoring:
				default:
					class = RegistryReportRowUnidentified
				}
				volume := excluded[class]
				if volume == nil {
					volume = &ExploreExcludedVolume{Class: class}
					excluded[class] = volume
				}
				volume.Domains += row.TotalDomains
				volume.Rows++
				tld.ExcludedDomains += row.TotalDomains
				continue
			}
			r := rows[row.IANAID]
			if r == nil {
				r = &ExploreRegistrarRow{IANAID: row.IANAID, ReportedName: row.ReportedName, PerTLD: make([]ExploreCell, len(tlds)), PeerCoverage: ExplorePeerCoverage{Selected: len(tlds)}}
				rows[row.IANAID] = r
			}
			r.PerTLD[i] = ExploreCell{Domains: row.TotalDomains, Reported: true}
			r.SponsoredDomains += row.TotalDomains
			tld.SponsoredDomains += row.TotalDomains
			if row.TotalDomains > 0 {
				r.PeerCoverage.Covered++
				tld.SponsoringRegistrars++
			}
		}
		c.SponsoredDomains += tld.SponsoredDomains
		c.Reconciliation.ReportedTotal += tld.ReportedTotal
		c.Reconciliation.ExcludedDomains += tld.ExcludedDomains
	}
	c.Reconciliation.EligibleDomains = c.SponsoredDomains
	c.Reconciliation.Reconciles = c.Reconciliation.EligibleDomains+c.Reconciliation.ExcludedDomains == c.Reconciliation.ReportedTotal

	c.Rows = make([]ExploreRegistrarRow, 0, len(rows))
	for _, r := range rows {
		r.Share = NewExploreShare(r.SponsoredDomains, c.SponsoredDomains)
		if r.SponsoredDomains > 0 {
			c.SponsoringRegistrars++
		}
		c.Rows = append(c.Rows, *r)
	}
	sort.Slice(c.Rows, func(i, j int) bool {
		if c.Rows[i].SponsoredDomains != c.Rows[j].SponsoredDomains {
			return c.Rows[i].SponsoredDomains > c.Rows[j].SponsoredDomains
		}
		return c.Rows[i].IANAID < c.Rows[j].IANAID
	})
	for i := range c.Rows {
		c.Rows[i].Rank = i + 1
		if i < exploreTopN && c.Rows[i].SponsoredDomains > 0 {
			c.TopFive.Included++
			c.TopFive.Domains += c.Rows[i].SponsoredDomains
		}
	}
	c.TopFive.Share = NewExploreShare(c.TopFive.Domains, c.SponsoredDomains)

	for _, class := range RegistryReportExcludedClasses() {
		volume := ExploreExcludedVolume{Class: class}
		if v := excluded[class]; v != nil {
			volume = *v
		}
		c.Excluded = append(c.Excluded, volume)
	}
	return c, nil
}

// normalizeExploreSelection returns the selection as A-labels, each once,
// in the order given.
func normalizeExploreSelection(selection []string) ([]string, error) {
	tlds := make([]string, 0, len(selection))
	seen := make(map[string]bool, len(selection))
	for _, raw := range selection {
		tld, err := NormalizeReferenceTLDName(raw)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrExploreSelectionInvalid, err)
		}
		if !seen[tld] {
			seen[tld] = true
			tlds = append(tlds, tld)
		}
	}
	if len(tlds) == 0 {
		return nil, fmt.Errorf("%w: no TLD selected", ErrExploreSelectionInvalid)
	}
	if len(tlds) > ExploreSelectionMax {
		return nil, fmt.Errorf("%w: %d TLDs selected, the limit is %d", ErrExploreSelectionInvalid, len(tlds), ExploreSelectionMax)
	}
	return tlds, nil
}
