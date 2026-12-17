package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// TrademarkRecordRecord is one trademark record (entities.TrademarkRecord,
// ADR 0026 decision 6): trademark_records. ApplicationID and DomainRoID are
// the numbers of the application's ID and the domain's ROID; the
// installation's repository ID is appended on read (ADR 0017). Each is
// unique where set, so an application or a domain has at most one record.
// Neither is a foreign key: the record is the audit trail of a
// registration and stays when the domain or the application is gone.
type TrademarkRecordRecord struct {
	// ID is also the second column of idx_trademark_records_reporting.
	ID        int64  `gorm:"primaryKey;index:idx_trademark_records_reporting,priority:2"`
	Kind      string `gorm:"size:16;not null"`
	Name      string `gorm:"not null;index"`
	TLDName   string `gorm:"not null;index"`
	ClID      string `gorm:"not null"`
	PhaseName string `gorm:"size:16"`

	ApplicationID *int64 `gorm:"uniqueIndex"`
	DomainRoID    *int64 `gorm:"uniqueIndex"`

	SMDID            string     `gorm:"column:smd_id;size:64;index"`
	SMDNotBefore     *time.Time `gorm:"column:smd_not_before"`
	SMDNotAfter      *time.Time `gorm:"column:smd_not_after"`
	NoticeID         string     `gorm:"size:64"`
	NoticeNotAfter   *time.Time
	NoticeAcceptedAt *time.Time

	VerifiedAt   time.Time `gorm:"not null"`
	RegisteredAt *time.Time
	// Reporting is indexed with the ID (reporting, id): the upload reads
	// the pending records in the order they were stored, a page at a time,
	// as one ordered range of that index.
	Reporting  string `gorm:"size:16;not null;index:idx_trademark_records_reporting,priority:1"`
	ReportedAt *time.Time
	CreatedAt  time.Time
}

// TableName pins the table name.
func (TrademarkRecordRecord) TableName() string { return "trademark_records" }

// TrademarkRecordRepository is the Postgres
// repositories.TrademarkRecordRepository.
type TrademarkRecordRepository struct {
	db         *gorm.DB
	repository entities.RepositoryID
}

// NewTrademarkRecordRepository returns the repository. repository is the
// installation's ROID repository ID (ADR 0017).
func NewTrademarkRecordRepository(db *gorm.DB, repository entities.RepositoryID) *TrademarkRecordRepository {
	return &TrademarkRecordRepository{db: db, repository: repository}
}

// roidNumber is the number of id, which has to be an identifier of this
// kind issued by this installation. Only the number is stored, and the kind
// and the repository are put back on read: another kind's or another
// installation's identifier stored by its number would read back as a
// different object's, and attach the evidence to it.
func (r *TrademarkRecordRepository) roidNumber(id entities.RoidType, kind, what string) (*int64, error) {
	n, err := id.Int64()
	if err != nil || id.ObjectIdentifier() != kind || id.SystemIdentifier() != r.repository.String() {
		return nil, fmt.Errorf("%w: %s %q is not one of this registry's", entities.ErrInvalidTrademarkRecord, what, id)
	}
	return &n, nil
}

func (r *TrademarkRecordRepository) toRecord(record *entities.TrademarkRecord) (*TrademarkRecordRecord, error) {
	rec, err := toTrademarkRecordRecord(record)
	if err != nil {
		return nil, err
	}
	if record.ApplicationID != "" {
		if rec.ApplicationID, err = r.roidNumber(record.ApplicationID, entities.APPLICATION_ROID_ID, "application ID"); err != nil {
			return nil, err
		}
	}
	if record.DomainRoID != "" {
		if rec.DomainRoID, err = r.roidNumber(record.DomainRoID, entities.DOMAIN_ROID_ID, "domain ROID"); err != nil {
			return nil, err
		}
	}
	return rec, nil
}

// toTrademarkRecordRecord maps everything but the two identifiers, which
// toRecord checks against the installation.
func toTrademarkRecordRecord(r *entities.TrademarkRecord) (*TrademarkRecordRecord, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	rec := &TrademarkRecordRecord{
		ID: r.ID, Kind: string(r.Kind), Name: r.Name.String(), TLDName: r.Name.ParentDomain(), ClID: r.ClID.String(), PhaseName: r.PhaseName.String(),
		SMDID: r.SMDID, SMDNotBefore: utcPtr(r.SMDNotBefore), SMDNotAfter: utcPtr(r.SMDNotAfter),
		NoticeID: r.NoticeID, NoticeNotAfter: utcPtr(r.NoticeNotAfter), NoticeAcceptedAt: utcPtr(r.NoticeAcceptedAt),
		VerifiedAt: r.VerifiedAt.UTC(), RegisteredAt: utcPtr(r.RegisteredAt), Reporting: string(r.Reporting), ReportedAt: utcPtr(r.ReportedAt),
	}
	return rec, nil
}

func (r *TrademarkRecordRepository) fromRecord(rec *TrademarkRecordRecord) *entities.TrademarkRecord {
	out := &entities.TrademarkRecord{
		ID: rec.ID, Kind: entities.TrademarkRecordKind(rec.Kind), Name: entities.DomainName(rec.Name), ClID: entities.ClIDType(rec.ClID), PhaseName: entities.ClIDType(rec.PhaseName),
		SMDID: rec.SMDID, SMDNotBefore: utcPtr(rec.SMDNotBefore), SMDNotAfter: utcPtr(rec.SMDNotAfter),
		NoticeID: rec.NoticeID, NoticeNotAfter: utcPtr(rec.NoticeNotAfter), NoticeAcceptedAt: utcPtr(rec.NoticeAcceptedAt),
		VerifiedAt: rec.VerifiedAt.UTC(), RegisteredAt: utcPtr(rec.RegisteredAt), Reporting: entities.TrademarkReportingState(rec.Reporting), ReportedAt: utcPtr(rec.ReportedAt),
	}
	if rec.ApplicationID != nil {
		out.ApplicationID, _ = entities.NewRoidType(*rec.ApplicationID, entities.RoidTypeApplication, r.repository)
	}
	if rec.DomainRoID != nil {
		out.DomainRoID, _ = entities.NewRoidType(*rec.DomainRoID, entities.RoidTypeDomain, r.repository)
	}
	return out
}

// CreateTrademarkRecord implements repositories.TrademarkRecordRepository.
func (r *TrademarkRecordRepository) CreateTrademarkRecord(ctx context.Context, record *entities.TrademarkRecord) (*entities.TrademarkRecord, error) {
	rec, err := r.toRecord(record)
	if err != nil {
		return nil, err
	}
	// The database numbers the record.
	rec.ID = 0
	if err := dbFrom(ctx, r.db).Create(rec).Error; err != nil {
		if isUniqueViolation(err) {
			return nil, entities.ErrTrademarkRecordExists
		}
		return nil, fmt.Errorf("store trademark record: %w", err)
	}
	return r.fromRecord(rec), nil
}

// getBy reads the record whose column holds the number of id. id has to be
// whole: an identifier of the kind asked for, of this installation. The
// number alone would also match another kind's or another repository's
// identifier, and hand its evidence to a caller that named neither.
func (r *TrademarkRecordRepository) getBy(ctx context.Context, column, kind string, id entities.RoidType) (*entities.TrademarkRecord, error) {
	n, err := r.roidNumber(id, kind, column)
	if err != nil {
		return nil, entities.ErrTrademarkRecordNotFound
	}
	var rec TrademarkRecordRecord
	if err := dbFrom(ctx, r.db).Where(clause.Eq{Column: clause.Column{Name: column}, Value: *n}).First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, entities.ErrTrademarkRecordNotFound
		}
		return nil, err
	}
	return r.fromRecord(&rec), nil
}

// GetTrademarkRecordByApplication implements
// repositories.TrademarkRecordRepository.
func (r *TrademarkRecordRepository) GetTrademarkRecordByApplication(ctx context.Context, applicationID entities.RoidType) (*entities.TrademarkRecord, error) {
	return r.getBy(ctx, "application_id", entities.APPLICATION_ROID_ID, applicationID)
}

// GetTrademarkRecordByDomain implements
// repositories.TrademarkRecordRepository.
func (r *TrademarkRecordRepository) GetTrademarkRecordByDomain(ctx context.Context, domainRoID entities.RoidType) (*entities.TrademarkRecord, error) {
	return r.getBy(ctx, "domain_ro_id", entities.DOMAIN_ROID_ID, domainRoID)
}

// UpdateTrademarkRecord implements repositories.TrademarkRecordRepository.
// Every column is written, the NULLs too: a record is whole.
func (r *TrademarkRecordRepository) UpdateTrademarkRecord(ctx context.Context, record *entities.TrademarkRecord) (*entities.TrademarkRecord, error) {
	rec, err := r.toRecord(record)
	if err != nil {
		return nil, err
	}
	res := dbFrom(ctx, r.db).Model(&TrademarkRecordRecord{}).Where("id = ?", rec.ID).Select("*").Omit("id", "created_at").Updates(rec)
	if res.Error != nil {
		if isUniqueViolation(res.Error) {
			return nil, entities.ErrTrademarkRecordExists
		}
		return nil, fmt.Errorf("update trademark record: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, entities.ErrTrademarkRecordNotFound
	}
	return r.fromRecord(rec), nil
}

// ListTrademarkRecordsToReport implements
// repositories.TrademarkRecordRepository.
func (r *TrademarkRecordRepository) ListTrademarkRecordsToReport(ctx context.Context, pageSize int, afterID int64) ([]*entities.TrademarkRecord, error) {
	var recs []TrademarkRecordRecord
	err := dbFrom(ctx, r.db).Where("reporting = ? AND id > ?", string(entities.TrademarkReportingPending), afterID).Order("id").Limit(pageSize).Find(&recs).Error
	if err != nil {
		return nil, err
	}
	out := make([]*entities.TrademarkRecord, 0, len(recs))
	for i := range recs {
		out = append(out, r.fromRecord(&recs[i]))
	}
	return out, nil
}

// NameClaimsCoverageRecord is the claims window of one released name
// (entities.NameClaimsCoverage, ADR 0026 decision 1): name_claims_coverage,
// keyed by the name the create path looks up.
type NameClaimsCoverageRecord struct {
	Name         string    `gorm:"primaryKey"`
	TLDName      string    `gorm:"not null;index"`
	ReleasedAt   time.Time `gorm:"not null"`
	CoveredUntil time.Time `gorm:"not null"`
}

// TableName pins the table name.
func (NameClaimsCoverageRecord) TableName() string { return "name_claims_coverage" }

// NameClaimsCoverageRepository is the Postgres
// repositories.NameClaimsCoverageRepository.
type NameClaimsCoverageRepository struct{ db *gorm.DB }

// NewNameClaimsCoverageRepository returns the repository.
func NewNameClaimsCoverageRepository(db *gorm.DB) *NameClaimsCoverageRepository {
	return &NameClaimsCoverageRepository{db: db}
}

// coverageKey is a name as stored: lower case, as a domain name is.
func coverageKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// SaveNameClaimsCoverage implements repositories.NameClaimsCoverageRepository.
func (r *NameClaimsCoverageRepository) SaveNameClaimsCoverage(ctx context.Context, c *entities.NameClaimsCoverage) error {
	// The coverage's own rule, the 90 days included: what is stored is
	// what the create path reads, and a window cut short would end the
	// name's claims early.
	if err := c.Validate(); err != nil {
		return err
	}
	rec := NameClaimsCoverageRecord{Name: coverageKey(c.Name.String()), TLDName: c.Name.ParentDomain(), ReleasedAt: c.ReleasedAt.UTC(), CoveredUntil: c.CoveredUntil.UTC()}
	if err := dbFrom(ctx, r.db).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "name"}}, UpdateAll: true}).Create(&rec).Error; err != nil {
		return fmt.Errorf("store claims coverage of %s: %w", rec.Name, err)
	}
	return nil
}

// GetNameClaimsCoverage implements repositories.NameClaimsCoverageRepository.
func (r *NameClaimsCoverageRepository) GetNameClaimsCoverage(ctx context.Context, name string) (*entities.NameClaimsCoverage, error) {
	var rec NameClaimsCoverageRecord
	err := dbFrom(ctx, r.db).Where("name = ?", coverageKey(name)).First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &entities.NameClaimsCoverage{Name: entities.DomainName(rec.Name), ReleasedAt: rec.ReleasedAt.UTC(), CoveredUntil: rec.CoveredUntil.UTC()}, nil
}

// DeleteNameClaimsCoverage implements repositories.NameClaimsCoverageRepository.
func (r *NameClaimsCoverageRepository) DeleteNameClaimsCoverage(ctx context.Context, name string) error {
	return dbFrom(ctx, r.db).Where("name = ?", coverageKey(name)).Delete(&NameClaimsCoverageRecord{}).Error
}
