package entities

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

// ICANN's monthly registry reports (ADR 0029): what each gTLD registry
// reports to ICANN per registrar, published by ICANN three months later as
// CSV files per TLD and month. There are two: the per-registrar transactions
// report, of whose 39 columns only total-domains is kept (the domains a
// registrar sponsors in the TLD at the end of the month), and the registry
// functions activity report (RegistryActivityReport), one row of counts for
// the whole TLD, kept field by field.
//
// Like every reference source (ADR 0027) it is a copy of what someone else
// published: no protocol path reads it and it decides nothing in the
// registry.

const (
	// RegistryReportKindTransactions is the per-registrar transactions
	// report ("{tld}-transactions-{YYYYMM}-en.csv").
	RegistryReportKindTransactions = "transactions"
	// RegistryReportKindActivity is the registry functions activity report
	// ("{tld}-activity-{YYYYMM}-en.csv").
	RegistryReportKindActivity = "activity"
	// RegistryReportMaxBytes bounds one report file. The largest seen
	// (.accountants, 1,657 registrars) is 300 kB.
	RegistryReportMaxBytes = 8 << 20
	// RegistryReportTotalsName is the registrar-name of the row that carries
	// the column totals. Its iana-id is empty.
	RegistryReportTotalsName = "Totals"

	// registryReportNameMax bounds a reported registrar name, in bytes.
	registryReportNameMax = 255
	// registryReportProblemsMax is how many unidentified registrars a
	// report's problems describe; the rest are counted.
	registryReportProblemsMax = 10
	// The years a report month may fall in. ICANN's published reports start
	// in 2001.
	reportMonthFirstYear = 2001
	reportMonthLastYear  = 9999
)

var (
	// ErrReportMonthInvalid refuses a report month that is not a calendar
	// month written YYYY-MM or YYYYMM.
	ErrReportMonthInvalid = errors.New("invalid report month")
	// ErrRegistryReportKindInvalid refuses a kind of report that is not
	// one of RegistryReportKinds.
	ErrRegistryReportKindInvalid = errors.New("invalid registry report kind")
	// ErrRegistryReportHeader refuses a file whose header is not, column
	// for column, the header of the report it is read as: it is another
	// file, or the format has changed and the parser has to.
	ErrRegistryReportHeader = errors.New("the registry report does not have the expected header")
	// ErrRegistryReportTotals refuses a file without exactly one Totals
	// row. A download cut short has none.
	ErrRegistryReportTotals = errors.New("the registry report does not have exactly one Totals row")
	// ErrRegistryReportRowInvalid refuses a file with a row that cannot be
	// read as a registrar's counts: a count that is not a non-negative
	// integer, an IANA ID that is not a positive number, the wrong number
	// of fields.
	ErrRegistryReportRowInvalid = errors.New("invalid registry report row")
	// ErrRegistryReportDuplicateRegistrar refuses a file that lists an IANA
	// ID twice: which of the two counts is the registrar's cannot be known.
	ErrRegistryReportDuplicateRegistrar = errors.New("the registry report lists an IANA ID twice")
)

// RegistryReportKinds lists the kinds of report, in the order a run asks
// for them.
func RegistryReportKinds() []string {
	return []string{RegistryReportKindTransactions, RegistryReportKindActivity}
}

// ParseRegistryReportKind reads a kind, in any case. It returns
// ErrRegistryReportKindInvalid for anything that is not one.
func ParseRegistryReportKind(raw string) (string, error) {
	kind := strings.ToLower(strings.TrimSpace(raw))
	for _, known := range RegistryReportKinds() {
		if kind == known {
			return kind, nil
		}
	}
	return "", fmt.Errorf("%w: %q is not %s", ErrRegistryReportKindInvalid, raw, strings.Join(RegistryReportKinds(), " or "))
}

// ReportMonth is the calendar month a registry report covers.
type ReportMonth struct {
	Year  int
	Month time.Month
}

// NewReportMonth returns the month, or ErrReportMonthInvalid.
func NewReportMonth(year int, month time.Month) (ReportMonth, error) {
	m := ReportMonth{Year: year, Month: month}
	if !m.Valid() {
		return ReportMonth{}, fmt.Errorf("%w: %d-%d", ErrReportMonthInvalid, year, int(month))
	}
	return m, nil
}

// ParseReportMonth reads "2026-08", or "202608" as ICANN writes it in a
// report's file name.
func ParseReportMonth(raw string) (ReportMonth, error) {
	s := strings.TrimSpace(raw)
	if len(s) == 7 && s[4] == '-' {
		s = s[:4] + s[5:]
	}
	if len(s) != 6 {
		return ReportMonth{}, fmt.Errorf("%w: %q", ErrReportMonthInvalid, raw)
	}
	n := 0
	for _, c := range []byte(s) {
		if c < '0' || c > '9' {
			return ReportMonth{}, fmt.Errorf("%w: %q", ErrReportMonthInvalid, raw)
		}
		n = n*10 + int(c-'0')
	}
	m := ReportMonth{Year: n / 100, Month: time.Month(n % 100)}
	if !m.Valid() {
		return ReportMonth{}, fmt.Errorf("%w: %q", ErrReportMonthInvalid, raw)
	}
	return m, nil
}

// Valid reports whether the month is a calendar month a report can cover.
func (m ReportMonth) Valid() bool {
	return m.Year >= reportMonthFirstYear && m.Year <= reportMonthLastYear && m.Month >= time.January && m.Month <= time.December
}

// String is the month as it is shown and exchanged: "2026-08".
func (m ReportMonth) String() string {
	return fmt.Sprintf("%04d-%02d", m.Year, int(m.Month))
}

// Compact is the month as ICANN writes it in a file name: "202608".
func (m ReportMonth) Compact() string {
	return fmt.Sprintf("%04d%02d", m.Year, int(m.Month))
}

// Before reports whether m is an earlier month than other.
func (m ReportMonth) Before(other ReportMonth) bool {
	return m.Year < other.Year || (m.Year == other.Year && m.Month < other.Month)
}

// MarshalText writes the month as String does, so it is "2026-08" in JSON.
func (m ReportMonth) MarshalText() ([]byte, error) {
	return []byte(m.String()), nil
}

// UnmarshalText reads what ParseReportMonth reads.
func (m *ReportMonth) UnmarshalText(text []byte) error {
	parsed, err := ParseReportMonth(string(text))
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}

// RegistryReportRowClass says what a row of a per-registrar report stands
// for. Only a sponsor row is a registrar's own business; the others are
// volumes the registry or ICANN holds under a reserved ID, and a comparison
// of registrars shows them apart.
type RegistryReportRowClass string

const (
	// RegistryReportRowSponsor is a registrar in IANA's list.
	RegistryReportRowSponsor RegistryReportRowClass = "sponsor"
	// RegistryReportRowRegistry is the registry operator acting as
	// registrar: IANA IDs 9994, 9998 and 9999.
	RegistryReportRowRegistry RegistryReportRowClass = "registry"
	// RegistryReportRowTest is pre-delegation testing: 9995 and 9996.
	RegistryReportRowTest RegistryReportRowClass = "test"
	// RegistryReportRowMonitoring is ICANN's SLA monitoring: 9997.
	RegistryReportRowMonitoring RegistryReportRowClass = "monitoring"
	// RegistryReportRowUnidentified is an ID that is neither reserved for
	// one of the above nor a registrar in IANA's list.
	RegistryReportRowUnidentified RegistryReportRowClass = "unidentified"
)

// RegistryReportExcludedClasses lists the classes left out of a comparison
// of registrars, in the order their volumes are shown.
func RegistryReportExcludedClasses() []RegistryReportRowClass {
	return []RegistryReportRowClass{RegistryReportRowRegistry, RegistryReportRowTest, RegistryReportRowMonitoring, RegistryReportRowUnidentified}
}

// ClassifyRegistryReportRow gives the class of a row by its IANA ID. A
// reserved reporting ID has its class whatever any list says; any other ID
// is a sponsor when registrar is true and unidentified otherwise. registrar
// is the caller's answer to "does IANA's list have this ID as a registrar":
// nothing is looked up here.
func ClassifyRegistryReportRow(ianaID int, registrar bool) RegistryReportRowClass {
	switch ianaID {
	case ReservedGurIDRegistryDirected, ReservedGurIDRegistryBillable, ReservedGurIDRegistryNonBillable:
		return RegistryReportRowRegistry
	case ReservedGurIDPreDelegationTest1, ReservedGurIDPreDelegationTest2:
		return RegistryReportRowTest
	case ReservedGurIDSLAMonitoring:
		return RegistryReportRowMonitoring
	}
	if registrar {
		return RegistryReportRowSponsor
	}
	return RegistryReportRowUnidentified
}

// RegistryReportRegistrars turns IANA's registrar list into the test
// NewRegistryTransactionsReport classifies with. An ID is a registrar when
// the list has it as Accredited or Terminated: a registrar terminated since
// still sponsored the domains an older report gives it. A reserved ID (1, 8
// and the like) was never a registrar, and an entry with any other status,
// or none, is not taken for one: its domains then hold the report back for
// someone to look at, which a wrong sponsor in a public ranking would not.
func RegistryReportRegistrars(directory []*IANARegistrar) func(ianaID int) bool {
	registrars := make(map[int]bool, len(directory))
	for _, r := range directory {
		if r == nil {
			continue
		}
		status := strings.TrimSpace(r.Status.String())
		if strings.EqualFold(status, IANARegistrarStatusAccredited.String()) || strings.EqualFold(status, IANARegistrarStatusTerminated.String()) {
			registrars[r.GurID] = true
		}
	}
	return func(ianaID int) bool { return registrars[ianaID] }
}

// RegistryReportRow is one registrar's row of a per-registrar report.
type RegistryReportRow struct {
	IANAID int `json:"ianaId"`
	// ReportedName is the registrar's name as the registry wrote it in
	// this file. It differs between registries and from IANA's.
	ReportedName string `json:"reportedName"`
	// TotalDomains is the report's total-domains: the domains the registrar
	// sponsors in the TLD at the end of the month.
	TotalDomains int64                  `json:"totalDomains"`
	Class        RegistryReportRowClass `json:"class"`
}

// RegistryTransactionsReport is one per-registrar transactions report as
// parsed: one TLD, one month.
type RegistryTransactionsReport struct {
	// TLD is the TLD's A-label.
	TLD   string      `json:"tld"`
	Month ReportMonth `json:"month"`
	// ReportedTotal is total-domains of the file's Totals row: what the
	// registry says the rows add up to. The Totals row is never a row.
	ReportedTotal int64 `json:"reportedTotal"`
	// RowTotal is what the rows do add up to.
	RowTotal int64 `json:"rowTotal"`
	// Rows are the registrars, by IANA ID.
	Rows []RegistryReportRow `json:"rows"`
	// Problems say why the report must not be published. A report with any
	// is quarantined: stored, never shown and never replacing a published
	// one.
	Problems []string `json:"problems,omitempty"`
}

// NewRegistryTransactionsReport validates and classifies a parsed report.
// registrar answers whether IANA's list has an ID as a registrar (see
// RegistryReportRegistrars); with nil, no ID is one.
//
// It refuses rows that cannot be facts: an IANA ID below 1, a negative
// count, an ID listed twice, a name with a control character in it. It does not refuse a report whose rows do not
// add up to its reported total, or one that gives domains to an ID that is
// not a registrar: those are returned with Problems, for quarantine, so
// that what was received is kept and can be looked at.
//
// An unidentified ID with no domains is kept and is not a problem (it is
// listed by Flagged): it changes no total. The real files carry one, ID 1.
func NewRegistryTransactionsReport(tld string, month ReportMonth, reportedTotal int64, rows []RegistryReportRow, registrar func(ianaID int) bool) (*RegistryTransactionsReport, error) {
	name, err := NormalizeReferenceTLDName(tld)
	if err != nil {
		return nil, err
	}
	if !month.Valid() {
		return nil, fmt.Errorf("%w: %s", ErrReportMonthInvalid, month)
	}
	if reportedTotal < 0 {
		return nil, fmt.Errorf("%w: the reported total is %d", ErrRegistryReportRowInvalid, reportedTotal)
	}
	report := &RegistryTransactionsReport{TLD: name, Month: month, ReportedTotal: reportedTotal, Rows: make([]RegistryReportRow, 0, len(rows))}
	seen := make(map[int]bool, len(rows))
	for _, row := range rows {
		if row.IANAID < 1 {
			return nil, fmt.Errorf("%w: IANA ID %d", ErrRegistryReportRowInvalid, row.IANAID)
		}
		if row.TotalDomains < 0 {
			return nil, fmt.Errorf("%w: IANA ID %d has %d domains", ErrRegistryReportRowInvalid, row.IANAID, row.TotalDomains)
		}
		if seen[row.IANAID] {
			return nil, fmt.Errorf("%w: %d", ErrRegistryReportDuplicateRegistrar, row.IANAID)
		}
		seen[row.IANAID] = true
		row.ReportedName = strings.Join(strings.Fields(row.ReportedName), " ")
		if strings.IndexFunc(row.ReportedName, unicode.IsControl) >= 0 {
			return nil, fmt.Errorf("%w: IANA ID %d has a control character in its name", ErrRegistryReportRowInvalid, row.IANAID)
		}
		if len(row.ReportedName) > registryReportNameMax {
			return nil, fmt.Errorf("%w: IANA ID %d has a name of %d bytes", ErrRegistryReportRowInvalid, row.IANAID, len(row.ReportedName))
		}
		row.Class = ClassifyRegistryReportRow(row.IANAID, registrar != nil && registrar(row.IANAID))
		report.RowTotal += row.TotalDomains
		report.Rows = append(report.Rows, row)
	}
	sort.Slice(report.Rows, func(i, j int) bool { return report.Rows[i].IANAID < report.Rows[j].IANAID })

	if report.RowTotal != report.ReportedTotal {
		report.Problems = append(report.Problems, fmt.Sprintf("the rows add up to %d domains, the Totals row reports %d", report.RowTotal, report.ReportedTotal))
	}
	unidentified := 0
	for _, row := range report.Rows {
		if row.Class != RegistryReportRowUnidentified || row.TotalDomains == 0 {
			continue
		}
		if unidentified++; unidentified <= registryReportProblemsMax {
			report.Problems = append(report.Problems, fmt.Sprintf("IANA ID %d (%s) is not a registrar in IANA's list and has %d domains", row.IANAID, row.ReportedName, row.TotalDomains))
		}
	}
	if unidentified > registryReportProblemsMax {
		report.Problems = append(report.Problems, fmt.Sprintf("and %d more IDs that are not registrars in IANA's list", unidentified-registryReportProblemsMax))
	}
	return report, nil
}

// Reconciles reports whether the rows add up to the reported total.
func (r *RegistryTransactionsReport) Reconciles() bool {
	return r.RowTotal == r.ReportedTotal
}

// Quarantine reports whether the report must be kept from publication.
func (r *RegistryTransactionsReport) Quarantine() bool {
	return len(r.Problems) > 0
}

// Flagged lists the rows whose ID is not identified and that have no
// domains: kept, shown to whoever looks after the data, and no reason to
// hold the report back.
func (r *RegistryTransactionsReport) Flagged() []RegistryReportRow {
	var flagged []RegistryReportRow
	for _, row := range r.Rows {
		if row.Class == RegistryReportRowUnidentified && row.TotalDomains == 0 {
			flagged = append(flagged, row)
		}
	}
	return flagged
}
