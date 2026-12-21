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

// referenceBatch is how many entries one INSERT carries.
const referenceBatch = 500

// ReferenceRepository is the Postgres repositories.ReferenceRepository (the
// repositories package imports this one, so the check is in the services
// that take the port).
type ReferenceRepository struct{ db *gorm.DB }

// NewReferenceRepository returns a repository on db.
func NewReferenceRepository(db *gorm.DB) *ReferenceRepository { return &ReferenceRepository{db: db} }

func referenceSetRecord(s entities.ReferenceSetStatus) ReferenceSetRecord {
	return ReferenceSetRecord{Source: s.Source, GeneratedAt: s.GeneratedAt.UTC(), FetchedAt: s.FetchedAt.UTC(), URL: s.URL, Entries: s.Entries, Rejected: s.Rejected}
}

func (r ReferenceSetRecord) toStatus() *entities.ReferenceSetStatus {
	return &entities.ReferenceSetStatus{Source: r.Source, GeneratedAt: r.GeneratedAt.UTC(), FetchedAt: r.FetchedAt.UTC(), URL: r.URL, Entries: r.Entries, Rejected: r.Rejected}
}

// replace runs fn in a transaction that holds the source's advisory lock,
// then writes the header. Under the lock it re-reads the stored header: a
// fetched set that does not supersede it only has its fetch time recorded,
// and entities.ErrReferenceStale is returned with nothing else written.
func (r *ReferenceRepository) replace(ctx context.Context, set ReferenceSetRecord, fn func(tx *gorm.DB) error) error {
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
		case !set.toStatus().Supersedes(stored.toStatus()):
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

// ListGTLDOperators returns one page of operators holding an agreement in
// force, by name, each with its TLDs. It reads one row past the page size
// so the caller can tell whether there is a next page.
func (r *ReferenceRepository) ListGTLDOperators(ctx context.Context, query queries.ListReferenceOperatorsQuery) ([]entities.ReferenceOperator, error) {
	db := dbFrom(ctx, r.db)
	names := inForce(db.Model(&ReferenceGTLDContractRecord{})).Distinct("registry_operator")
	if search := strings.TrimSpace(query.Search); search != "" {
		names = names.Where("LOWER(registry_operator) LIKE ? ESCAPE '\\'", "%"+escapeLike.Replace(strings.ToLower(search))+"%")
	}
	if query.PageCursor != "" {
		names = names.Where("registry_operator > ?", query.PageCursor)
	}
	names = names.Order("registry_operator")
	if query.PageSize > 0 {
		names = names.Limit(query.PageSize + 1)
	}
	var page []string
	if err := names.Pluck("registry_operator", &page).Error; err != nil {
		return nil, fmt.Errorf("list reference operators: %w", err)
	}
	if len(page) == 0 {
		return []entities.ReferenceOperator{}, nil
	}
	var records []ReferenceGTLDContractRecord
	if err := inForce(db).Where("registry_operator IN ?", page).Order("registry_operator, name").Find(&records).Error; err != nil {
		return nil, fmt.Errorf("list reference operators' tlds: %w", err)
	}
	operators := make([]entities.ReferenceOperator, 0, len(page))
	index := make(map[string]int, len(page))
	for _, name := range page {
		index[name] = len(operators)
		operators = append(operators, entities.ReferenceOperator{Name: name, TLDs: []entities.GTLDContract{}})
	}
	for _, rec := range records {
		if i, ok := index[rec.RegistryOperator]; ok {
			operators[i].TLDs = append(operators[i].TLDs, rec.toEntity())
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
