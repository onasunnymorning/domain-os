package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	"gorm.io/gorm"
)

// GormTLDRepository implements the TLDRepo interface
type GormTLDRepository struct {
	db *gorm.DB
}

// NewGormTLDRepo returns a new GormTLDRepo
func NewGormTLDRepo(db *gorm.DB) *GormTLDRepository {
	return &GormTLDRepository{
		db: db,
	}
}

// GetByName retrieves a TLD by the specified name from the repository. If preloadAll
// is true, it preloads additional associated phase and pricing and fee details. If no record
// is found, it returns entities.ErrTLDNotFound; otherwise, it returns any encountered
// error.
// GetWithPhases implements repositories.TLDPhaseReader: the TLD and its
// phases, with no prices, fees or counts.
func (repo *GormTLDRepository) GetWithPhases(ctx context.Context, name string) (*entities.TLD, error) {
	dbtld := &TLD{}
	if err := dbFrom(ctx, repo.db).Preload("Phases.LifecyclePolicy").Where("name = ?", name).First(dbtld).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, entities.ErrTLDNotFound
		}
		return nil, err
	}
	return FromDBTLD(dbtld), nil
}

func (repo *GormTLDRepository) GetByName(ctx context.Context, name string, preloadAll bool) (*entities.TLD, error) {
	dbtld := &TLD{}
	var err error

	if preloadAll {
		err = dbFrom(ctx, repo.db).Preload("Phases.Prices").Preload("Phases.Fees").Preload("Phases.LifecyclePolicy").Where("name = ?", name).First(dbtld).Error
	} else {
		err = dbFrom(ctx, repo.db).Preload("Phases.LifecyclePolicy").Where("name = ?", name).First(dbtld).Error
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, entities.ErrTLDNotFound
		}
		return nil, err
	}

	tld := FromDBTLD(dbtld)

	// Count the registrars and domains
	var registrarCount int64
	var domainCount int64
	if err := dbFrom(ctx, repo.db).Table("accreditations").Where("tld_name = ?", name).Count(&registrarCount).Error; err != nil {
		return nil, err
	}
	if err := dbFrom(ctx, repo.db).Table("domains").Where("tld_name = ?", name).Count(&domainCount).Error; err != nil {
		return nil, err
	}
	tld.RegistrarCount = int(registrarCount)
	tld.DomainCount = int(domainCount)

	return tld, nil
}

// Create creates a new TLD in the database
func (repo *GormTLDRepository) Create(ctx context.Context, tld *entities.TLD) error {
	// Map the TLD to a DBTLD
	dbtld := ToDBTLD(tld)

	err := dbFrom(ctx, repo.db).Create(dbtld).Error
	if err != nil {
		return err
	}

	// Read the data from the repo to ensure we return the same data that was written
	storedDBTLD, err := repo.GetByName(ctx, tld.Name.String(), false)
	if err != nil {
		return err
	}

	// Map the DBTLD back to a TLD
	*tld = *storedDBTLD

	return nil
}

type dbTLDListItem struct {
	TLD
	RegistrarCount int `gorm:"column:registrar_count"`
	DomainCount    int `gorm:"column:domain_count"`
}

func (repo *GormTLDRepository) List(ctx context.Context, params queries.ListItemsQuery) ([]*entities.TLD, string, error) {
	// Base query on tlds table
	dbQuery := dbFrom(ctx, repo.db).Table("tlds")

	// Select optimized query fields using correlated subqueries to avoid scanning/grouping the entire domains table
	selectFields := "tlds.*, " +
		"(SELECT COUNT(*) FROM accreditations WHERE accreditations.tld_name = tlds.name) as registrar_count, " +
		"(SELECT COUNT(*) FROM domains WHERE domains.tld_name = tlds.name) as domain_count"
	if filter, ok := params.Filter.(queries.ListTldsFilter); ok && filter.WithoutCounts {
		selectFields = "tlds.*, 0 as registrar_count, 0 as domain_count"
	}
	dbQuery = dbQuery.Select(selectFields)

	// Add cursor pagination if a cursor is provided
	if params.PageCursor != "" {
		dbQuery = dbQuery.Where("tlds.name > ?", params.PageCursor)
	}

	// Order by name ASC for cursor pagination
	dbQuery = dbQuery.Order("tlds.name ASC")

	var err error
	if params.Filter != nil {
		// cast interface to ListTldsFilter
		if filter, ok := params.Filter.(queries.ListTldsFilter); !ok {
			return nil, "", ErrInvalidFilterType
		} else {
			// Add filters if provided
			dbQuery, err = setTldFilters(dbQuery, filter)
			if err != nil {
				return nil, "", err
			}
		}

	}

	// Limit the number of results
	dbQuery = dbQuery.Limit(params.PageSize + 1) // Fetch one more than the page size to determine if there is a next page

	// Execute the query
	var rows []*dbTLDListItem
	err = dbQuery.Scan(&rows).Error
	if err != nil {
		return nil, "", err
	}

	// Check if there is a next page
	hasMore := len(rows) == params.PageSize+1
	if hasMore {
		// Return only up to Pagesize
		rows = rows[:params.PageSize]
	}

	// Map the DBTLDs to TLDs
	tlds := make([]*entities.TLD, len(rows))
	for i, row := range rows {
		tlds[i] = FromDBTLD(&row.TLD)
		tlds[i].RegistrarCount = row.RegistrarCount
		tlds[i].DomainCount = row.DomainCount
	}

	// Set the cursor to the last name in the list
	var newCursor string
	if hasMore && len(tlds) > 0 {
		newCursor = tlds[len(tlds)-1].Name.String()
	}

	return tlds, newCursor, nil
}

// DeleteByName deletes a TLD, within scope. The tlds table carries the
// operator directly, so an operator scope is a plain ry_id match rather than
// the tld_name subquery the other tables need. A TLD that does not exist, or
// that another operator runs, is ErrTLDNotFound.
func (repo *GormTLDRepository) DeleteByName(ctx context.Context, scope entities.RegistryScope, name string) error {
	if err := scope.Validate(); err != nil {
		return err
	}
	q := dbFrom(ctx, repo.db).Where("name = ?", name)
	if !scope.IsPlatform() {
		q = q.Where("ry_id = ?", scope.Operator().String())
	}
	return deletedOrNotFound(q.Delete(&TLD{}), entities.ErrTLDNotFound)
}

// Update updates a TLD in the database
func (repo *GormTLDRepository) Update(ctx context.Context, tld *entities.TLD) error {
	// Map the TLD to a DBTLD
	dbtld := ToDBTLD(tld)

	err := dbFrom(ctx, repo.db).Save(dbtld).Error
	if err != nil {
		return err
	}

	// Read the data from the repo to ensure we return the same data that was written
	storedDBTLD, err := repo.GetByName(ctx, tld.Name.String(), false)
	if err != nil {
		return err
	}

	// Map the DBTLD back to a TLD
	*tld = *storedDBTLD

	return nil
}

// Count returns the total number of TLDs in the database
// TODO: add a filter to count only TLDs that match a certain criteria
func (repo *GormTLDRepository) Count(ctx context.Context, filter queries.ListTldsFilter) (int64, error) {
	var count int64
	// create query object
	dbQuery := dbFrom(ctx, repo.db).Model(&TLD{})
	// add filters if provided
	dbQuery, err := setTldFilters(dbQuery, filter)
	if err != nil {
		return 0, err
	}

	err = dbQuery.Count(&count).Error
	if err != nil {
		return 0, err
	}
	return count, nil
}

func setTldFilters(dbQuery *gorm.DB, filter queries.ListTldsFilter) (*gorm.DB, error) {

	if filter.NameLike != "" {
		dbQuery = dbQuery.Where("name ILIKE ?", "%"+filter.NameLike+"%")
	}
	if filter.TypeEquals != "" {
		dbQuery = dbQuery.Where("type = ?", filter.TypeEquals)
	}
	if filter.RyIDEquals != "" {
		dbQuery = dbQuery.Where("ry_id = ?", filter.RyIDEquals)
	}

	return dbQuery, nil

}

// GetByNameForOperator retrieves a TLD by name only when it belongs to the
// given operator scope. Tenant isolation is enforced here, in SQL, per
// ADR-0006: a TLD operated by another tenant is indistinguishable from a TLD
// that does not exist (entities.ErrTLDNotFound). Phases are preloaded the
// same way GetByName(preloadAll=false) does; counts are not computed.
func (repo *GormTLDRepository) GetByNameForOperator(ctx context.Context, scope entities.OperatorID, name string) (*entities.TLD, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	dbtld := &TLD{}
	err := dbFrom(ctx, repo.db).
		Preload("Phases.LifecyclePolicy").
		Where("name = ? AND ry_id = ?", name, scope.String()).
		First(dbtld).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, entities.ErrTLDNotFound
		}
		return nil, fmt.Errorf("GetByNameForOperator(name=%s): %w", name, err)
	}
	return FromDBTLD(dbtld), nil
}

// LockTLD takes the TLD's row lock for the transaction ctx carries
// (repositories.TLDLocker). The lock is FOR NO KEY UPDATE: writers of the
// TLD's phases wait for each other, while a domain insert, which takes KEY
// SHARE on this row to check its foreign key, does not wait for them. Outside a transaction the lock is released as
// soon as it is taken, so it serializes nothing.
func (repo *GormTLDRepository) LockTLD(ctx context.Context, name string) error {
	var locked []string
	if err := dbFrom(ctx, repo.db).Raw("SELECT name FROM tlds WHERE name = ? FOR NO KEY UPDATE", name).Scan(&locked).Error; err != nil {
		return fmt.Errorf("lock TLD %s: %w", name, err)
	}
	return nil
}
