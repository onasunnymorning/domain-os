package entities

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
)

// A list export (ADR 0031): the rows a list's filter matches, as CSV. A
// small one is answered by the API in the request that asked for it; a
// large one is recorded as an Export and written by the worker.

// ExportKind names the list an export reads.
type ExportKind string

const (
	ExportKindDomains    ExportKind = "domains"
	ExportKindRegistrars ExportKind = "registrars"
	ExportKindContacts   ExportKind = "contacts"
	ExportKindHosts      ExportKind = "hosts"
)

// ExportKinds are the lists that can be exported.
var ExportKinds = []ExportKind{ExportKindDomains, ExportKindRegistrars, ExportKindContacts, ExportKindHosts}

// ExportState is where a background export is.
type ExportState string

const (
	// ExportPending: recorded, not yet picked up by the worker.
	ExportPending ExportState = "pending"
	// ExportRunning: the worker is writing it.
	ExportRunning ExportState = "running"
	// ExportCompleted: the file is whole and can be fetched until it expires.
	ExportCompleted ExportState = "completed"
	// ExportFailed: it stopped; Error says why.
	ExportFailed ExportState = "failed"
)

const (
	// ExportDirectRowsDefault is the most rows the API exports in the
	// request itself unless EXPORT_DIRECT_ROWS says otherwise.
	ExportDirectRowsDefault = 10_000
	// ExportDirectRowsMax bounds that setting: a direct export is held in
	// memory once.
	ExportDirectRowsMax = 50_000
	// ExportPageSize is how many rows an export reads at a time.
	ExportPageSize = 1_000
	// ExportMaxRows is where a background export stops.
	ExportMaxRows = 5_000_000
	// ExportRetention is how long a completed export's file is kept.
	ExportRetention = 7 * 24 * time.Hour
)

var (
	// ErrExportKindUnknown: no list of that name can be exported.
	ErrExportKindUnknown = errors.New("this list cannot be exported")
	// ErrExportInvalid: an export was built without something it needs.
	ErrExportInvalid = errors.New("invalid export")
	// ErrExportNotFound: no export has that ID, or it is someone else's.
	ErrExportNotFound = errors.New("export not found")
	// ErrExportNotStarted: the export could not be handed to the worker.
	ErrExportNotStarted = errors.New("the export could not be started")
	// ErrExportNotReady: the file was asked for before the export completed.
	ErrExportNotReady = errors.New("the export has not completed")
	// ErrExportExpired: the file was kept for ExportRetention and is gone.
	ErrExportExpired = errors.New("the export's file has expired")
	// ErrExportTooLarge: the filter matches more than ExportMaxRows.
	ErrExportTooLarge = errors.New("the export matches more rows than one export may hold")
	// ErrExportTransition: the export is not in a state the step starts from.
	ErrExportTransition = errors.New("the export is not in a state that allows this")
	// ErrExportPartOutOfOrder: a part was written that is not the next one.
	ErrExportPartOutOfOrder = errors.New("the export part is not the next one")
)

// Export is a background export: who asked for which list with which
// filter, and how far the worker has got.
type Export struct {
	ID   string     `json:"id"`
	Kind ExportKind `json:"kind"`
	// Filter is the list's own filter, as the JSON its source reads back.
	Filter json.RawMessage `json:"filter"`
	// Criteria is the same filter in words, a phrase per criterion, as it
	// was when the export was asked for: what the Exports menu and the
	// first line of the file show. Empty for the whole list; nil (null in
	// the API) on an export recorded before criteria were kept, whose
	// filters are not known in words.
	Criteria    []string    `json:"criteria"`
	RequestedBy string      `json:"requestedBy"`
	State       ExportState `json:"state"`
	// Rows is how many rows have been written so far.
	Rows int64 `json:"rows"`
	// Bytes is the size of the file written so far, uncompressed.
	Bytes int64 `json:"bytes"`
	// Parts is how many parts of the file are stored, and Cursor where the
	// next page starts: what a retry carries on from.
	Parts  int    `json:"-"`
	Cursor string `json:"-"`
	// Error says why a failed export stopped.
	Error       string     `json:"error,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	StartedAt   *time.Time `json:"startedAt,omitempty"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
	// ExpiresAt is until when a completed export's file can be fetched.
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
}

// ParseExportKind reads a list's name.
func ParseExportKind(s string) (ExportKind, error) {
	for _, k := range ExportKinds {
		if string(k) == s {
			return k, nil
		}
	}
	return "", fmt.Errorf("%w: %q", ErrExportKindUnknown, s)
}

// NewExport records a request for a background export. filter is the list's
// filter as JSON and criteria the same filter in words; requestedBy may be
// empty where requests carry no identity.
func NewExport(id string, kind ExportKind, filter json.RawMessage, criteria []string, requestedBy string, now time.Time) (*Export, error) {
	if strings.TrimSpace(id) == "" {
		return nil, fmt.Errorf("%w: no ID", ErrExportInvalid)
	}
	if _, err := ParseExportKind(string(kind)); err != nil {
		return nil, err
	}
	if !json.Valid(filter) {
		return nil, fmt.Errorf("%w: the filter is not JSON", ErrExportInvalid)
	}
	if criteria == nil {
		criteria = []string{}
	}
	return &Export{ID: id, Kind: kind, Filter: filter, Criteria: criteria, RequestedBy: requestedBy, State: ExportPending, CreatedAt: now.UTC()}, nil
}

// Begin marks the export as being written. A running export may begin
// again: that is a retry, which carries on from Parts and Cursor.
func (e *Export) Begin(now time.Time) error {
	if e.State != ExportPending && e.State != ExportRunning {
		return fmt.Errorf("%w: %s", ErrExportTransition, e.State)
	}
	e.State = ExportRunning
	if e.StartedAt == nil {
		t := now.UTC()
		e.StartedAt = &t
	}
	return nil
}

// Wrote records one more stored part of rows rows and size bytes of file,
// and where the page after it starts (empty after the last page).
func (e *Export) Wrote(rows int, size int, nextCursor string) error {
	if e.State != ExportRunning {
		return fmt.Errorf("%w: %s", ErrExportTransition, e.State)
	}
	if e.Rows+int64(rows) > ExportMaxRows {
		return fmt.Errorf("%w (%d)", ErrExportTooLarge, ExportMaxRows)
	}
	e.Rows += int64(rows)
	e.Bytes += int64(size)
	e.Parts++
	e.Cursor = nextCursor
	return nil
}

// PagesLeft reports whether a running export still has a page to read:
// nothing is written yet, or the last part named a next page.
func (e *Export) PagesLeft() bool {
	return e.Parts == 0 || e.Cursor != ""
}

// Complete marks the file whole; it can be fetched for ExportRetention.
func (e *Export) Complete(now time.Time) error {
	if e.State != ExportRunning {
		return fmt.Errorf("%w: %s", ErrExportTransition, e.State)
	}
	done, expires := now.UTC(), now.UTC().Add(ExportRetention)
	e.State, e.CompletedAt, e.ExpiresAt = ExportCompleted, &done, &expires
	return nil
}

// Fail marks the export stopped. A completed export stays completed.
func (e *Export) Fail(reason string, now time.Time) error {
	if e.State == ExportCompleted {
		return fmt.Errorf("%w: %s", ErrExportTransition, e.State)
	}
	done := now.UTC()
	e.State, e.Error, e.CompletedAt = ExportFailed, reason, &done
	return nil
}

// Fetchable says whether the file can be read now: nil, or why not.
func (e *Export) Fetchable(now time.Time) error {
	if e.State != ExportCompleted {
		return fmt.Errorf("%w: it is %s", ErrExportNotReady, e.State)
	}
	if e.ExpiresAt != nil && !now.Before(*e.ExpiresAt) {
		return ErrExportExpired
	}
	return nil
}

// FileName is the name the export's file is offered under.
func (e *Export) FileName() string {
	return ExportFileName(e.Kind, e.CreatedAt)
}

// ExportFileName names an export of kind made at a time.
func ExportFileName(kind ExportKind, at time.Time) string {
	return fmt.Sprintf("%s-%s.csv", kind, at.UTC().Format("20060102-150405"))
}

// exportNoteBreak reports the characters taken out of a criterion in an
// export's note: what ends a line (control characters, and the Unicode line
// and paragraph separators), what separates cells in a spreadsheet (comma,
// semicolon; a tab is a control character), and the bar the note itself puts
// between criteria.
func exportNoteBreak(r rune) bool {
	return unicode.IsControl(r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r) || r == ',' || r == ';' || r == '|'
}

// ExportNote is the first line of an export's file: which list it is, when
// it was asked for and the filters it was made with, behind a "#" so that it
// reads as a comment and not as a row. Empty criteria are the whole list;
// nil criteria are not known (an export recorded before they were kept), and
// the note then says nothing about filters rather than that there were none.
//
// Criteria carry values that came from outside (a name searched for). A
// spreadsheet opens the line as a row, so such a value must not be able to
// end the line, start a cell of its own, where it could be run as a formula,
// or pass for another criterion: exportNoteBreak names what is taken out of
// it, and the line itself has no cell separator.
func ExportNote(kind ExportKind, at time.Time, criteria []string) string {
	note := fmt.Sprintf("# %s export. Asked for %s.", kind, at.UTC().Format("2006-01-02 15:04 UTC"))
	switch {
	case criteria == nil:
	case len(criteria) == 0:
		note += " Filters: none (the whole list)"
	default:
		clean := make([]string, len(criteria))
		for i, c := range criteria {
			// What is taken out leaves a space, and runs of spaces one.
			clean[i] = strings.Join(strings.Fields(strings.Join(strings.FieldsFunc(c, exportNoteBreak), " ")), " ")
		}
		note += " Filters: " + strings.Join(clean, " | ")
	}
	return note + "\n"
}

// ExportCell makes a value safe as a CSV cell. A spreadsheet runs a cell
// that starts with =, +, - or @ (or a tab or carriage return before one) as
// a formula, and these values come from outside: a registrar's name, a
// domain's. Such a value is led with an apostrophe so it stays text.
func ExportCell(v string) string {
	if v == "" {
		return v
	}
	switch v[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + v
	}
	return v
}

// ExportFile is a whole export held in memory: what a direct export answers
// with.
type ExportFile struct {
	Name string
	Rows int
	Body []byte
}

// ExportAnswer is what asking for an export gives: the file itself when it
// was small enough to write at once, or the record of the background export
// that will write it. Exactly one is set.
type ExportAnswer struct {
	File   *ExportFile
	Export *Export
}
