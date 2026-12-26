package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// Background list exports (ADR 0031). Two tables, both additive (ADR 0010):
// a row per export, and its file as one compressed part per page read.

// ExportRecord is one background export: exports.
type ExportRecord struct {
	ID     string `gorm:"primaryKey;size:36"`
	Kind   string `gorm:"size:32;not null"`
	Filter string `gorm:"type:text;not null"`
	// Criteria is the filter in words, as a JSON array. Added after the
	// table (ADR 0010), so it is nullable: a row from before it holds
	// NULL, which reads as criteria that are not known, not as none.
	Criteria    *string `gorm:"type:text"`
	RequestedBy string  `gorm:"size:255;not null;index;index:idx_exports_requester_created,priority:1"`
	State       string  `gorm:"size:16;not null;check:state IN ('pending','running','completed','failed')"`
	// RowCount, PartCount and NextCursor are what a retry carries on from.
	RowCount    int64     `gorm:"not null"`
	ByteCount   int64     `gorm:"not null;default:0"`
	PartCount   int       `gorm:"not null"`
	NextCursor  string    `gorm:"type:text;not null"`
	Error       string    `gorm:"type:text;not null"`
	CreatedAt   time.Time `gorm:"index:idx_exports_requester_created,priority:2"`
	StartedAt   *time.Time
	CompletedAt *time.Time
	ExpiresAt   *time.Time `gorm:"index"`
}

func (ExportRecord) TableName() string { return "exports" }

// ExportPartRecord is one part of an export's file: export_parts.
type ExportPartRecord struct {
	ExportID string `gorm:"primaryKey;size:36"`
	Seq      int    `gorm:"primaryKey;autoIncrement:false"`
	Data     []byte `gorm:"type:bytea;not null"`
}

func (ExportPartRecord) TableName() string { return "export_parts" }

// ExportRepository is the Postgres repositories.ExportRepository.
type ExportRepository struct{ db *gorm.DB }

// NewExportRepository returns the repository on db.
func NewExportRepository(db *gorm.DB) *ExportRepository { return &ExportRepository{db: db} }

func exportRecord(e *entities.Export) ExportRecord {
	// Nil criteria (not known) stay NULL; a list of strings always marshals.
	var criteria *string
	if e.Criteria != nil {
		if b, err := json.Marshal(e.Criteria); err == nil {
			text := string(b)
			criteria = &text
		}
	}
	return ExportRecord{
		ID: e.ID, Kind: string(e.Kind), Filter: string(e.Filter), Criteria: criteria, RequestedBy: e.RequestedBy, State: string(e.State),
		RowCount: e.Rows, ByteCount: e.Bytes, PartCount: e.Parts, NextCursor: e.Cursor, Error: e.Error,
		CreatedAt: e.CreatedAt, StartedAt: e.StartedAt, CompletedAt: e.CompletedAt, ExpiresAt: e.ExpiresAt,
	}
}

func (r ExportRecord) export() *entities.Export {
	// NULL, or anything exportRecord did not write, reads as criteria that
	// are not known rather than failing the read of the export.
	var criteria []string
	if r.Criteria != nil {
		if err := json.Unmarshal([]byte(*r.Criteria), &criteria); err != nil {
			criteria = nil
		} else if criteria == nil {
			criteria = []string{}
		}
	}
	return &entities.Export{
		ID: r.ID, Kind: entities.ExportKind(r.Kind), Filter: json.RawMessage(r.Filter), Criteria: criteria, RequestedBy: r.RequestedBy,
		State: entities.ExportState(r.State), Rows: r.RowCount, Bytes: r.ByteCount, Parts: r.PartCount, Cursor: r.NextCursor, Error: r.Error,
		CreatedAt: r.CreatedAt.UTC(), StartedAt: utcPtr(r.StartedAt), CompletedAt: utcPtr(r.CompletedAt), ExpiresAt: utcPtr(r.ExpiresAt),
	}
}

// Create implements repositories.ExportRepository.
func (r *ExportRepository) Create(ctx context.Context, export *entities.Export) error {
	rec := exportRecord(export)
	if err := dbFrom(ctx, r.db).Create(&rec).Error; err != nil {
		return fmt.Errorf("storing export %s: %w", export.ID, err)
	}
	return nil
}

// Get implements repositories.ExportRepository.
func (r *ExportRepository) Get(ctx context.Context, id string) (*entities.Export, error) {
	var rec ExportRecord
	err := dbFrom(ctx, r.db).First(&rec, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, entities.ErrExportNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("reading export %s: %w", id, err)
	}
	return rec.export(), nil
}

// exportCursorSep separates the creation time from the ID in a list cursor.
const exportCursorSep = "|"

// ListByRequester implements repositories.ExportRepository. Newest first;
// the ID breaks ties, so exports made in the same instant keep one order.
func (r *ExportRepository) ListByRequester(ctx context.Context, requestedBy, cursor string, size int) ([]*entities.Export, string, error) {
	q := dbFrom(ctx, r.db).Where("requested_by = ?", requestedBy).Order("created_at DESC").Order("id DESC")
	if cursor != "" {
		at, id, ok := strings.Cut(cursor, exportCursorSep)
		created, err := time.Parse(time.RFC3339Nano, at)
		if !ok || err != nil {
			return nil, "", fmt.Errorf("%w: the cursor is not one of this list", entities.ErrExportInvalid)
		}
		q = q.Where("(created_at, id) < (?, ?)", created, id)
	}
	var recs []ExportRecord
	if err := q.Limit(size + 1).Find(&recs).Error; err != nil {
		return nil, "", fmt.Errorf("listing exports: %w", err)
	}
	next := ""
	if len(recs) > size {
		recs = recs[:size]
		last := recs[size-1]
		next = last.CreatedAt.UTC().Format(time.RFC3339Nano) + exportCursorSep + last.ID
	}
	exports := make([]*entities.Export, 0, len(recs))
	for _, rec := range recs {
		exports = append(exports, rec.export())
	}
	return exports, next, nil
}

// Save implements repositories.ExportRepository.
func (r *ExportRepository) Save(ctx context.Context, export *entities.Export) error {
	res := dbFrom(ctx, r.db).Model(&ExportRecord{}).Where("id = ?", export.ID).Updates(map[string]any{
		"state": string(export.State), "error": export.Error,
		"started_at": export.StartedAt, "completed_at": export.CompletedAt, "expires_at": export.ExpiresAt,
	})
	if res.Error != nil {
		return fmt.Errorf("saving export %s: %w", export.ID, res.Error)
	}
	if res.RowsAffected == 0 {
		return entities.ErrExportNotFound
	}
	return nil
}

// AppendPart implements repositories.ExportRepository. The export row is
// moved from "seq parts" to "seq+1 parts" only if it still has seq parts,
// so two workers that both think they hold the export cannot interleave.
func (r *ExportRepository) AppendPart(ctx context.Context, export *entities.Export, data []byte) error {
	seq := export.Parts - 1
	if seq < 0 {
		return fmt.Errorf("%w: the export carries no part", entities.ErrExportPartOutOfOrder)
	}
	return dbFrom(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&ExportRecord{}).
			Where("id = ? AND part_count = ? AND state = ?", export.ID, seq, string(entities.ExportRunning)).
			Updates(map[string]any{"row_count": export.Rows, "byte_count": export.Bytes, "part_count": export.Parts, "next_cursor": export.Cursor})
		if res.Error != nil {
			return fmt.Errorf("recording part %d of export %s: %w", seq, export.ID, res.Error)
		}
		if res.RowsAffected == 0 {
			return fmt.Errorf("%w: part %d of export %s", entities.ErrExportPartOutOfOrder, seq, export.ID)
		}
		if err := tx.Create(&ExportPartRecord{ExportID: export.ID, Seq: seq, Data: data}).Error; err != nil {
			return fmt.Errorf("storing part %d of export %s: %w", seq, export.ID, err)
		}
		return nil
	})
}

// Part implements repositories.ExportRepository.
func (r *ExportRepository) Part(ctx context.Context, id string, seq int) ([]byte, error) {
	var rec ExportPartRecord
	err := dbFrom(ctx, r.db).First(&rec, "export_id = ? AND seq = ?", id, seq).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("%w: part %d of export %s", entities.ErrExportNotFound, seq, id)
	}
	if err != nil {
		return nil, fmt.Errorf("reading part %d of export %s: %w", seq, id, err)
	}
	return rec.Data, nil
}

// DeleteExpiredParts implements repositories.ExportRepository.
func (r *ExportRepository) DeleteExpiredParts(ctx context.Context, now time.Time) (int64, error) {
	res := dbFrom(ctx, r.db).Exec(
		`DELETE FROM export_parts WHERE export_id IN (
			SELECT id FROM exports
			WHERE (state = ? AND expires_at <= ?) OR (state = ? AND completed_at <= ?)
		)`,
		string(entities.ExportCompleted), now.UTC(), string(entities.ExportFailed), now.UTC().Add(-entities.ExportRetention))
	if res.Error != nil {
		return 0, fmt.Errorf("deleting expired export parts: %w", res.Error)
	}
	return res.RowsAffected, nil
}
