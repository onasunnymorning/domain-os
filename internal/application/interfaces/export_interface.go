package interfaces

import (
	"context"
	"encoding/json"
	"io"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// ExportSource is what makes a list exportable (ADR 0031, decision 5): its
// header, and the page after a cursor for a filter, as rows of text. The
// filter is the list's own filter type as JSON, as ExportService.Request
// stored it. Nothing else about the list is known to the export framework.
type ExportSource interface {
	Kind() entities.ExportKind
	Header() []string
	// Page reads up to size rows starting after cursor (empty for the
	// first page) and returns the cursor of the page after it, empty when
	// there is none.
	Page(ctx context.Context, filter json.RawMessage, cursor string, size int) (rows [][]string, next string, err error)
}

// ExportFilter is a list's filter value as an export takes it: it is carried
// as JSON, and it says in words what it narrows the list to, a phrase per
// criterion, so an export can be marked with the filters it was made with.
type ExportFilter interface {
	Describe() []string
}

// ExportStarter hands a recorded export to the worker. The admin API's
// implementation starts the ExportList workflow; tests use a fake.
type ExportStarter interface {
	StartExport(ctx context.Context, exportID string) error
}

// ExportService exports lists (ADR 0031): at once when the rows fit under
// the cutoff, through the worker when they do not.
type ExportService interface {
	// Request exports the rows of kind that filter matches. filter is the
	// list's filter value, or nil for the whole list; it is carried as JSON,
	// and its description is written on the first line of the file and
	// kept on the record. The answer is the file,
	// or the record of a background export that has been handed to the
	// worker. entities.ErrExportKindUnknown for a list with no source;
	// entities.ErrExportNotStarted when the worker could not be reached.
	Request(ctx context.Context, kind entities.ExportKind, filter ExportFilter, requestedBy string) (*entities.ExportAnswer, error)
	// Get reads a background export. An export someone else asked for is
	// entities.ErrExportNotFound.
	Get(ctx context.Context, id, requestedBy string) (*entities.Export, error)
	// List reads the background exports a requester asked for, newest
	// first, a page at a time.
	List(ctx context.Context, requestedBy, cursor string, size int) ([]*entities.Export, string, error)
	// WriteFile writes a completed export's file to w, in order.
	// entities.ErrExportNotReady or entities.ErrExportExpired when it
	// cannot be fetched; nothing is written then.
	WriteFile(ctx context.Context, id, requestedBy string, w io.Writer) error
	// Run writes a background export, carrying on from what is stored. It
	// is the worker's; beat is called after every stored part with the rows
	// written so far, and may be nil.
	Run(ctx context.Context, id string, beat func(rows int64)) (*entities.Export, error)
	// Fail marks an export stopped, with the reason.
	Fail(ctx context.Context, id, reason string) error
}
