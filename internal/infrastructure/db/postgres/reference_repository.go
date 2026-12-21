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
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// Ecosystem reference data (ADR 0027): typed tables (ADR 0018), apart from
// the registry's own. One row per source in reference_sets says what is
// stored and how fresh it is; each source's entries are in their own table.
// A source is replaced whole in one transaction, under an advisory lock,
// and only after re-reading the stored header under that lock, so the
// decision that the fetched set supersedes the stored one cannot race
// another refresh. No events are written: a refresh changes no registry
// object (ADR 0027 decision 8).

// ReferenceSetRecord is one source's header: reference_sets.
type ReferenceSetRecord struct {
	Source      string    `gorm:"primaryKey;size:32"`
	GeneratedAt time.Time `gorm:"not null"`
	FetchedAt   time.Time `gorm:"not null"`
	URL         string    `gorm:"size:512;column:url"`
	Entries     int
	Rejected    int
	// ETag is the publisher's validator for what is stored, for the sources
	// fetched with one; empty for the others.
	ETag string `gorm:"size:255;column:etag"`
}

func (ReferenceSetRecord) TableName() string { return "reference_sets" }

// ReferenceGTLDContractRecord is one entry of ICANN's gtlds.json.
type ReferenceGTLDContractRecord struct {
	Name                string `gorm:"primaryKey;size:63"`
	ULabel              string `gorm:"size:255;column:u_label"`
	RegistryOperator    string `gorm:"size:255;index"`
	OperatorCountryCode string `gorm:"size:2"`
	ApplicationID       string `gorm:"size:32;column:application_id"`
	ContractSignedOn    *time.Time
	DelegatedOn         *time.Time
	RemovedOn           *time.Time
	ContractTerminated  bool
	Specification13     *bool `gorm:"column:specification13"`
	ThirdLevel          *bool
}

func (ReferenceGTLDContractRecord) TableName() string { return "reference_gtld_contracts" }

// ReferenceRootTLDRecord is what IANA publishes about one TLD:
// reference_root_tlds. Three sources write it, each its own columns: the
// root list decides Delegated, the RDAP bootstrap file the base URL, and
// the walk of IANA's RDAP service everything from Manager on. A row exists
// for a name either file lists; only a delegated one is a root TLD.
type ReferenceRootTLDRecord struct {
	Name      string `gorm:"primaryKey;size:63"`
	ULabel    string `gorm:"size:255;column:u_label"`
	Delegated bool   `gorm:"not null;default:false;index"`
	// Not null, so "no URL" is one value, the empty string: both sources
	// that create a row write the column.
	RDAPBaseURL string `gorm:"size:255;column:rdap_base_url;not null"`

	Manager           string                  `gorm:"size:255"`
	AdminName         string                  `gorm:"size:255"`
	AdminOrganisation string                  `gorm:"size:255"`
	AdminEmail        string                  `gorm:"size:255"`
	AdminPhone        string                  `gorm:"size:255"`
	TechName          string                  `gorm:"size:255"`
	TechOrganisation  string                  `gorm:"size:255"`
	TechEmail         string                  `gorm:"size:255"`
	TechPhone         string                  `gorm:"size:255"`
	Nameservers       []string                `gorm:"serializer:json;type:text"`
	DSRecords         []entities.RootDSRecord `gorm:"serializer:json;type:text;column:ds_records"`
	RegisteredOn      *time.Time
	RegistryURL       string `gorm:"size:255;column:registry_url"`
	// RDAPFetchedAt is when the walk last stored this TLD's record; nil
	// until it has.
	RDAPFetchedAt *time.Time `gorm:"column:rdap_fetched_at;index"`
}

func (ReferenceRootTLDRecord) TableName() string { return "reference_root_tlds" }

// referenceBatch is how many entries one INSERT carries.
const referenceBatch = 500

// ReferenceRepository is the Postgres repositories.ReferenceRepository (the
// repositories package imports this one, so the check is in the services
// that take the port).
type ReferenceRepository struct{ db *gorm.DB }

// NewReferenceRepository returns a repository on db.
func NewReferenceRepository(db *gorm.DB) *ReferenceRepository { return &ReferenceRepository{db: db} }

func referenceSetRecord(s entities.ReferenceSetStatus) ReferenceSetRecord {
	return ReferenceSetRecord{Source: s.Source, GeneratedAt: s.GeneratedAt.UTC(), FetchedAt: s.FetchedAt.UTC(), URL: s.URL, Entries: s.Entries, Rejected: s.Rejected, ETag: s.ETag}
}

func (r ReferenceSetRecord) toStatus() *entities.ReferenceSetStatus {
	return &entities.ReferenceSetStatus{Source: r.Source, GeneratedAt: r.GeneratedAt.UTC(), FetchedAt: r.FetchedAt.UTC(), URL: r.URL, Entries: r.Entries, Rejected: r.Rejected, ETag: r.ETag}
}

// replace runs fn in a transaction that holds the source's advisory lock,
// then writes the header. Under the lock it re-reads the stored header: a
// fetched set that does not supersede it only has its fetch time recorded,
// and entities.ErrReferenceStale is returned with nothing else written.
func (r *ReferenceRepository) replace(ctx context.Context, set ReferenceSetRecord, fn func(tx *gorm.DB) error) error {
	return r.store(ctx, set, false, fn)
}

// store is replace, or with always the same without the check: an uploaded
// set has no generation to compare, and is stored whatever is there.
func (r *ReferenceRepository) store(ctx context.Context, set ReferenceSetRecord, always bool, fn func(tx *gorm.DB) error) error {
	// stale is decided inside the transaction and reported after it: the
	// fetch time it records has to commit, which an error returned from the
	// callback would roll back.
	stale := false
	err := dbFrom(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if tx.Dialector.Name() == "postgres" {
			if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "reference:"+set.Source).Error; err != nil {
				return fmt.Errorf("lock reference source %s: %w", set.Source, err)
			}
		}
		var stored ReferenceSetRecord
		err := tx.Where("source = ?", set.Source).First(&stored).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
		case err != nil:
			return fmt.Errorf("read reference source %s: %w", set.Source, err)
		case !always && !set.toStatus().Supersedes(stored.toStatus()):
			stale = true
			if err := tx.Model(&ReferenceSetRecord{}).Where("source = ?", set.Source).Update("fetched_at", set.FetchedAt).Error; err != nil {
				return fmt.Errorf("mark reference source %s fetched: %w", set.Source, err)
			}
			return nil
		}
		if err := fn(tx); err != nil {
			return err
		}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "source"}}, UpdateAll: true}).Create(&set).Error; err != nil {
			return fmt.Errorf("write reference source %s: %w", set.Source, err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if stale {
		return fmt.Errorf("%w: %s generated %s", entities.ErrReferenceStale, set.Source, set.GeneratedAt.Format(time.RFC3339))
	}
	return nil
}

// ReplaceGTLDContracts stores gtlds.json in place of the one stored.
func (r *ReferenceRepository) ReplaceGTLDContracts(ctx context.Context, set *entities.GTLDContractSet) error {
	records := make([]ReferenceGTLDContractRecord, 0, len(set.Contracts))
	for _, c := range set.Contracts {
		records = append(records, toReferenceGTLDContractRecord(c))
	}
	return r.replace(ctx, referenceSetRecord(set.Status()), func(tx *gorm.DB) error {
		if err := deleteAll(tx, &ReferenceGTLDContractRecord{}); err != nil {
			return fmt.Errorf("clear reference gtld contracts: %w", err)
		}
		if len(records) == 0 {
			return nil
		}
		if err := tx.CreateInBatches(&records, referenceBatch).Error; err != nil {
			return fmt.Errorf("write reference gtld contracts: %w", err)
		}
		return nil
	})
}

func toReferenceGTLDContractRecord(c entities.GTLDContract) ReferenceGTLDContractRecord {
	return ReferenceGTLDContractRecord{
		Name: c.Name, ULabel: c.ULabel, RegistryOperator: c.RegistryOperator, OperatorCountryCode: c.OperatorCountryCode, ApplicationID: c.ApplicationID,
		ContractSignedOn: c.ContractSignedOn, DelegatedOn: c.DelegatedOn, RemovedOn: c.RemovedOn,
		ContractTerminated: c.ContractTerminated, Specification13: c.Specification13, ThirdLevel: c.ThirdOrLowerLevelRegistration,
	}
}

func (r ReferenceGTLDContractRecord) toEntity() entities.GTLDContract {
	return entities.GTLDContract{
		Name: r.Name, ULabel: r.ULabel, RegistryOperator: r.RegistryOperator, OperatorCountryCode: r.OperatorCountryCode, ApplicationID: r.ApplicationID,
		ContractSignedOn: utcPtr(r.ContractSignedOn), DelegatedOn: utcPtr(r.DelegatedOn), RemovedOn: utcPtr(r.RemovedOn),
		ContractTerminated: r.ContractTerminated, Specification13: r.Specification13, ThirdOrLowerLevelRegistration: r.ThirdLevel,
	}
}

// GetGTLDContract returns the entry for a TLD, nil when not listed.
func (r *ReferenceRepository) GetGTLDContract(ctx context.Context, name string) (*entities.GTLDContract, error) {
	var rec ReferenceGTLDContractRecord
	err := dbFrom(ctx, r.db).Where("name = ?", strings.ToLower(strings.TrimSpace(name))).First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read reference gtld contract %s: %w", name, err)
	}
	c := rec.toEntity()
	return &c, nil
}

// inForce selects the agreements in force that name their operator: not
// terminated and not removed from the root. Delegation is not asked for (so
// this is wider than entities.GTLDContract.Active): an operator setting up
// a TLD it has signed for and that is not in the root yet is exactly who
// the suggestions are for.
func inForce(db *gorm.DB) *gorm.DB {
	return db.Where("contract_terminated = ? AND removed_on IS NULL AND registry_operator <> ''", false)
}

// escapeLike escapes what LIKE treats as a pattern in a search string.
var escapeLike = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// ListGTLDOperators returns one page of the organisations holding an
// agreement in force or an active application of the 2026 round, by name,
// each with its TLDs and its active applications. The two tables stay two
// tables: a name is matched between them only as the same text, and an
// organisation with no agreement is returned as not contracted. It reads
// one row past the page size so the caller can tell whether there is a
// next page.
func (r *ReferenceRepository) ListGTLDOperators(ctx context.Context, query queries.ListReferenceOperatorsQuery) ([]entities.ReferenceOperator, error) {
	db := dbFrom(ctx, r.db)
	contracted := inForce(db.Model(&ReferenceGTLDContractRecord{})).Select("registry_operator AS name")
	applicants := activeApplications(db.Model(&ReferenceGTLDApplicationRecord{})).Select("applicant AS name")
	// UNION lists a name once, whichever table it is in.
	names := db.Table("(? UNION ?) AS organisations", contracted, applicants)
	if search := strings.TrimSpace(query.Search); search != "" {
		names = names.Where("LOWER(name) LIKE ? ESCAPE '\\'", "%"+escapeLike.Replace(strings.ToLower(search))+"%")
	}
	if query.PageCursor != "" {
		names = names.Where("name > ?", query.PageCursor)
	}
	names = names.Order("name")
	if query.PageSize > 0 {
		names = names.Limit(query.PageSize + 1)
	}
	var page []string
	if err := names.Pluck("name", &page).Error; err != nil {
		return nil, fmt.Errorf("list reference operators: %w", err)
	}
	if len(page) == 0 {
		return []entities.ReferenceOperator{}, nil
	}
	var records []ReferenceGTLDContractRecord
	if err := inForce(db).Where("registry_operator IN ?", page).Order("registry_operator, name").Find(&records).Error; err != nil {
		return nil, fmt.Errorf("list reference operators' tlds: %w", err)
	}
	var applications []ReferenceGTLDApplicationRecord
	if err := activeApplications(db).Where("applicant IN ?", page).Order("applicant, name, application_id").Find(&applications).Error; err != nil {
		return nil, fmt.Errorf("list reference operators' applications: %w", err)
	}
	operators := make([]entities.ReferenceOperator, 0, len(page))
	index := make(map[string]int, len(page))
	for _, name := range page {
		index[name] = len(operators)
		operators = append(operators, entities.ReferenceOperator{Name: name, TLDs: []entities.GTLDContract{}, Applications: []entities.ReferenceOperatorApplication{}})
	}
	for _, rec := range records {
		if i, ok := index[rec.RegistryOperator]; ok {
			operators[i].Contracted = true
			operators[i].TLDs = append(operators[i].TLDs, rec.toEntity())
		}
	}
	for _, rec := range applications {
		if i, ok := index[rec.Applicant]; ok {
			operators[i].Applications = append(operators[i].Applications, entities.ReferenceOperatorApplication{ApplicationID: rec.ApplicationID, Name: rec.Name, ULabel: rec.ULabel})
		}
	}
	return operators, nil
}

// MarkFetched records a fetch that brought nothing new.
func (r *ReferenceRepository) MarkFetched(ctx context.Context, source string, fetchedAt time.Time) error {
	if err := dbFrom(ctx, r.db).Model(&ReferenceSetRecord{}).Where("source = ?", source).Update("fetched_at", fetchedAt.UTC()).Error; err != nil {
		return fmt.Errorf("mark reference source %s fetched: %w", source, err)
	}
	return nil
}

// SourceStatus returns one source's stored freshness, nil when never
// fetched.
func (r *ReferenceRepository) SourceStatus(ctx context.Context, source string) (*entities.ReferenceSetStatus, error) {
	var rec ReferenceSetRecord
	err := dbFrom(ctx, r.db).Where("source = ?", source).First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read reference source %s: %w", source, err)
	}
	return rec.toStatus(), nil
}

// Status returns the stored freshness of every source that was fetched.
func (r *ReferenceRepository) Status(ctx context.Context) ([]entities.ReferenceSetStatus, error) {
	var records []ReferenceSetRecord
	if err := dbFrom(ctx, r.db).Order("source").Find(&records).Error; err != nil {
		return nil, fmt.Errorf("read reference sources: %w", err)
	}
	statuses := make([]entities.ReferenceSetStatus, 0, len(records))
	for _, rec := range records {
		statuses = append(statuses, *rec.toStatus())
	}
	return statuses, nil
}

// rootTable takes the lock every writer of reference_root_tlds as a whole
// holds, after its own source's: the root list and the bootstrap file each
// touch every row, and would otherwise wait on each other's rows in no
// fixed order.
func rootTable(tx *gorm.DB) error {
	if tx.Dialector.Name() != "postgres" {
		return nil
	}
	if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "reference:root-tlds").Error; err != nil {
		return fmt.Errorf("lock reference root tlds: %w", err)
	}
	return nil
}

// dropUnlistedRootTLDs removes the rows neither file lists any more.
func dropUnlistedRootTLDs(tx *gorm.DB) error {
	return tx.Where("delegated = ? AND rdap_base_url = ''", false).Delete(&ReferenceRootTLDRecord{}).Error
}

// ReplaceRootTLDList stores the root list: every listed name is delegated,
// every other is not. The columns of the other two sources are left as
// they are, so a TLD still listed keeps its RDAP base URL and its record.
func (r *ReferenceRepository) ReplaceRootTLDList(ctx context.Context, list *entities.RootTLDList) error {
	records := make([]ReferenceRootTLDRecord, 0, len(list.TLDs))
	for _, t := range list.TLDs {
		records = append(records, ReferenceRootTLDRecord{Name: t.Name, ULabel: t.ULabel, Delegated: true})
	}
	return r.replace(ctx, referenceSetRecord(list.Status()), func(tx *gorm.DB) error {
		if err := rootTable(tx); err != nil {
			return err
		}
		if err := tx.Model(&ReferenceRootTLDRecord{}).Where("delegated = ?", true).Update("delegated", false).Error; err != nil {
			return fmt.Errorf("clear reference root tlds: %w", err)
		}
		listed := clause.OnConflict{Columns: []clause.Column{{Name: "name"}}, DoUpdates: clause.AssignmentColumns([]string{"u_label", "delegated"})}
		if err := tx.Clauses(listed).Select("Name", "ULabel", "Delegated", "RDAPBaseURL").CreateInBatches(&records, referenceBatch).Error; err != nil {
			return fmt.Errorf("write reference root tlds: %w", err)
		}
		if err := dropUnlistedRootTLDs(tx); err != nil {
			return fmt.Errorf("drop reference root tlds no longer listed: %w", err)
		}
		// A row the bootstrap file keeps alive is no longer a root TLD: what
		// the walk stored of it goes, so a TLD delegated again later starts
		// with no record instead of its previous manager's.
		if err := tx.Model(&ReferenceRootTLDRecord{}).Where("delegated = ? AND rdap_fetched_at IS NOT NULL", false).Updates(rootRecordCleared).Error; err != nil {
			return fmt.Errorf("clear reference root tld records no longer delegated: %w", err)
		}
		return nil
	})
}

// rootRecordCleared sets every column the walk writes back to nothing.
var rootRecordCleared = map[string]interface{}{
	"manager": nil, "admin_name": nil, "admin_organisation": nil, "admin_email": nil, "admin_phone": nil,
	"tech_name": nil, "tech_organisation": nil, "tech_email": nil, "tech_phone": nil,
	"nameservers": nil, "ds_records": nil, "registered_on": nil, "registry_url": nil, "rdap_fetched_at": nil,
}

// ReplaceRDAPBootstrap stores the bootstrap file: every listed TLD gets its
// base URL, every other loses the one it had. A TLD the file lists before
// the root list does gets a row that is not delegated, so the URL is there
// when the root list catches up.
func (r *ReferenceRepository) ReplaceRDAPBootstrap(ctx context.Context, bootstrap *entities.RDAPBootstrap) error {
	records := make([]ReferenceRootTLDRecord, 0, len(bootstrap.Services))
	for _, svc := range bootstrap.Services {
		records = append(records, ReferenceRootTLDRecord{Name: svc.Name, RDAPBaseURL: svc.BaseURL})
	}
	return r.replace(ctx, referenceSetRecord(bootstrap.Status()), func(tx *gorm.DB) error {
		if err := rootTable(tx); err != nil {
			return err
		}
		if err := tx.Model(&ReferenceRootTLDRecord{}).Where("rdap_base_url <> ''").Update("rdap_base_url", "").Error; err != nil {
			return fmt.Errorf("clear reference rdap base urls: %w", err)
		}
		listed := clause.OnConflict{Columns: []clause.Column{{Name: "name"}}, DoUpdates: clause.AssignmentColumns([]string{"rdap_base_url"})}
		if err := tx.Clauses(listed).Select("Name", "Delegated", "RDAPBaseURL").CreateInBatches(&records, referenceBatch).Error; err != nil {
			return fmt.Errorf("write reference rdap base urls: %w", err)
		}
		if err := dropUnlistedRootTLDs(tx); err != nil {
			return fmt.Errorf("drop reference root tlds no longer listed: %w", err)
		}
		return nil
	})
}

func (r ReferenceRootTLDRecord) toEntity() *entities.RootTLD {
	t := &entities.RootTLD{Name: r.Name, ULabel: r.ULabel, RDAPBaseURL: r.RDAPBaseURL}
	if r.RDAPFetchedAt == nil {
		return t
	}
	contact := func(name, organisation, email, phone string) *entities.RootTLDContact {
		c := entities.RootTLDContact{Name: name, Organisation: organisation, Email: email, Phone: phone}
		if c == (entities.RootTLDContact{}) {
			return nil
		}
		return &c
	}
	t.Record = &entities.RootTLDRecord{
		Name: r.Name, Manager: r.Manager,
		Administrative: contact(r.AdminName, r.AdminOrganisation, r.AdminEmail, r.AdminPhone),
		Technical:      contact(r.TechName, r.TechOrganisation, r.TechEmail, r.TechPhone),
		Nameservers:    r.Nameservers, DSRecords: r.DSRecords,
		RegisteredOn: utcPtr(r.RegisteredOn), RegistryURL: r.RegistryURL, FetchedAt: r.RDAPFetchedAt.UTC(),
	}
	if t.Record.Nameservers == nil {
		t.Record.Nameservers = []string{}
	}
	if t.Record.DSRecords == nil {
		t.Record.DSRecords = []entities.RootDSRecord{}
	}
	return t
}

// GetRootTLD returns a delegated TLD, nil when it is not in the root list.
func (r *ReferenceRepository) GetRootTLD(ctx context.Context, name string) (*entities.RootTLD, error) {
	var rec ReferenceRootTLDRecord
	err := dbFrom(ctx, r.db).Where("name = ? AND delegated = ?", strings.ToLower(strings.TrimSpace(name)), true).First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read reference root tld %s: %w", name, err)
	}
	return rec.toEntity(), nil
}

// ListRootTLDsWithoutRecordSince returns one page of the delegated TLDs
// whose RDAP record is missing or older than before, by name.
func (r *ReferenceRepository) ListRootTLDsWithoutRecordSince(ctx context.Context, before time.Time, after string, limit int) ([]string, error) {
	q := dbFrom(ctx, r.db).Model(&ReferenceRootTLDRecord{}).
		Where("delegated = ? AND (rdap_fetched_at IS NULL OR rdap_fetched_at < ?)", true, before.UTC()).
		Order("name")
	if after != "" {
		q = q.Where("name > ?", after)
	}
	if limit > 0 {
		q = q.Limit(limit)
	}
	names := []string{}
	if err := q.Pluck("name", &names).Error; err != nil {
		return nil, fmt.Errorf("list reference root tlds to fetch: %w", err)
	}
	return names, nil
}

// SaveRootTLDRecord stores one TLD's RDAP record. Only the walk's columns
// are written, and only on a delegated TLD's row.
func (r *ReferenceRepository) SaveRootTLDRecord(ctx context.Context, record *entities.RootTLDRecord) error {
	admin, tech := entities.RootTLDContact{}, entities.RootTLDContact{}
	if record.Administrative != nil {
		admin = *record.Administrative
	}
	if record.Technical != nil {
		tech = *record.Technical
	}
	fetchedAt := record.FetchedAt.UTC()
	rec := ReferenceRootTLDRecord{
		Manager:   record.Manager,
		AdminName: admin.Name, AdminOrganisation: admin.Organisation, AdminEmail: admin.Email, AdminPhone: admin.Phone,
		TechName: tech.Name, TechOrganisation: tech.Organisation, TechEmail: tech.Email, TechPhone: tech.Phone,
		Nameservers: record.Nameservers, DSRecords: record.DSRecords,
		RegisteredOn: utcPtr(record.RegisteredOn), RegistryURL: record.RegistryURL, RDAPFetchedAt: &fetchedAt,
	}
	err := dbFrom(ctx, r.db).Model(&ReferenceRootTLDRecord{}).Where("name = ? AND delegated = ?", record.Name, true).
		Select("Manager", "AdminName", "AdminOrganisation", "AdminEmail", "AdminPhone", "TechName", "TechOrganisation", "TechEmail", "TechPhone",
			"Nameservers", "DSRecords", "RegisteredOn", "RegistryURL", "RDAPFetchedAt").
		Updates(&rec).Error
	if err != nil {
		return fmt.Errorf("write reference root tld record %s: %w", record.Name, err)
	}
	return nil
}

// RecordRootRDAPWalk writes the walk's header. A walk has no generation of
// its own: the time it ended stands for both times.
func (r *ReferenceRepository) RecordRootRDAPWalk(ctx context.Context, url string, endedAt time.Time, rejected int) (*entities.ReferenceSetStatus, error) {
	db := dbFrom(ctx, r.db)
	var entries int
	if err := db.Model(&ReferenceRootTLDRecord{}).Where("delegated = ? AND rdap_fetched_at IS NOT NULL", true).Select("COUNT(*)").Scan(&entries).Error; err != nil {
		return nil, fmt.Errorf("count reference root tld records: %w", err)
	}
	set := ReferenceSetRecord{Source: entities.ReferenceSourceIANARDAP, GeneratedAt: endedAt.UTC(), FetchedAt: endedAt.UTC(), URL: url, Entries: entries, Rejected: rejected}
	if err := db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "source"}}, UpdateAll: true}).Create(&set).Error; err != nil {
		return nil, fmt.Errorf("write reference source %s: %w", set.Source, err)
	}
	return set.toStatus(), nil
}
