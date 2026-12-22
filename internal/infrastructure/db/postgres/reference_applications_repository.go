package postgres

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// ReferenceGTLDApplicationRecord is one application of the 2026 round:
// reference_gtld_applications. The table is filled by an administrator's
// upload of ICANN's CSV export and replaced whole by the next one (ADR
// 0027); a fetcher could fill it the same way. The export's "Label:" flags
// are one list of names, so a label ICANN adds needs no column.
type ReferenceGTLDApplicationRecord struct {
	ApplicationID     string                            `gorm:"primaryKey;size:32;column:application_id"`
	Name              string                            `gorm:"size:63;not null;index"`
	ULabel            string                            `gorm:"size:255;column:u_label"`
	Variants          []entities.GTLDApplicationVariant `gorm:"serializer:json;type:text"`
	Brand             bool                              `gorm:"not null;default:false"`
	Community         bool                              `gorm:"not null;default:false"`
	GeoSelfDesignated bool                              `gorm:"not null;default:false;column:geo_self_designated"`
	GeoConfirmed      bool                              `gorm:"not null;default:false;column:geo_confirmed"`
	IDN               bool                              `gorm:"not null;default:false;column:idn"`
	Applicant         string                            `gorm:"size:255;not null;index"`
	ApplicationType   string                            `gorm:"size:64"`
	Status            string                            `gorm:"size:64;not null;index"`
	ProcessingStage   string                            `gorm:"size:64"`
	Location          string                            `gorm:"size:2"`
	Region            string                            `gorm:"size:64"`
	Labels            []string                          `gorm:"serializer:json;type:text"`
}

func (ReferenceGTLDApplicationRecord) TableName() string { return "reference_gtld_applications" }

// activeApplications selects the applications still in the round: the only
// ones a suggestion is made from.
func activeApplications(db *gorm.DB) *gorm.DB {
	return db.Where("status = ?", entities.GTLDApplicationStatusActive)
}

func toReferenceGTLDApplicationRecord(a entities.GTLDApplication) ReferenceGTLDApplicationRecord {
	return ReferenceGTLDApplicationRecord{
		ApplicationID: a.ApplicationID, Name: a.Name, ULabel: a.ULabel, Variants: a.Variants,
		Brand: a.Brand, Community: a.Community, GeoSelfDesignated: a.GeoSelfDesignated, GeoConfirmed: a.GeoConfirmed, IDN: a.IDN,
		Applicant: a.Applicant, ApplicationType: a.Type, Status: a.Status, ProcessingStage: a.ProcessingStage,
		Location: a.Location, Region: a.Region, Labels: a.Labels,
	}
}

func (r ReferenceGTLDApplicationRecord) toEntity() entities.GTLDApplication {
	a := entities.GTLDApplication{
		ApplicationID: r.ApplicationID, Name: r.Name, ULabel: r.ULabel, Variants: r.Variants,
		Brand: r.Brand, Community: r.Community, GeoSelfDesignated: r.GeoSelfDesignated, GeoConfirmed: r.GeoConfirmed, IDN: r.IDN,
		Applicant: r.Applicant, Type: r.ApplicationType, Status: r.Status, ProcessingStage: r.ProcessingStage,
		Location: r.Location, Region: r.Region, Labels: r.Labels,
	}
	if a.Variants == nil {
		a.Variants = []entities.GTLDApplicationVariant{}
	}
	if a.Labels == nil {
		a.Labels = []string{}
	}
	return a
}

// ReplaceGTLDApplications stores an uploaded export in place of the one
// stored, in one transaction under the source's lock, after recording what
// it observed of each application (ADR 0029). There is no generation to
// compare: the upload is stored whatever is there, unless it is older than
// the stored one (entities.ErrReferenceOutOfOrder, nothing written).
func (r *ReferenceRepository) ReplaceGTLDApplications(ctx context.Context, set *entities.GTLDApplicationSet) error {
	records := make([]ReferenceGTLDApplicationRecord, 0, len(set.Applications))
	for _, a := range set.Applications {
		records = append(records, toReferenceGTLDApplicationRecord(a))
	}
	return r.store(ctx, referenceSetRecord(set.Status()), true, func(tx *gorm.DB) error {
		if err := observeGTLDApplications(tx, set); err != nil {
			return err
		}
		if err := deleteAll(tx, &ReferenceGTLDApplicationRecord{}); err != nil {
			return fmt.Errorf("clear reference gtld applications: %w", err)
		}
		if len(records) == 0 {
			return nil
		}
		if err := tx.CreateInBatches(&records, referenceBatch).Error; err != nil {
			return fmt.Errorf("write reference gtld applications: %w", err)
		}
		return nil
	})
}

// ListGTLDApplications returns every application for a string, active ones
// first, then by applicant.
func (r *ReferenceRepository) ListGTLDApplications(ctx context.Context, name string) ([]entities.GTLDApplication, error) {
	var records []ReferenceGTLDApplicationRecord
	err := dbFrom(ctx, r.db).Where("name = ?", strings.ToLower(strings.TrimSpace(name))).
		Clauses(clause.OrderBy{Expression: clause.Expr{SQL: "CASE WHEN status = ? THEN 0 ELSE 1 END, applicant, application_id", Vars: []interface{}{entities.GTLDApplicationStatusActive}}}).
		Find(&records).Error
	if err != nil {
		return nil, fmt.Errorf("read reference gtld applications for %s: %w", name, err)
	}
	applications := make([]entities.GTLDApplication, 0, len(records))
	for _, rec := range records {
		applications = append(applications, rec.toEntity())
	}
	return applications, nil
}
