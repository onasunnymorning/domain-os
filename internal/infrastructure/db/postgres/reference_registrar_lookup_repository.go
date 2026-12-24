package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// ReferenceRegistrarLookupRecord is what the public services said about one
// registrar when it was last looked up (ADR 0027, "What is asked about one
// registrar"): reference_registrar_lookups, one row per registrar, replaced
// by the next lookup. Like every reference table it is kept apart from the
// directory and from the registry's own registrars, and nothing but a
// suggestion reads it.
type ReferenceRegistrarLookupRecord struct {
	GurID      int                              `gorm:"primaryKey;autoIncrement:false;column:gur_id"`
	Domain     string                           `gorm:"size:253"`
	LookedUpAt time.Time                        `gorm:"not null"`
	Answers    []entities.RegistrarLookupAnswer `gorm:"serializer:json;type:text"`
}

func (ReferenceRegistrarLookupRecord) TableName() string { return "reference_registrar_lookups" }

// SaveRegistrarLookup stores a registrar's lookup in place of the one
// stored for it.
func (r *ReferenceRepository) SaveRegistrarLookup(ctx context.Context, lookup *entities.RegistrarLookup) error {
	rec := ReferenceRegistrarLookupRecord{GurID: lookup.GurID, Domain: lookup.Domain, LookedUpAt: lookup.LookedUpAt.UTC(), Answers: lookup.Answers}
	err := dbFrom(ctx, r.db).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "gur_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"domain", "looked_up_at", "answers"}),
	}).Create(&rec).Error
	if err != nil {
		return fmt.Errorf("write reference registrar lookup %d: %w", lookup.GurID, err)
	}
	return nil
}

// GetRegistrarLookup returns the lookup stored for an IANA ID, nil when the
// registrar was never looked up.
func (r *ReferenceRepository) GetRegistrarLookup(ctx context.Context, gurID int) (*entities.RegistrarLookup, error) {
	var rec ReferenceRegistrarLookupRecord
	err := dbFrom(ctx, r.db).Where("gur_id = ?", gurID).First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read reference registrar lookup %d: %w", gurID, err)
	}
	answers := rec.Answers
	if answers == nil {
		answers = []entities.RegistrarLookupAnswer{}
	}
	return &entities.RegistrarLookup{GurID: rec.GurID, Domain: rec.Domain, LookedUpAt: rec.LookedUpAt.UTC(), Answers: answers}, nil
}

// GetIANARegistrar returns the directory's entry for an IANA ID (ADR 0028),
// nil when IANA's list has none. A lookup reads the registrar's name and
// its RDAP service from it and changes nothing there.
func (r *ReferenceRepository) GetIANARegistrar(ctx context.Context, gurID int) (*entities.IANARegistrar, error) {
	var rec IANARegistrar
	err := dbFrom(ctx, r.db).Where("gur_id = ?", gurID).First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read iana registrar %d: %w", gurID, err)
	}
	return &entities.IANARegistrar{GurID: rec.GurID, Name: rec.Name, Status: entities.IANARegistrarStatus(rec.Status), RdapURL: rec.RdapURL, CreatedAt: rec.CreatedAt}, nil
}
