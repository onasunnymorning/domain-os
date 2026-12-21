package postgres

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// RegistrarTerminationCaseRecord is a row of registrar_termination_cases
// (ADR 0028, decision 8). A partial unique index on cl_id over the open
// rows is what makes opening a case idempotent: a registrar has one open
// case, however often the reconcile job sees its termination. That index is
// created by statement in AutoMigrate (idx_registrar_open_termination_case)
// and not by a tag here: declared as a tag, a second migration adds a plain
// unique index on cl_id beside it, and a registrar could then never get a
// second case once its first was closed.
type RegistrarTerminationCaseRecord struct {
	ID            int64                              `gorm:"primaryKey;autoIncrement"`
	ClID          string                             `gorm:"not null;size:16"`
	GurID         int                                `gorm:"not null"`
	RegistrarName string                             `gorm:"not null"`
	OpenedAt      time.Time                          `gorm:"not null"`
	ClosedAt      *time.Time                         `gorm:"index"`
	Domains       []entities.TerminationCaseTLDCount `gorm:"type:jsonb;serializer:json;not null"`
	// Destinations is null until an operator records where the domains
	// go (decision 8, step 3).
	Destinations     []entities.TerminationDestination `gorm:"type:jsonb;serializer:json"`
	DestinationSetAt *time.Time
	DestinationSetBy string
}

// TableName implements gorm's Tabler.
func (RegistrarTerminationCaseRecord) TableName() string { return "registrar_termination_cases" }

func (r *RegistrarTerminationCaseRecord) toEntity() *entities.RegistrarTerminationCase {
	domains := r.Domains
	if domains == nil {
		domains = []entities.TerminationCaseTLDCount{}
	}
	destinations := r.Destinations
	if destinations == nil {
		destinations = []entities.TerminationDestination{}
	}
	return &entities.RegistrarTerminationCase{
		ID: r.ID, ClID: entities.ClIDType(r.ClID), GurID: r.GurID, RegistrarName: r.RegistrarName,
		OpenedAt: r.OpenedAt.UTC(), ClosedAt: r.ClosedAt, Domains: domains,
		Destinations: destinations, DestinationSetAt: r.DestinationSetAt, DestinationSetBy: r.DestinationSetBy,
	}
}

// RegistrarReconcileRepository is the Postgres
// repositories.RegistrarReconcileRepository.
type RegistrarReconcileRepository struct{ db *gorm.DB }

// NewRegistrarReconcileRepository returns the repository on db.
func NewRegistrarReconcileRepository(db *gorm.DB) *RegistrarReconcileRepository {
	return &RegistrarReconcileRepository{db: db}
}

// ListDirectoryLinked implements repositories.RegistrarReconcileRepository.
func (r *RegistrarReconcileRepository) ListDirectoryLinked(ctx context.Context) ([]*entities.RegistrarListItem, error) {
	var rows []Registrar
	err := dbFrom(ctx, r.db).Select("cl_id", "name", "gur_id", "status", "iana_status").
		Where("gur_id > 0").Order("cl_id").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	items := make([]*entities.RegistrarListItem, len(rows))
	for i, row := range rows {
		items[i] = &entities.RegistrarListItem{
			ClID: entities.ClIDType(row.ClID), Name: row.Name, GurID: row.GurID,
			Status: entities.RegistrarStatus(row.Status), IANAStatus: entities.IANARegistrarStatus(row.IANAStatus),
		}
	}
	return items, nil
}

// SetIANAStatus implements repositories.RegistrarReconcileRepository. It
// writes the one column, so it cannot undo a change made to the registrar
// since the caller read it.
func (r *RegistrarReconcileRepository) SetIANAStatus(ctx context.Context, clid string, status entities.IANARegistrarStatus) error {
	res := dbFrom(ctx, r.db).Model(&Registrar{}).Where("cl_id = ?", clid).UpdateColumn("iana_status", status.String())
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return entities.ErrRegistrarNotFound
	}
	return nil
}

// SponsoredGTLDDomains implements repositories.RegistrarReconcileRepository.
func (r *RegistrarReconcileRepository) SponsoredGTLDDomains(ctx context.Context, clid string) ([]entities.TerminationCaseTLDCount, error) {
	counts := []entities.TerminationCaseTLDCount{}
	err := dbFrom(ctx, r.db).Raw(`
		SELECT d.tld_name AS tld, COUNT(*) AS domains
		FROM domains d JOIN tlds t ON t.name = d.tld_name
		WHERE d.cl_id = ? AND t.type = ?
		GROUP BY d.tld_name ORDER BY d.tld_name`, clid, entities.TLDTypeGTLD).Scan(&counts).Error
	return counts, err
}

// OpenTerminationCase implements repositories.RegistrarReconcileRepository.
func (r *RegistrarReconcileRepository) OpenTerminationCase(ctx context.Context, c *entities.RegistrarTerminationCase) (*entities.RegistrarTerminationCase, bool, error) {
	domains := c.Domains
	if domains == nil {
		domains = []entities.TerminationCaseTLDCount{}
	}
	row := RegistrarTerminationCaseRecord{
		ClID: c.ClID.String(), GurID: c.GurID, RegistrarName: c.RegistrarName, OpenedAt: c.OpenedAt.UTC(), Domains: domains,
	}
	db := dbFrom(ctx, r.db)
	res := db.Clauses(clause.OnConflict{
		Columns:     []clause.Column{{Name: "cl_id"}},
		TargetWhere: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "closed_at IS NULL"}}},
		DoNothing:   true,
	}).Create(&row)
	if res.Error != nil {
		return nil, false, res.Error
	}
	if res.RowsAffected == 1 {
		return row.toEntity(), true, nil
	}
	var open RegistrarTerminationCaseRecord
	if err := db.Where("cl_id = ? AND closed_at IS NULL", row.ClID).First(&open).Error; err != nil {
		return nil, false, err
	}
	return open.toEntity(), false, nil
}

// ListTerminationCases implements repositories.RegistrarReconcileRepository.
func (r *RegistrarReconcileRepository) ListTerminationCases(ctx context.Context, openOnly bool) ([]*entities.RegistrarTerminationCase, error) {
	q := dbFrom(ctx, r.db).Order("opened_at DESC, id DESC")
	if openOnly {
		q = q.Where("closed_at IS NULL")
	}
	var rows []RegistrarTerminationCaseRecord
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	cases := make([]*entities.RegistrarTerminationCase, len(rows))
	for i := range rows {
		cases[i] = rows[i].toEntity()
	}
	return cases, nil
}

// GetTerminationCase implements repositories.RegistrarReconcileRepository.
func (r *RegistrarReconcileRepository) GetTerminationCase(ctx context.Context, id int64) (*entities.RegistrarTerminationCase, error) {
	var row RegistrarTerminationCaseRecord
	err := dbFrom(ctx, r.db).First(&row, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, entities.ErrTerminationCaseNotFound
	}
	if err != nil {
		return nil, err
	}
	return row.toEntity(), nil
}

// SaveTerminationDestinations implements
// repositories.RegistrarReconcileRepository. Only an open case is written.
func (r *RegistrarReconcileRepository) SaveTerminationDestinations(ctx context.Context, c *entities.RegistrarTerminationCase) error {
	db := dbFrom(ctx, r.db)
	res := db.Model(&RegistrarTerminationCaseRecord{}).Where("id = ? AND closed_at IS NULL", c.ID).
		Select("Destinations", "DestinationSetAt", "DestinationSetBy").
		Updates(&RegistrarTerminationCaseRecord{Destinations: c.Destinations, DestinationSetAt: c.DestinationSetAt, DestinationSetBy: c.DestinationSetBy})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 1 {
		return nil
	}
	var n int64
	if err := db.Model(&RegistrarTerminationCaseRecord{}).Where("id = ?", c.ID).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return entities.ErrTerminationCaseNotFound
	}
	return entities.ErrTerminationCaseClosed
}
