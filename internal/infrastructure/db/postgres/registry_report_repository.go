package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// ICANN's monthly registry reports (ADR 0029 decision 4): the one reference
// source that is kept as versioned files instead of being replaced whole.
// Three tables, all additive (ADR 0010): a row per file version, a row per
// registrar row of that file, and the file's original bytes. Nothing is
// ever deleted from them. As for every reference source, no events are
// written (ADR 0027 decision 8).

// RegistryReportFileRecord is one version of one report:
// reference_registry_report_files. A file is told apart by its bytes
// (unique on TLD, month, kind and SHA-256) and numbered per TLD, month and
// kind. That at most one version of a report is published is a partial
// unique index (ensureRegistryReportPublishedIndex), which a tag cannot
// declare.
type RegistryReportFileRecord struct {
	ID int64 `gorm:"primaryKey;autoIncrement"`
	// TLD is the A-label. ReportMonth is "2026-08", which sorts as text.
	TLD           string `gorm:"column:tld;size:63;not null;uniqueIndex:uq_reference_registry_report_sha256,priority:1;uniqueIndex:uq_reference_registry_report_version,priority:1"`
	ReportMonth   string `gorm:"size:7;not null;uniqueIndex:uq_reference_registry_report_sha256,priority:2;uniqueIndex:uq_reference_registry_report_version,priority:2"`
	Kind          string `gorm:"size:32;not null;uniqueIndex:uq_reference_registry_report_sha256,priority:3;uniqueIndex:uq_reference_registry_report_version,priority:3"`
	Version       int    `gorm:"not null;uniqueIndex:uq_reference_registry_report_version,priority:4"`
	SHA256        string `gorm:"column:sha256;size:64;not null;uniqueIndex:uq_reference_registry_report_sha256,priority:4"`
	ByteSize      int64  `gorm:"not null"`
	SourceURL     string `gorm:"column:source_url;size:512;not null"`
	RetrievedAt   time.Time
	ParserVersion string `gorm:"size:32;not null"`
	// State and ReportMonth are checked by the database as well: a row
	// that cannot be read back would fail every listing it is part of.
	State         string `gorm:"size:16;not null;check:state IN ('published','quarantined','superseded','withdrawn')"`
	ReportedTotal int64  `gorm:"not null"`
	RowTotal      int64  `gorm:"not null"`
	// Problems are why a version is quarantined, as a JSON list.
	Problems    []string `gorm:"serializer:json;type:text"`
	PublishedAt *time.Time
	// SupersededBy is the ID of the version that took this one's place.
	SupersededBy *int64 `gorm:"index"`
	WithdrawnAt  *time.Time
}

func (RegistryReportFileRecord) TableName() string { return "reference_registry_report_files" }

// RegistryReportFactRecord is one registrar's row of one file version:
// reference_registrar_month_facts. TLD and month repeat the file's, so a
// registrar's months can be read without the files table. Of the report's
// 39 columns only total-domains is a column; the rest are in the original.
type RegistryReportFactRecord struct {
	FileID       int64  `gorm:"primaryKey;autoIncrement:false"`
	IANAID       int    `gorm:"primaryKey;autoIncrement:false;column:iana_id"`
	TLD          string `gorm:"column:tld;size:63;not null"`
	ReportMonth  string `gorm:"size:7;not null"`
	ReportedName string `gorm:"size:255;not null"`
	TotalDomains int64  `gorm:"not null"`
	RowClass     string `gorm:"size:16;not null"`
}

func (RegistryReportFactRecord) TableName() string { return "reference_registrar_month_facts" }

// RegistryReportActivityRecord is one field of one activity file version:
// reference_registry_month_activity. It is one row per field and not one
// column per field, because the report's columns are the Registry
// Agreement's and have changed with it. TLD and month repeat the file's, so
// a TLD's months can be read without the files table. Position keeps the
// order of the report's header.
type RegistryReportActivityRecord struct {
	FileID      int64  `gorm:"primaryKey;autoIncrement:false"`
	Field       string `gorm:"primaryKey;size:64"`
	TLD         string `gorm:"column:tld;size:63;not null;index:idx_reference_registry_month_activity_tld,priority:1"`
	ReportMonth string `gorm:"size:7;not null;index:idx_reference_registry_month_activity_tld,priority:2"`
	Position    int    `gorm:"not null"`
	Value       int64  `gorm:"not null"`
	// TextValue is what the registry wrote where it gave no count
	// (entities.RegistryActivityValue.Text); empty for a count.
	TextValue string `gorm:"size:16;not null;default:''"`
}

func (RegistryReportActivityRecord) TableName() string { return "reference_registry_month_activity" }

// RegistryReportOriginalRecord is one file version's bytes as received:
// reference_registry_report_originals. They are in a table of their own,
// not in a column of the file row, so that no read of the versions carries
// them and so that the role the public binary reads with (ADR 0029
// decision 1) can be left without access to them: the original has every
// column of the report, and only total-domains is public.
type RegistryReportOriginalRecord struct {
	FileID int64  `gorm:"primaryKey;autoIncrement:false"`
	Body   []byte `gorm:"type:bytea;not null"`
}

func (RegistryReportOriginalRecord) TableName() string { return "reference_registry_report_originals" }

// registryReportPublishedIndex allows one published version per TLD, month
// and kind. It is what makes "the published version" one row whatever a
// writer does.
const registryReportPublishedIndex = "CREATE UNIQUE INDEX IF NOT EXISTS uq_reference_registry_report_published ON reference_registry_report_files (tld, report_month, kind) WHERE state = 'published'"

// registryReportMonthCheck keeps report_month a month ParseReportMonth reads
// back. It is added here and not by a tag because it is a regular
// expression match, which only Postgres has, and AutoMigrate also builds the
// SQLite databases some tests run on.
const (
	registryReportMonthCheckName = "chk_reference_registry_report_files_report_month"
	registryReportMonthCheck     = `ALTER TABLE reference_registry_report_files
ADD CONSTRAINT ` + registryReportMonthCheckName + ` CHECK (report_month ~ '^[0-9]{4}-(0[1-9]|1[0-2])$')`
)

// ensureRegistryReportPublishedIndex creates the partial unique index and,
// on Postgres, the check on report_month. A failure fails the migration,
// unlike the manual indexes that only speed a query up: without the index
// nothing but the repository keeps a report to one published version.
func ensureRegistryReportPublishedIndex(db *gorm.DB) error {
	if err := db.Exec(registryReportPublishedIndex).Error; err != nil {
		return fmt.Errorf("create the published registry report index: %w", err)
	}
	if db.Dialector.Name() != "postgres" ||
		db.Migrator().HasConstraint(&RegistryReportFileRecord{}, registryReportMonthCheckName) {
		return nil
	}
	if err := db.Exec(registryReportMonthCheck).Error; err != nil {
		return fmt.Errorf("add the registry report month check: %w", err)
	}
	return nil
}

// RegistryReportRepository is the Postgres
// repositories.RegistryReportRepository.
type RegistryReportRepository struct{ db *gorm.DB }

// NewRegistryReportRepository returns a repository on db.
func NewRegistryReportRepository(db *gorm.DB) *RegistryReportRepository {
	return &RegistryReportRepository{db: db}
}

func toRegistryReportFileRecord(f entities.RegistryReportFile) RegistryReportFileRecord {
	return RegistryReportFileRecord{
		ID: f.ID, TLD: f.TLD, ReportMonth: f.Month.String(), Kind: f.Kind, Version: f.Version,
		SHA256: f.SHA256, ByteSize: f.ByteSize, SourceURL: f.SourceURL, RetrievedAt: f.RetrievedAt.UTC(), ParserVersion: f.ParserVersion,
		State: string(f.State), ReportedTotal: f.ReportedTotal, RowTotal: f.RowTotal, Problems: f.Problems,
		PublishedAt: utcPtr(f.PublishedAt), SupersededBy: f.SupersededBy, WithdrawnAt: utcPtr(f.WithdrawnAt),
	}
}

func (r RegistryReportFileRecord) toEntity() (entities.RegistryReportFile, error) {
	month, err := entities.ParseReportMonth(r.ReportMonth)
	if err != nil {
		return entities.RegistryReportFile{}, fmt.Errorf("registry report file %d: %w", r.ID, err)
	}
	state, err := entities.ParseRegistryReportFileState(r.State)
	if err != nil {
		return entities.RegistryReportFile{}, fmt.Errorf("registry report file %d: %w", r.ID, err)
	}
	f := entities.RegistryReportFile{
		ID: r.ID, TLD: r.TLD, Month: month, Kind: r.Kind, Version: r.Version,
		SHA256: r.SHA256, ByteSize: r.ByteSize, SourceURL: r.SourceURL, RetrievedAt: r.RetrievedAt.UTC(), ParserVersion: r.ParserVersion,
		State: state, ReportedTotal: r.ReportedTotal, RowTotal: r.RowTotal,
		PublishedAt: utcPtr(r.PublishedAt), SupersededBy: r.SupersededBy, WithdrawnAt: utcPtr(r.WithdrawnAt),
	}
	if len(r.Problems) > 0 {
		f.Problems = r.Problems
	}
	return f, nil
}

// lockRegistryReport takes the lock every writer of one report's versions
// holds, until the transaction ends.
func lockRegistryReport(tx *gorm.DB, tld string, month entities.ReportMonth, kind string) error {
	key := "reference:registry-report:" + kind + ":" + tld + ":" + month.String()
	if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", key).Error; err != nil {
		return fmt.Errorf("lock registry report %s %s: %w", tld, month, err)
	}
	return nil
}

// ofRegistryReport selects the versions of one report.
func ofRegistryReport(tx *gorm.DB, tld string, month entities.ReportMonth, kind string) *gorm.DB {
	return tx.Where("tld = ? AND report_month = ? AND kind = ?", tld, month.String(), kind)
}

// Store keeps a received report: nothing when its bytes are stored already,
// the next version otherwise.
func (r *RegistryReportRepository) Store(ctx context.Context, received *entities.ReceivedRegistryReport, at time.Time) (*entities.RegistryReportStored, error) {
	if err := received.Validate(); err != nil {
		return nil, err
	}
	var stored *entities.RegistryReportStored
	err := dbFrom(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		file := received.File
		if err := lockRegistryReport(tx, file.TLD, file.Month, file.Kind); err != nil {
			return err
		}
		var same RegistryReportFileRecord
		err := ofRegistryReport(tx, file.TLD, file.Month, file.Kind).Where("sha256 = ?", file.SHA256).First(&same).Error
		switch {
		case err == nil:
			existing, err := same.toEntity()
			if err != nil {
				return err
			}
			stored = &entities.RegistryReportStored{File: existing}
			return nil
		case !errors.Is(err, gorm.ErrRecordNotFound):
			return fmt.Errorf("read registry report %s %s by digest: %w", file.TLD, file.Month, err)
		}

		var last int
		if err := ofRegistryReport(tx.Model(&RegistryReportFileRecord{}), file.TLD, file.Month, file.Kind).Select("COALESCE(MAX(version), 0)").Scan(&last).Error; err != nil {
			return fmt.Errorf("read the last version of registry report %s %s: %w", file.TLD, file.Month, err)
		}
		file.Version = last + 1
		// The ID is taken before the row is written: the version it
		// supersedes has to name it, and has to stop being published before
		// this one is, since the database allows one published version at
		// any moment.
		if err := tx.Raw("SELECT nextval(pg_get_serial_sequence('reference_registry_report_files', 'id'))").Scan(&file.ID).Error; err != nil {
			return fmt.Errorf("number registry report %s %s: %w", file.TLD, file.Month, err)
		}

		var superseded *entities.RegistryReportFile
		if file.State == entities.RegistryReportFilePublished {
			published := at.UTC()
			file.PublishedAt = &published
			var current RegistryReportFileRecord
			err := ofRegistryReport(tx, file.TLD, file.Month, file.Kind).Where("state = ?", string(entities.RegistryReportFilePublished)).First(&current).Error
			switch {
			case errors.Is(err, gorm.ErrRecordNotFound):
			case err != nil:
				return fmt.Errorf("read the published registry report %s %s: %w", file.TLD, file.Month, err)
			default:
				previous, err := current.toEntity()
				if err != nil {
					return err
				}
				if err := previous.Supersede(file.ID); err != nil {
					return err
				}
				if err := updateRegistryReportFile(tx, previous, "state", "superseded_by"); err != nil {
					return err
				}
				superseded = &previous
			}
		}

		record := toRegistryReportFileRecord(file)
		if err := tx.Create(&record).Error; err != nil {
			return fmt.Errorf("write registry report %s %s version %d: %w", file.TLD, file.Month, file.Version, err)
		}
		if received.Report != nil {
			facts := make([]RegistryReportFactRecord, 0, len(received.Report.Rows))
			for _, row := range received.Report.Rows {
				facts = append(facts, RegistryReportFactRecord{
					FileID: file.ID, IANAID: row.IANAID, TLD: file.TLD, ReportMonth: file.Month.String(),
					ReportedName: row.ReportedName, TotalDomains: row.TotalDomains, RowClass: string(row.Class),
				})
			}
			if len(facts) > 0 {
				if err := tx.CreateInBatches(&facts, referenceBatch).Error; err != nil {
					return fmt.Errorf("write the rows of registry report %s %s version %d: %w", file.TLD, file.Month, file.Version, err)
				}
			}
		}
		if received.Activity != nil {
			values := make([]RegistryReportActivityRecord, 0, len(received.Activity.Values))
			for i, v := range received.Activity.Values {
				values = append(values, RegistryReportActivityRecord{
					FileID: file.ID, Field: v.Field, TLD: file.TLD, ReportMonth: file.Month.String(),
					Position: i, Value: v.Value, TextValue: v.Text,
				})
			}
			if err := tx.CreateInBatches(&values, referenceBatch).Error; err != nil {
				return fmt.Errorf("write the fields of registry report %s %s version %d: %w", file.TLD, file.Month, file.Version, err)
			}
		}
		if err := tx.Create(&RegistryReportOriginalRecord{FileID: file.ID, Body: received.Body}).Error; err != nil {
			return fmt.Errorf("write the original of registry report %s %s version %d: %w", file.TLD, file.Month, file.Version, err)
		}
		stored = &entities.RegistryReportStored{File: file, Created: true, Superseded: superseded}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return stored, nil
}

// updateRegistryReportFile writes the named columns of a version, and only
// those: a move between states changes nothing else of the row.
func updateRegistryReportFile(tx *gorm.DB, file entities.RegistryReportFile, columns ...string) error {
	record := toRegistryReportFileRecord(file)
	values := map[string]interface{}{
		"state": record.State, "superseded_by": record.SupersededBy,
		"published_at": record.PublishedAt, "withdrawn_at": record.WithdrawnAt,
	}
	set := make(map[string]interface{}, len(columns))
	for _, column := range columns {
		set[column] = values[column]
	}
	if err := tx.Model(&RegistryReportFileRecord{}).Where("id = ?", file.ID).Updates(set).Error; err != nil {
		return fmt.Errorf("update registry report %s %s version %d: %w", file.TLD, file.Month, file.Version, err)
	}
	return nil
}

// Withdraw takes back a published version and publishes its predecessor
// again, or leaves the month with none.
func (r *RegistryReportRepository) Withdraw(ctx context.Context, fileID int64, at time.Time) (*entities.RegistryReportWithdrawn, error) {
	var withdrawn *entities.RegistryReportWithdrawn
	err := dbFrom(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		// Read once to learn which report to lock, and again under the
		// lock: the state may have changed in between.
		file, err := readRegistryReportFile(tx, fileID)
		if err != nil {
			return err
		}
		if err := lockRegistryReport(tx, file.TLD, file.Month, file.Kind); err != nil {
			return err
		}
		if file, err = readRegistryReportFile(tx, fileID); err != nil {
			return err
		}
		if err := file.Withdraw(at); err != nil {
			return err
		}
		if err := updateRegistryReportFile(tx, file, "state", "withdrawn_at"); err != nil {
			return err
		}
		withdrawn = &entities.RegistryReportWithdrawn{File: file}

		var before RegistryReportFileRecord
		err = tx.Where("superseded_by = ? AND state = ?", fileID, string(entities.RegistryReportFileSuperseded)).First(&before).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read the predecessor of registry report file %d: %w", fileID, err)
		}
		predecessor, err := before.toEntity()
		if err != nil {
			return err
		}
		if err := predecessor.Republish(at); err != nil {
			return err
		}
		if err := updateRegistryReportFile(tx, predecessor, "state", "superseded_by", "published_at"); err != nil {
			return err
		}
		withdrawn.Republished = &predecessor
		return nil
	})
	if err != nil {
		return nil, err
	}
	return withdrawn, nil
}

func readRegistryReportFile(tx *gorm.DB, fileID int64) (entities.RegistryReportFile, error) {
	var record RegistryReportFileRecord
	err := tx.Where("id = ?", fileID).First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return entities.RegistryReportFile{}, fmt.Errorf("%w: %d", entities.ErrRegistryReportFileNotFound, fileID)
	}
	if err != nil {
		return entities.RegistryReportFile{}, fmt.Errorf("read registry report file %d: %w", fileID, err)
	}
	return record.toEntity()
}

// registryReportTLDs normalises the TLDs a caller asks for to the A-labels
// the tables are keyed by, each once.
func registryReportTLDs(tlds []string) ([]string, error) {
	names := make([]string, 0, len(tlds))
	seen := make(map[string]bool, len(tlds))
	for _, tld := range tlds {
		name, err := entities.NormalizeReferenceTLDName(tld)
		if err != nil {
			return nil, err
		}
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	return names, nil
}

// PublishedTransactionsReports returns the published transactions report
// of each TLD that has one for the month, with its rows as stored.
func (r *RegistryReportRepository) PublishedTransactionsReports(ctx context.Context, tlds []string, month entities.ReportMonth) ([]entities.PublishedRegistryReport, error) {
	if !month.Valid() {
		return nil, fmt.Errorf("%w: %s", entities.ErrReportMonthInvalid, month)
	}
	names, err := registryReportTLDs(tlds)
	if err != nil {
		return nil, err
	}
	reports := []entities.PublishedRegistryReport{}
	if len(names) == 0 {
		return reports, nil
	}
	// Both reads are in one transaction, so a version superseded between
	// them cannot leave a report with another version's rows: rows are
	// never changed or removed, only the file's state is.
	err = dbFrom(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		var files []RegistryReportFileRecord
		err := tx.Where("tld IN ? AND report_month = ? AND kind = ? AND state = ?", names, month.String(), entities.RegistryReportKindTransactions, string(entities.RegistryReportFilePublished)).
			Order("tld").Find(&files).Error
		if err != nil {
			return fmt.Errorf("read the published registry reports for %s: %w", month, err)
		}
		if len(files) == 0 {
			return nil
		}
		ids := make([]int64, 0, len(files))
		index := make(map[int64]*entities.RegistryTransactionsReport, len(files))
		for _, f := range files {
			file, err := f.toEntity()
			if err != nil {
				return err
			}
			report := &entities.RegistryTransactionsReport{TLD: f.TLD, Month: month, ReportedTotal: f.ReportedTotal, RowTotal: f.RowTotal, Rows: []entities.RegistryReportRow{}}
			ids = append(ids, f.ID)
			index[f.ID] = report
			reports = append(reports, entities.PublishedRegistryReport{File: file, Report: report})
		}
		var facts []RegistryReportFactRecord
		if err := tx.Where("file_id IN ?", ids).Order("file_id, iana_id").Find(&facts).Error; err != nil {
			return fmt.Errorf("read the rows of the published registry reports for %s: %w", month, err)
		}
		for _, fact := range facts {
			report := index[fact.FileID]
			report.Rows = append(report.Rows, entities.RegistryReportRow{
				IANAID: fact.IANAID, ReportedName: fact.ReportedName, TotalDomains: fact.TotalDomains, Class: entities.RegistryReportRowClass(fact.RowClass),
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return reports, nil
}

// Coverage lists every version stored for the TLDs, per TLD, month and
// kind; for every TLD when none is named.
func (r *RegistryReportRepository) Coverage(ctx context.Context, tlds []string) ([]entities.RegistryReportCoverage, error) {
	names, err := registryReportTLDs(tlds)
	if err != nil {
		return nil, err
	}
	query := dbFrom(ctx, r.db)
	if len(names) > 0 {
		query = query.Where("tld IN ?", names)
	}
	var records []RegistryReportFileRecord
	if err := query.Order("tld, report_month, kind, version").Find(&records).Error; err != nil {
		return nil, fmt.Errorf("read registry report coverage: %w", err)
	}
	files := make([]entities.RegistryReportFile, 0, len(records))
	for _, record := range records {
		file, err := record.toEntity()
		if err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return entities.NewRegistryReportCoverage(files)
}

// Original returns a version's bytes as they were received.
func (r *RegistryReportRepository) Original(ctx context.Context, fileID int64) ([]byte, error) {
	var record RegistryReportOriginalRecord
	err := dbFrom(ctx, r.db).Where("file_id = ?", fileID).First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("%w: %d", entities.ErrRegistryReportFileNotFound, fileID)
	}
	if err != nil {
		return nil, fmt.Errorf("read the original of registry report file %d: %w", fileID, err)
	}
	return record.Body, nil
}

// Activity returns the fields of an activity report's version, in the
// order of the report's header.
func (r *RegistryReportRepository) Activity(ctx context.Context, fileID int64) (*entities.RegistryActivityReport, error) {
	var report *entities.RegistryActivityReport
	err := dbFrom(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		file, err := readRegistryReportFile(tx, fileID)
		if err != nil {
			return err
		}
		if file.Kind != entities.RegistryReportKindActivity {
			return fmt.Errorf("%w: file %d is a %s report, not an activity report", entities.ErrRegistryReportFileNotFound, fileID, file.Kind)
		}
		var records []RegistryReportActivityRecord
		if err := tx.Where("file_id = ?", fileID).Order("position").Find(&records).Error; err != nil {
			return fmt.Errorf("read the fields of registry report file %d: %w", fileID, err)
		}
		report = &entities.RegistryActivityReport{TLD: file.TLD, Month: file.Month, Values: make([]entities.RegistryActivityValue, 0, len(records))}
		for _, record := range records {
			report.Values = append(report.Values, entities.RegistryActivityValue{Field: record.Field, Value: record.Value, Text: record.TextValue})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return report, nil
}

// registryReportSeriesRow is one line of the grouped read behind Series.
type registryReportSeriesRow struct {
	TLD             string `gorm:"column:tld"`
	Kind            string
	Months          int
	First           string
	Latest          string
	Versions        int
	Published       int
	Quarantined     int
	Superseded      int
	Withdrawn       int
	LastRetrievedAt time.Time
}

// Series sums up what is stored per TLD and kind in one grouped read.
func (r *RegistryReportRepository) Series(ctx context.Context) ([]entities.RegistryReportSeries, error) {
	var rows []registryReportSeriesRow
	err := dbFrom(ctx, r.db).Model(&RegistryReportFileRecord{}).
		Select(`tld, kind,
			COUNT(DISTINCT report_month) AS months,
			MIN(report_month) AS first, MAX(report_month) AS latest,
			COUNT(*) AS versions,
			COUNT(*) FILTER (WHERE state = 'published') AS published,
			COUNT(*) FILTER (WHERE state = 'quarantined') AS quarantined,
			COUNT(*) FILTER (WHERE state = 'superseded') AS superseded,
			COUNT(*) FILTER (WHERE state = 'withdrawn') AS withdrawn,
			MAX(retrieved_at) AS last_retrieved_at`).
		Group("tld, kind").Order("tld, kind").Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read the stored registry reports by TLD: %w", err)
	}
	series := make([]entities.RegistryReportSeries, 0, len(rows))
	for _, row := range rows {
		first, err := entities.ParseReportMonth(row.First)
		if err != nil {
			return nil, err
		}
		latest, err := entities.ParseReportMonth(row.Latest)
		if err != nil {
			return nil, err
		}
		series = append(series, entities.RegistryReportSeries{
			TLD: row.TLD, Kind: row.Kind, Months: row.Months, First: first, Latest: latest,
			Versions: row.Versions, Published: row.Published, Quarantined: row.Quarantined,
			Superseded: row.Superseded, Withdrawn: row.Withdrawn, LastRetrievedAt: row.LastRetrievedAt.UTC(),
		})
	}
	return series, nil
}

// Version returns one version.
func (r *RegistryReportRepository) Version(ctx context.Context, fileID int64) (*entities.RegistryReportFile, error) {
	file, err := readRegistryReportFile(dbFrom(ctx, r.db), fileID)
	if err != nil {
		return nil, err
	}
	return &file, nil
}

// Detail returns one version with what was read from it. Both reads are in
// one transaction; rows and fields are never changed once written.
func (r *RegistryReportRepository) Detail(ctx context.Context, fileID int64) (*entities.RegistryReportFileDetail, error) {
	var detail *entities.RegistryReportFileDetail
	err := dbFrom(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		file, err := readRegistryReportFile(tx, fileID)
		if err != nil {
			return err
		}
		detail = &entities.RegistryReportFileDetail{File: file}
		if file.Kind == entities.RegistryReportKindActivity {
			var records []RegistryReportActivityRecord
			if err := tx.Where("file_id = ?", fileID).Order("position").Find(&records).Error; err != nil {
				return fmt.Errorf("read the fields of registry report file %d: %w", fileID, err)
			}
			detail.Values = make([]entities.RegistryActivityValue, 0, len(records))
			for _, record := range records {
				detail.Values = append(detail.Values, entities.RegistryActivityValue{Field: record.Field, Value: record.Value, Text: record.TextValue})
			}
			return nil
		}
		var facts []RegistryReportFactRecord
		if err := tx.Where("file_id = ?", fileID).Order("iana_id").Find(&facts).Error; err != nil {
			return fmt.Errorf("read the rows of registry report file %d: %w", fileID, err)
		}
		detail.Rows = make([]entities.RegistryReportRow, 0, len(facts))
		for _, fact := range facts {
			detail.Rows = append(detail.Rows, entities.RegistryReportRow{
				IANAID: fact.IANAID, ReportedName: fact.ReportedName, TotalDomains: fact.TotalDomains, Class: entities.RegistryReportRowClass(fact.RowClass),
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return detail, nil
}
