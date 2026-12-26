package services

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/repositories"
)

// ExportService implements interfaces.ExportService (ADR 0031).
type ExportService struct {
	repo       repositories.ExportRepository
	sources    map[entities.ExportKind]interfaces.ExportSource
	starter    interfaces.ExportStarter
	directRows int
	now        func() time.Time
	newID      func() string
}

var _ interfaces.ExportService = (*ExportService)(nil)

// ExportOption configures an ExportService.
type ExportOption func(*ExportService)

// WithExportStarter gives the service the way to hand an export to the
// worker. Without one, an export over the cutoff is refused.
func WithExportStarter(starter interfaces.ExportStarter) ExportOption {
	return func(s *ExportService) { s.starter = starter }
}

// WithExportDirectRows sets the cutoff: the most rows exported in the
// request itself. Out of range, it is brought to the nearest bound.
func WithExportDirectRows(rows int) ExportOption {
	return func(s *ExportService) {
		switch {
		case rows < 1:
			s.directRows = entities.ExportDirectRowsDefault
		case rows > entities.ExportDirectRowsMax:
			s.directRows = entities.ExportDirectRowsMax
		default:
			s.directRows = rows
		}
	}
}

// WithExportClock sets the clock and the ID generator (tests).
func WithExportClock(now func() time.Time, newID func() string) ExportOption {
	return func(s *ExportService) { s.now, s.newID = now, newID }
}

// NewExportService builds the service over the sources given: the lists
// that can be exported.
func NewExportService(repo repositories.ExportRepository, sources []interfaces.ExportSource, opts ...ExportOption) *ExportService {
	s := &ExportService{
		repo:       repo,
		sources:    make(map[entities.ExportKind]interfaces.ExportSource, len(sources)),
		directRows: entities.ExportDirectRowsDefault,
		now:        func() time.Time { return time.Now().UTC() },
		newID:      uuid.NewString,
	}
	for _, src := range sources {
		s.sources[src.Kind()] = src
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func (s *ExportService) source(kind entities.ExportKind) (interfaces.ExportSource, error) {
	src, ok := s.sources[kind]
	if !ok {
		return nil, fmt.Errorf("%w: %q", entities.ErrExportKindUnknown, kind)
	}
	return src, nil
}

// exportCSV writes rows as CSV. The first part of a file is given its note
// (entities.ExportNote) and the header, which lead it; later parts neither.
func exportCSV(w io.Writer, note string, header []string, rows [][]string) error {
	if note != "" {
		if _, err := io.WriteString(w, note); err != nil {
			return err
		}
	}
	cw := csv.NewWriter(w)
	if header != nil {
		if err := cw.Write(header); err != nil {
			return err
		}
	}
	for _, row := range rows {
		safe := make([]string, len(row))
		for i, cell := range row {
			safe[i] = entities.ExportCell(cell)
		}
		if err := cw.Write(safe); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// Request implements interfaces.ExportService.
func (s *ExportService) Request(ctx context.Context, kind entities.ExportKind, filter interfaces.ExportFilter, requestedBy string) (*entities.ExportAnswer, error) {
	src, err := s.source(kind)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(filter)
	if err != nil {
		return nil, fmt.Errorf("%w: the filter cannot be carried: %w", entities.ErrExportInvalid, err)
	}

	// Known and empty for the whole list: nil would mean "not known".
	criteria := []string{}
	if filter != nil {
		criteria = append(criteria, filter.Describe()...)
	}
	now := s.now()

	// The direct attempt is the export when it fits (ADR 0031, decision 2).
	var (
		body   bytes.Buffer
		total  int
		cursor string
		fits   = true
	)
	if err := exportCSV(&body, entities.ExportNote(kind, now, criteria), src.Header(), nil); err != nil {
		return nil, fmt.Errorf("writing the export: %w", err)
	}
	for {
		rows, next, err := src.Page(ctx, raw, cursor, entities.ExportPageSize)
		if err != nil {
			return nil, fmt.Errorf("reading %s for export: %w", kind, err)
		}
		total += len(rows)
		if total > s.directRows {
			fits = false
			break
		}
		if err := exportCSV(&body, "", nil, rows); err != nil {
			return nil, fmt.Errorf("writing the export: %w", err)
		}
		if next == "" {
			break
		}
		if len(rows) == 0 {
			return nil, fmt.Errorf("reading %s for export: an empty page named a next page", kind)
		}
		cursor = next
	}
	if fits {
		return &entities.ExportAnswer{File: &entities.ExportFile{Name: entities.ExportFileName(kind, now), Rows: total, Body: body.Bytes()}}, nil
	}

	if s.starter == nil {
		return nil, fmt.Errorf("%w: this process cannot reach the worker", entities.ErrExportNotStarted)
	}
	export, err := entities.NewExport(s.newID(), kind, raw, criteria, requestedBy, now)
	if err != nil {
		return nil, err
	}
	if err := s.repo.Create(ctx, export); err != nil {
		return nil, err
	}
	if err := s.starter.StartExport(ctx, export.ID); err != nil {
		// The record stays, as failed: nothing will ever pick it up.
		reason := fmt.Errorf("%w: %w", entities.ErrExportNotStarted, err)
		if failErr := export.Fail(reason.Error(), s.now()); failErr == nil {
			if saveErr := s.repo.Save(ctx, export); saveErr != nil {
				return nil, fmt.Errorf("%w (and the export could not be marked failed: %w)", reason, saveErr)
			}
		}
		return nil, reason
	}
	return &entities.ExportAnswer{Export: export}, nil
}

// Get implements interfaces.ExportService.
func (s *ExportService) Get(ctx context.Context, id, requestedBy string) (*entities.Export, error) {
	export, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if export.RequestedBy != requestedBy {
		return nil, entities.ErrExportNotFound
	}
	return export, nil
}

// List implements interfaces.ExportService.
func (s *ExportService) List(ctx context.Context, requestedBy, cursor string, size int) ([]*entities.Export, string, error) {
	return s.repo.ListByRequester(ctx, requestedBy, cursor, size)
}

// WriteFile implements interfaces.ExportService.
func (s *ExportService) WriteFile(ctx context.Context, id, requestedBy string, w io.Writer) error {
	export, err := s.Get(ctx, id, requestedBy)
	if err != nil {
		return err
	}
	if err := export.Fetchable(s.now()); err != nil {
		return err
	}
	for seq := 0; seq < export.Parts; seq++ {
		data, err := s.repo.Part(ctx, export.ID, seq)
		if err != nil {
			return err
		}
		zr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return fmt.Errorf("reading part %d of export %s: %w", seq, export.ID, err)
		}
		// A part is one page of rows: bounded by ExportPageSize.
		if _, err := io.Copy(w, zr); err != nil { //nolint:gosec // G110: the part was written by Run from one bounded page, not received from outside
			return fmt.Errorf("writing part %d of export %s: %w", seq, export.ID, err)
		}
		if err := zr.Close(); err != nil {
			return fmt.Errorf("reading part %d of export %s: %w", seq, export.ID, err)
		}
	}
	return nil
}

// Run implements interfaces.ExportService.
func (s *ExportService) Run(ctx context.Context, id string, beat func(rows int64)) (*entities.Export, error) {
	export, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if export.State == entities.ExportCompleted {
		return export, nil
	}
	src, err := s.source(export.Kind)
	if err != nil {
		return nil, err
	}
	if err := export.Begin(s.now()); err != nil {
		return nil, err
	}
	if err := s.repo.Save(ctx, export); err != nil {
		return nil, err
	}
	// Expired files go when the next export runs (ADR 0031, decision 4).
	if _, err := s.repo.DeleteExpiredParts(ctx, s.now()); err != nil {
		return nil, err
	}

	for export.PagesLeft() {
		rows, next, err := src.Page(ctx, export.Filter, export.Cursor, entities.ExportPageSize)
		if err != nil {
			return nil, fmt.Errorf("reading %s for export %s: %w", export.Kind, export.ID, err)
		}
		if len(rows) == 0 && next != "" {
			return nil, fmt.Errorf("reading %s for export %s: an empty page named a next page", export.Kind, export.ID)
		}
		var (
			note   string
			header []string
		)
		if export.Parts == 0 {
			note, header = entities.ExportNote(export.Kind, export.CreatedAt, export.Criteria), src.Header()
		}
		var plain, part bytes.Buffer
		if err := exportCSV(&plain, note, header, rows); err != nil {
			return nil, fmt.Errorf("writing export %s: %w", export.ID, err)
		}
		size := plain.Len()
		zw := gzip.NewWriter(&part)
		if _, err := zw.Write(plain.Bytes()); err != nil {
			return nil, fmt.Errorf("writing export %s: %w", export.ID, err)
		}
		if err := zw.Close(); err != nil {
			return nil, fmt.Errorf("writing export %s: %w", export.ID, err)
		}
		if err := export.Wrote(len(rows), size, next); err != nil {
			return nil, err
		}
		if err := s.repo.AppendPart(ctx, export, part.Bytes()); err != nil {
			return nil, err
		}
		if beat != nil {
			beat(export.Rows)
		}
	}

	if err := export.Complete(s.now()); err != nil {
		return nil, err
	}
	if err := s.repo.Save(ctx, export); err != nil {
		return nil, err
	}
	return export, nil
}

// Fail implements interfaces.ExportService.
func (s *ExportService) Fail(ctx context.Context, id, reason string) error {
	export, err := s.repo.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := export.Fail(reason, s.now()); err != nil {
		return err
	}
	return s.repo.Save(ctx, export)
}
