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
	// Kind is the report: RegistryReportKindTransactions.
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
	// ReportedTotal and RowTotal are the report's (see
	// RegistryTransactionsReport); they differ only in a quarantined
	// version.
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
type ReceivedRegistryReport struct {
	File   RegistryReportFile
	Report *RegistryTransactionsReport
	// Body is the file as received, byte for byte. It is kept so that any
	// number shown can be reproduced.
	Body []byte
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
	tld, err := NormalizeReferenceTLDName(report.TLD)
	if err != nil {
		return nil, err
	}
	if tld != report.TLD {
		return nil, fmt.Errorf("%w: the report's TLD %q is not an A-label", ErrRegistryReportFileInvalid, report.TLD)
	}
	if !report.Month.Valid() {
		return nil, fmt.Errorf("%w: %s", ErrReportMonthInvalid, report.Month)
	}
	if len(body) == 0 {
		return nil, fmt.Errorf("%w: no bytes", ErrRegistryReportFileInvalid)
	}
	if len(body) > RegistryReportMaxBytes {
		return nil, fmt.Errorf("%w: %d bytes, more than %d", ErrRegistryReportFileInvalid, len(body), RegistryReportMaxBytes)
	}
	source := strings.TrimSpace(sourceURL)
	if len(source) > registryReportSourceURLMax {
		return nil, fmt.Errorf("%w: a source address of %d bytes", ErrRegistryReportFileInvalid, len(source))
	}
	if u, err := url.Parse(source); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("%w: the source %q is not an http or https address", ErrRegistryReportFileInvalid, sourceURL)
	}
	parser := strings.TrimSpace(parserVersion)
	if parser == "" || len(parser) > registryReportParserVersionMax {
		return nil, fmt.Errorf("%w: parser version %q", ErrRegistryReportFileInvalid, parserVersion)
	}
	if retrievedAt.IsZero() {
		return nil, fmt.Errorf("%w: no retrieval time", ErrRegistryReportFileInvalid)
	}
	sum := sha256.Sum256(body)
	file := RegistryReportFile{
		TLD: tld, Month: report.Month, Kind: RegistryReportKindTransactions,
		SHA256: hex.EncodeToString(sum[:]), ByteSize: int64(len(body)),
		SourceURL: source, RetrievedAt: retrievedAt.UTC(), ParserVersion: parser,
		State:         RegistryReportFilePublished,
		ReportedTotal: report.ReportedTotal, RowTotal: report.RowTotal,
	}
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
