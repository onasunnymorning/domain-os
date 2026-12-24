package postgres

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// ReferenceICANNRegistrarRecord is one entry of ICANN's list of accredited
// registrars (ADR 0027): reference_icann_registrars. It is kept apart from
// the directory (iana_registrars) and from the registry's own registrars,
// like every reference source, and nothing but a suggestion reads it.
type ReferenceICANNRegistrarRecord struct {
	GurID        int    `gorm:"primaryKey;autoIncrement:false;column:gur_id"`
	Name         string `gorm:"size:255;not null"`
	Country      string `gorm:"size:100"`
	CountryCode  string `gorm:"size:2"`
	ContactName  string `gorm:"size:255"`
	ContactPhone string `gorm:"size:255"`
	ContactEmail string `gorm:"size:255"`
	URL          string `gorm:"size:255;column:url"`
}

func (ReferenceICANNRegistrarRecord) TableName() string { return "reference_icann_registrars" }

func toReferenceICANNRegistrarRecord(a entities.AccreditedRegistrar) ReferenceICANNRegistrarRecord {
	return ReferenceICANNRegistrarRecord{
		GurID: a.GurID, Name: a.Name, Country: a.Country, CountryCode: a.CountryCode,
		ContactName: a.ContactName, ContactPhone: a.ContactPhone, ContactEmail: a.ContactEmail, URL: a.URL,
	}
}

func (r ReferenceICANNRegistrarRecord) toEntity() *entities.AccreditedRegistrar {
	return &entities.AccreditedRegistrar{
		GurID: r.GurID, Name: r.Name, Country: r.Country, CountryCode: r.CountryCode,
		ContactName: r.ContactName, ContactPhone: r.ContactPhone, ContactEmail: r.ContactEmail, URL: r.URL,
	}
}

// ReplaceAccreditedRegistrars stores ICANN's list of accredited registrars
// in place of the one stored: every entry goes and every fetched entry
// comes, in one transaction.
func (r *ReferenceRepository) ReplaceAccreditedRegistrars(ctx context.Context, set *entities.AccreditedRegistrarSet) error {
	records := make([]ReferenceICANNRegistrarRecord, 0, len(set.Registrars))
	for _, a := range set.Registrars {
		records = append(records, toReferenceICANNRegistrarRecord(a))
	}
	return r.replace(ctx, referenceSetRecord(set.Status()), func(tx *gorm.DB) error {
		if err := deleteAll(tx, &ReferenceICANNRegistrarRecord{}); err != nil {
			return fmt.Errorf("clear reference icann registrars: %w", err)
		}
		if len(records) == 0 {
			return nil
		}
		if err := tx.CreateInBatches(&records, referenceBatch).Error; err != nil {
			return fmt.Errorf("write reference icann registrars: %w", err)
		}
		return nil
	})
}

// GetAccreditedRegistrar returns the list's entry for an IANA ID, nil when
// the registrar is not on the list.
func (r *ReferenceRepository) GetAccreditedRegistrar(ctx context.Context, gurID int) (*entities.AccreditedRegistrar, error) {
	var rec ReferenceICANNRegistrarRecord
	err := dbFrom(ctx, r.db).Where("gur_id = ?", gurID).First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read reference icann registrar %d: %w", gurID, err)
	}
	return rec.toEntity(), nil
}
