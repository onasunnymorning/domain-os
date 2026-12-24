package entities

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"
)

// A registry report is stored as versioned files (ADR 0029 decision 4):
// one RegistryReportFile per file received for a TLD, month and kind, told
// apart by the SHA-256 of its bytes. This file holds what a version is,
// the four states it can be in and the moves between them. Storing is the
// repository's; which state a version may leave, and for which, is decided
// here and nowhere else.

// RegistryReportFileState is where one version of a report stands.
type RegistryReportFileState string

const (
	// RegistryReportFilePublished is the version Explore reads. There is
	// at most one per TLD, month and kind.
	RegistryReportFilePublished RegistryReportFileState = "published"
	// RegistryReportFileQuarantined is received and kept with its
	// problems: never shown, never replacing a published version.
	RegistryReportFileQuarantined RegistryReportFileState = "quarantined"
	// RegistryReportFileSuperseded was published until a later valid
	// version took its place.
	RegistryReportFileSuperseded RegistryReportFileState = "superseded"
	// RegistryReportFileWithdrawn was published until an administrator
	// took it back.
	RegistryReportFileWithdrawn RegistryReportFileState = "withdrawn"
)

const (
	// registryReportSourceURLMax bounds a version's source address, in
	// bytes.
	registryReportSourceURLMax = 512
	// registryReportParserVersionMax bounds a parser's version, in bytes.
	registryReportParserVersionMax = 32
)

var (
	// ErrRegistryReportFileInvalid refuses a report version that cannot be
	// stored: no bytes or too many, no report, a kind that is not read, a
	// source that is not an address, no parser version, no retrieval time.
	ErrRegistryReportFileInvalid = errors.New("invalid registry report file")
	// ErrRegistryReportFileState refuses a state that is not one of the
	// four.
	ErrRegistryReportFileState = errors.New("invalid registry report file state")
	// ErrRegistryReportFileTransition refuses a move a version's state does
	// not allow: only a published version is superseded or withdrawn, and
	// only a superseded one is published again.
	ErrRegistryReportFileTransition = errors.New("the registry report file's state does not allow this")
	// ErrRegistryReportFileNotFound is returned for a version that is not
	// stored.
	ErrRegistryReportFileNotFound = errors.New("registry report file not found")
)

// Valid reports whether s is one of the four states.
func (s RegistryReportFileState) Valid() bool {
	switch s {
	case RegistryReportFilePublished, RegistryReportFileQuarantined, RegistryReportFileSuperseded, RegistryReportFileWithdrawn:
		return true
	}
	return false
}

// ParseRegistryReportFileState reads a stored state, or returns
// ErrRegistryReportFileState.
func ParseRegistryReportFileState(raw string) (RegistryReportFileState, error) {
	s := RegistryReportFileState(raw)
	if !s.Valid() {
		return "", fmt.Errorf("%w: %q", ErrRegistryReportFileState, raw)
	}
	return s, nil
}

// RegistryReportFile is one version of one report: what was received,
// from where, how it was read and where it stands.
type RegistryReportFile struct {
	// ID is the version's identifier once stored; 0 before.
	ID int64 `json:"id"`
	// TLD is the TLD's A-label.
	TLD   string      `json:"tld"`
	Month ReportMonth `json:"month"`
	// Kind is the report: one of RegistryReportKinds.
	Kind string `json:"kind"`
	// Version counts the files received for the TLD, month and kind, from
	// 1, quarantined ones included; 0 before the version is stored.
	Version int `json:"version"`
	// SHA256 is the lower-case hex SHA-256 of the file's bytes.
	SHA256   string `json:"sha256"`
	ByteSize int64  `json:"byteSize"`
	// SourceURL is where the file was fetched from.
	SourceURL   string    `json:"sourceUrl"`
	RetrievedAt time.Time `json:"retrievedAt"`
	// ParserVersion names the parser that read the file, so a version read
	// by an older one can be found and read again.
	ParserVersion string                  `json:"parserVersion"`
	State         RegistryReportFileState `json:"state"`
	// ReportedTotal and RowTotal are a transactions report's (see
	// RegistryTransactionsReport); they differ only in a quarantined
	// version. Both are 0 for an activity report, which has no total.
	ReportedTotal int64 `json:"reportedTotal"`
	RowTotal      int64 `json:"rowTotal"`
	// Problems are why the version was quarantined; empty otherwise.
	Problems []string `json:"problems,omitempty"`
	// PublishedAt is when the version last became the published one: when
	// it was stored, or when it was published again because its successor
	// was withdrawn. Nil for a version that never was published.
	PublishedAt *time.Time `json:"publishedAt,omitempty"`
	// SupersededBy is the ID of the version that took this one's place;
	// nil unless the state is superseded.
	SupersededBy *int64 `json:"supersededBy,omitempty"`
	// WithdrawnAt is when an administrator took the version back.
	WithdrawnAt *time.Time `json:"withdrawnAt,omitempty"`
}

// ReceivedRegistryReport is a report file as received and parsed, ready to
// be stored: the version, the report read from it and the bytes themselves.
// Exactly one of Report and Activity is set, the one File.Kind names.
type ReceivedRegistryReport struct {
	File RegistryReportFile
	// Report is the per-registrar report of a transactions file.
	Report *RegistryTransactionsReport
	// Activity is the report of an activity file.
	Activity *RegistryActivityReport
	// Body is the file as received, byte for byte. It is kept so that any
	// number shown can be reproduced.
	Body []byte
}

// newRegistryReportFile makes the version of a file of one kind, published,
// from what every kind has: whose report it is, its bytes, where they came
// from and how they were read. It refuses what cannot be a version
// (ErrRegistryReportFileInvalid): a TLD that is not an A-label, no bytes or
// more than RegistryReportMaxBytes, a source that is not an http or https
// address, no parser version, no retrieval time.
func newRegistryReportFile(kind, reportTLD string, month ReportMonth, body []byte, sourceURL string, retrievedAt time.Time, parserVersion string) (RegistryReportFile, error) {
	tld, err := NormalizeReferenceTLDName(reportTLD)
	if err != nil {
		return RegistryReportFile{}, err
	}
	if tld != reportTLD {
		return RegistryReportFile{}, fmt.Errorf("%w: the report's TLD %q is not an A-label", ErrRegistryReportFileInvalid, reportTLD)
	}
	if !month.Valid() {
		return RegistryReportFile{}, fmt.Errorf("%w: %s", ErrReportMonthInvalid, month)
	}
	if len(body) == 0 {
		return RegistryReportFile{}, fmt.Errorf("%w: no bytes", ErrRegistryReportFileInvalid)
	}
	if len(body) > RegistryReportMaxBytes {
		return RegistryReportFile{}, fmt.Errorf("%w: %d bytes, more than %d", ErrRegistryReportFileInvalid, len(body), RegistryReportMaxBytes)
	}
	source := strings.TrimSpace(sourceURL)
	if len(source) > registryReportSourceURLMax {
		return RegistryReportFile{}, fmt.Errorf("%w: a source address of %d bytes", ErrRegistryReportFileInvalid, len(source))
	}
	if u, err := url.Parse(source); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return RegistryReportFile{}, fmt.Errorf("%w: the source %q is not an http or https address", ErrRegistryReportFileInvalid, sourceURL)
	}
	parser := strings.TrimSpace(parserVersion)
	if parser == "" || len(parser) > registryReportParserVersionMax {
		return RegistryReportFile{}, fmt.Errorf("%w: parser version %q", ErrRegistryReportFileInvalid, parserVersion)
	}
	if retrievedAt.IsZero() {
		return RegistryReportFile{}, fmt.Errorf("%w: no retrieval time", ErrRegistryReportFileInvalid)
	}
	sum := sha256.Sum256(body)
	return RegistryReportFile{
		TLD: tld, Month: month, Kind: kind,
		SHA256: hex.EncodeToString(sum[:]), ByteSize: int64(len(body)),
		SourceURL: source, RetrievedAt: retrievedAt.UTC(), ParserVersion: parser,
		State: RegistryReportFilePublished,
	}, nil
}

// NewReceivedRegistryReport makes the version for a parsed transactions
// report and the bytes it was parsed from. The version is quarantined when
// the report has problems and published otherwise; the repository gives it
// its number, and holds back its publication if these bytes were stored
// before.
//
// It refuses what cannot be a version (ErrRegistryReportFileInvalid): no
// report, no bytes or more than RegistryReportMaxBytes, a source that is
// not an http or https address, no parser version, no retrieval time.
func NewReceivedRegistryReport(report *RegistryTransactionsReport, body []byte, sourceURL string, retrievedAt time.Time, parserVersion string) (*ReceivedRegistryReport, error) {
	if report == nil {
		return nil, fmt.Errorf("%w: no report", ErrRegistryReportFileInvalid)
	}
	file, err := newRegistryReportFile(RegistryReportKindTransactions, report.TLD, report.Month, body, sourceURL, retrievedAt, parserVersion)
	if err != nil {
		return nil, err
	}
	file.ReportedTotal, file.RowTotal = report.ReportedTotal, report.RowTotal
	// Reconciles is asked as well as Quarantine, as NewExploreComparison
	// does: a report built by hand may differ in its totals and say nothing.
	if report.Quarantine() || !report.Reconciles() {
		file.State = RegistryReportFileQuarantined
		file.Problems = append([]string{}, report.Problems...)
		if len(file.Problems) == 0 {
			file.Problems = []string{fmt.Sprintf("the rows add up to %d domains, the Totals row reports %d", report.RowTotal, report.ReportedTotal)}
		}
	}
	return &ReceivedRegistryReport{File: file, Report: report, Body: body}, nil
}

// NewReceivedRegistryActivityReport makes the version for a parsed activity
// report and the bytes it was parsed from. An activity report has nothing
// to be checked against, so its version is always published; its totals
// are 0. It refuses what NewReceivedRegistryReport refuses.
func NewReceivedRegistryActivityReport(report *RegistryActivityReport, body []byte, sourceURL string, retrievedAt time.Time, parserVersion string) (*ReceivedRegistryReport, error) {
	if report == nil || len(report.Values) == 0 {
		return nil, fmt.Errorf("%w: no report", ErrRegistryReportFileInvalid)
	}
	file, err := newRegistryReportFile(RegistryReportKindActivity, report.TLD, report.Month, body, sourceURL, retrievedAt, parserVersion)
	if err != nil {
		return nil, err
	}
	return &ReceivedRegistryReport{File: file, Activity: report, Body: body}, nil
}

// Validate reports whether the parts still belong together, as
// NewReceivedRegistryReport or NewReceivedRegistryActivityReport made them:
// a version that is not stored yet, with the report its kind names and no
// other, published or quarantined as that report asks, with the digest and
// size of these bytes and the TLD and month of this report. The repository
// asks before it writes, so that a value put together or changed by hand
// cannot store a version in a state it never was in, or under another
// file's digest. It returns ErrRegistryReportFileInvalid.
func (r *ReceivedRegistryReport) Validate() error {
	if r == nil || (r.Report == nil && r.Activity == nil) {
		return fmt.Errorf("%w: nothing received", ErrRegistryReportFileInvalid)
	}
	f := r.File
	if f.ID != 0 || f.Version != 0 {
		return fmt.Errorf("%w: file %d, version %d, is stored already", ErrRegistryReportFileInvalid, f.ID, f.Version)
	}
	var (
		tld                     string
		month                   ReportMonth
		reportedTotal, rowTotal int64
	)
	want := RegistryReportFilePublished
	switch {
	case f.Kind == RegistryReportKindTransactions && r.Report != nil && r.Activity == nil:
		tld, month, reportedTotal, rowTotal = r.Report.TLD, r.Report.Month, r.Report.ReportedTotal, r.Report.RowTotal
		if r.Report.Quarantine() || !r.Report.Reconciles() {
			want = RegistryReportFileQuarantined
		}
	case f.Kind == RegistryReportKindActivity && r.Activity != nil && r.Report == nil:
		if len(r.Activity.Values) == 0 {
			return fmt.Errorf("%w: an activity report with no field", ErrRegistryReportFileInvalid)
		}
		tld, month = r.Activity.TLD, r.Activity.Month
	default:
		return fmt.Errorf("%w: kind %q does not name the report received", ErrRegistryReportFileInvalid, f.Kind)
	}
	if f.TLD == "" || f.TLD != tld || !f.Month.Valid() || f.Month != month {
		return fmt.Errorf("%w: the file is of %q %s, its report of %q %s", ErrRegistryReportFileInvalid, f.TLD, f.Month, tld, month)
	}
	sum := sha256.Sum256(r.Body)
	if len(r.Body) == 0 || f.ByteSize != int64(len(r.Body)) || f.SHA256 != hex.EncodeToString(sum[:]) {
		return fmt.Errorf("%w: the digest or size of %s %s is not that of its bytes", ErrRegistryReportFileInvalid, f.TLD, f.Month)
	}
	if f.State != want {
		return fmt.Errorf("%w: %s %s is received as %q, its report makes it %s", ErrRegistryReportFileInvalid, f.TLD, f.Month, f.State, want)
	}
	if f.ReportedTotal != reportedTotal || f.RowTotal != rowTotal {
		return fmt.Errorf("%w: the totals of %s %s are not its report's", ErrRegistryReportFileInvalid, f.TLD, f.Month)
	}
	if f.PublishedAt != nil || f.SupersededBy != nil || f.WithdrawnAt != nil {
		return fmt.Errorf("%w: %s %s has a history before it is stored", ErrRegistryReportFileInvalid, f.TLD, f.Month)
	}
	return nil
}

// PublishedRegistryReport is a published report with the version it was
// read from, so that every number can name its file (ADR 0029 decision 9).
type PublishedRegistryReport struct {
	File   RegistryReportFile          `json:"file"`
	Report *RegistryTransactionsReport `json:"report"`
}

// RegistryReportsOf returns the reports alone, as NewExploreComparison
// takes them.
func RegistryReportsOf(published []PublishedRegistryReport) []*RegistryTransactionsReport {
	reports := make([]*RegistryTransactionsReport, 0, len(published))
	for _, p := range published {
		reports = append(reports, p.Report)
	}
	return reports
}

// Supersede moves a published version to superseded, its place taken by
// the version with ID by. Any other state returns
// ErrRegistryReportFileTransition.
func (f *RegistryReportFile) Supersede(by int64) error {
	if f.State != RegistryReportFilePublished {
		return f.refused(RegistryReportFileSuperseded)
	}
	if by <= 0 || by == f.ID {
		return fmt.Errorf("%w: version %d of %s %s cannot be superseded by file %d", ErrRegistryReportFileInvalid, f.Version, f.TLD, f.Month, by)
	}
	f.State = RegistryReportFileSuperseded
	f.SupersededBy = &by
	return nil
}

// Withdraw moves a published version to withdrawn. Any other state
// returns ErrRegistryReportFileTransition.
func (f *RegistryReportFile) Withdraw(at time.Time) error {
	if f.State != RegistryReportFilePublished {
		return f.refused(RegistryReportFileWithdrawn)
	}
	at = at.UTC()
	f.State = RegistryReportFileWithdrawn
	f.WithdrawnAt = &at
	return nil
}

// Republish makes a superseded version the published one again, which is
// what happens to the predecessor of a version that is withdrawn. Any
// other state returns ErrRegistryReportFileTransition: a quarantined
// version is never published, and a withdrawn one stays withdrawn.
func (f *RegistryReportFile) Republish(at time.Time) error {
	if f.State != RegistryReportFileSuperseded {
		return f.refused(RegistryReportFilePublished)
	}
	at = at.UTC()
	f.State = RegistryReportFilePublished
	f.SupersededBy = nil
	f.PublishedAt = &at
	return nil
}

func (f *RegistryReportFile) refused(to RegistryReportFileState) error {
	return fmt.Errorf("%w: version %d of %s %s is %s and cannot become %s", ErrRegistryReportFileTransition, f.Version, f.TLD, f.Month, f.State, to)
}

// RegistryReportStored is what storing a received report did.
type RegistryReportStored struct {
	// File is the stored version: the new one, or the one that already had
	// these bytes.
	File RegistryReportFile `json:"file"`
	// Created is false when these bytes were stored before for the TLD,
	// month and kind: nothing was written, and File is as it was, in
	// whatever state it has come to since.
	Created bool `json:"created"`
	// Superseded is the version File took the place of, if any.
	Superseded *RegistryReportFile `json:"superseded,omitempty"`
}

// RegistryReportWithdrawn is what withdrawing a version did.
type RegistryReportWithdrawn struct {
	File RegistryReportFile `json:"file"`
	// Republished is the predecessor that is published again; nil when
	// there was none, and the month is left with no published version.
	Republished *RegistryReportFile `json:"republished,omitempty"`
}

// RegistryReportCoverage is what is stored of one report for one TLD and
// month: every version received, and which of them is published.
type RegistryReportCoverage struct {
	TLD   string      `json:"tld"`
	Month ReportMonth `json:"month"`
	Kind  string      `json:"kind"`
	// State is published when a version is; otherwise the state of the
	// latest version, which says why there is none: quarantined or
	// withdrawn.
	State RegistryReportFileState `json:"state"`
	// Published is the published version, nil when there is none.
	Published *RegistryReportFile `json:"published,omitempty"`
	// Versions are all the versions, oldest first.
	Versions []RegistryReportFile `json:"versions"`
}

// NewRegistryReportCoverage groups versions into coverage per TLD, month
// and kind, ordered by TLD, then month, then kind. It returns
// ErrRegistryReportFileInvalid when two versions of one report are
// published, which the database does not allow.
func NewRegistryReportCoverage(files []RegistryReportFile) ([]RegistryReportCoverage, error) {
	sorted := append([]RegistryReportFile{}, files...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		switch {
		case a.TLD != b.TLD:
			return a.TLD < b.TLD
		case a.Month != b.Month:
			return a.Month.Before(b.Month)
		case a.Kind != b.Kind:
			return a.Kind < b.Kind
		}
		return a.Version < b.Version
	})
	coverage := []RegistryReportCoverage{}
	for _, f := range sorted {
		if !f.State.Valid() {
			return nil, fmt.Errorf("%w: %q for version %d of %s %s", ErrRegistryReportFileState, f.State, f.Version, f.TLD, f.Month)
		}
		last := len(coverage) - 1
		if last < 0 || coverage[last].TLD != f.TLD || coverage[last].Month != f.Month || coverage[last].Kind != f.Kind {
			coverage = append(coverage, RegistryReportCoverage{TLD: f.TLD, Month: f.Month, Kind: f.Kind, Versions: []RegistryReportFile{}})
			last++
		}
		c := &coverage[last]
		c.Versions = append(c.Versions, f)
		if f.State != RegistryReportFilePublished {
			if c.Published == nil {
				c.State = f.State
			}
			continue
		}
		if c.Published != nil {
			return nil, fmt.Errorf("%w: versions %d and %d of %s %s are both published", ErrRegistryReportFileInvalid, c.Published.Version, f.Version, f.TLD, f.Month)
		}
		published := f
		c.Published = &published
		c.State = RegistryReportFilePublished
	}
	return coverage, nil
}

// RegistryReportSeries sums up what is stored of one kind of report for
// one TLD: how many months, from when to when, and how many versions are
// in each state. It is what an administrator's overview lists, so that
// every version need not be read to show it.
type RegistryReportSeries struct {
	// TLD is the TLD's A-label.
	TLD  string `json:"tld"`
	Kind string `json:"kind"`
	// Months is how many months have at least one version.
	Months int         `json:"months"`
	First  ReportMonth `json:"first"`
	Latest ReportMonth `json:"latest"`
	// Versions counts every version; the four that follow count them by
	// state. Published is also the number of months that can be shown.
	Versions    int `json:"versions"`
	Published   int `json:"published"`
	Quarantined int `json:"quarantined"`
	Superseded  int `json:"superseded"`
	Withdrawn   int `json:"withdrawn"`
	// LastRetrievedAt is when the newest of the versions was fetched.
	LastRetrievedAt time.Time `json:"lastRetrievedAt"`
}

// RegistryReportFileDetail is one version with what was read from it: the
// registrars' rows of a transactions report, or the fields of an activity
// report.
type RegistryReportFileDetail struct {
	File RegistryReportFile `json:"file"`
	// Rows are a transactions report's registrars, by IANA ID.
	Rows []RegistryReportRow `json:"rows,omitempty"`
	// Values are an activity report's fields, in the order of its header.
	Values []RegistryActivityValue `json:"values,omitempty"`
}
