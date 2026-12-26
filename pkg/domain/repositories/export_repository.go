package repositories

import (
	"context"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// ExportRepository stores background list exports (ADR 0031): the record
// of each, and its file as numbered parts.
type ExportRepository interface {
	// Create stores a new export.
	Create(ctx context.Context, export *entities.Export) error
	// Get reads an export by ID; entities.ErrExportNotFound when there is
	// none.
	Get(ctx context.Context, id string) (*entities.Export, error)
	// ListByRequester reads the exports one requester asked for, newest
	// first, up to size, starting after cursor (empty for the first page).
	// It returns the cursor of the page after, empty when there is none.
	ListByRequester(ctx context.Context, requestedBy, cursor string, size int) ([]*entities.Export, string, error)
	// Save stores the export's state, error and times. It does not touch
	// the progress AppendPart writes.
	Save(ctx context.Context, export *entities.Export) error
	// AppendPart stores the export's newest part and the progress the
	// export already carries (rows, parts, cursor) in one transaction. The
	// part must be the next one: entities.ErrExportPartOutOfOrder otherwise,
	// with nothing written.
	AppendPart(ctx context.Context, export *entities.Export, data []byte) error
	// Part reads one part of an export's file, counted from 0.
	Part(ctx context.Context, id string, seq int) ([]byte, error)
	// DeleteExpiredParts removes the parts of exports whose file has
	// expired, and of failed exports older than the retention. It returns
	// how many parts went.
	DeleteExpiredParts(ctx context.Context, now time.Time) (int64, error)
}
