package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type dbRegistrarListItem struct {
	ClID        string `gorm:"column:cl_id"`
	Name        string `gorm:"column:name"`
	GurID       int    `gorm:"column:gur_id"`
	Status      string `gorm:"column:status"`
	IANAStatus  string `gorm:"column:iana_status"`
	Connection  string `gorm:"column:connection"`
	Autorenew   bool   `gorm:"column:autorenew"`
	DomainCount int    `gorm:"column:domain_count"`
	TLDList     string `gorm:"column:tld_list"`
	// FamilyName is NULL for a registrar in no family.
	FamilyName        *string `gorm:"column:family_name"`
	FamilyDisplayName *string `gorm:"column:family_display_name"`
}

// GormRegistrarRepository implements the RegistrarRepository interface
type GormRegistrarRepository struct {
	db *gorm.DB
}

// NewGormRegistrarRepository returns a new GormRegistrarRepository
func NewGormRegistrarRepository(db *gorm.DB) *GormRegistrarRepository {
	return &GormRegistrarRepository{
		db: db,
	}
}

// GetByClID looks up a Regsitrar by ite ClID and returns it
func (r *GormRegistrarRepository) GetByClID(ctx context.Context, clid string, preloadTLDs bool) (*entities.Registrar, error) {
	dbRar := &Registrar{}
	var err error

	if preloadTLDs {
		err = dbFrom(ctx, r.db).Preload("TLDs").Where("cl_id = ?", clid).First(dbRar).Error
	} else {
		err = dbFrom(ctx, r.db).Where("cl_id = ?", clid).First(dbRar).Error
	}

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, entities.ErrRegistrarNotFound
		}
		return nil, err
	}

	rar := FromDBRegistrar(dbRar)

	return rar, nil
}

// GetByGurID looks up a Registrar by its GurID and returns it
// TODO: FIXME: This may retrun multiple results (e.g. 9999), so we need to handle this like a list endpoint
func (r *GormRegistrarRepository) GetByGurID(ctx context.Context, gurID int) (*entities.Registrar, error) {
	dbRar := &Registrar{}

	err := dbFrom(ctx, r.db).Where("gur_id = ?", gurID).First(dbRar).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, entities.ErrRegistrarNotFound
		}
		return nil, err
	}

	rar := FromDBRegistrar(dbRar)

	return rar, nil
}

// Create Creates a new Registrar in the repository
func (r *GormRegistrarRepository) Create(ctx context.Context, rar *entities.Registrar) (*entities.Registrar, error) {
	// Map
	dbRar := ToDBRegistrar(rar)

	err := dbFrom(ctx, r.db).Omit("TLDs").Create(dbRar).Error // We omit TLDs as we manage these through the Accreditation repository
	if err != nil {
		return nil, err
	}
	// Read the data from the repo to ensure we return the same data that was written
	soredDbRar, err := r.GetByClID(ctx, rar.ClID.String(), false)
	if err != nil {
		return nil, err
	}

	return soredDbRar, nil
}

// Bulk Create Creates multiple registrars in the repository and returns the ClIDs
// that were actually inserted.
// Uses ON CONFLICT DO NOTHING so that re-runs and name collisions are skipped
// instead of failing the entire batch. Because skipped rows are silent, the
// inserted ClIDs are read back with RETURNING; callers must compare them to what
// they asked for rather than assume the whole batch landed.
func (r *GormRegistrarRepository) BulkCreate(ctx context.Context, rars []*entities.Registrar) ([]string, error) {
	if len(rars) == 0 {
		return []string{}, nil
	}
	dbRars := make([]*Registrar, len(rars))
	for i, rar := range rars {
		dbRars[i] = ToDBRegistrar(rar)
	}

	// Build the INSERT with GORM, but run it ourselves so that RETURNING yields
	// exactly the inserted rows. Scanning a conflict-skipping insert back into the
	// input slice is not reliable: GORM pairs returned rows with input rows by
	// position, which shifts as soon as one row is skipped.
	// We omit TLDs as we manage these through the Accreditation repository.
	stmt := dbFrom(ctx, r.db).Session(&gorm.Session{DryRun: true}).Omit("TLDs").
		Clauses(
			clause.OnConflict{DoNothing: true},
			clause.Returning{Columns: []clause.Column{{Name: "cl_id"}}},
		).
		Create(dbRars)
	if stmt.Error != nil {
		return nil, stmt.Error
	}

	// Run the generated statement on the same connection pool (or open transaction)
	// GORM would have used, exactly as its own create callback does.
	rows, err := dbFrom(ctx, r.db).Statement.ConnPool.QueryContext(ctx, stmt.Statement.SQL.String(), stmt.Statement.Vars...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	inserted := []string{}
	for rows.Next() {
		var clid string
		if err := rows.Scan(&clid); err != nil {
			return nil, err
		}
		inserted = append(inserted, clid)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return inserted, nil
}

// Update Updates a registrar in the repository
func (r *GormRegistrarRepository) Update(ctx context.Context, rar *entities.Registrar) (*entities.Registrar, error) {
	// map
	dbRar := ToDBRegistrar(rar)

	// TLDs are managed through the Accreditation repository. The TMCH test
	// date and the connection state each have their own writer
	// (SetTMCHTestedAt, SetConnection): a whole-row save that read the
	// registrar before one of them changed would put the old value back.
	err := dbFrom(ctx, r.db).Omit("TLDs", "TMCHTestedAt", "Connection").Save(dbRar).Error
	if err != nil {
		return nil, err
	}

	// Read the data from the repo to ensure we return the same data that was written
	storedDbRar, err := r.GetByClID(ctx, rar.ClID.String(), false)
	if err != nil {
		return nil, err
	}

	return storedDbRar, nil
}

// SetTMCHTestedAt writes the registrar's TMCH test date and no other
// column, so it cannot undo a profile or status change made since the
// caller read the registrar.
func (r *GormRegistrarRepository) SetTMCHTestedAt(ctx context.Context, clid string, testedAt *time.Time) (*entities.Registrar, error) {
	res := dbFrom(ctx, r.db).Model(&Registrar{}).Where("cl_id = ?", clid).UpdateColumn("tmch_tested_at", utcTimePtr(testedAt))
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, entities.ErrRegistrarNotFound
	}
	return r.GetByClID(ctx, clid, false)
}

// SetConnection writes the registrar's connection state and no other
// column, so it cannot undo a profile or status change made since the
// caller read the registrar.
func (r *GormRegistrarRepository) SetConnection(ctx context.Context, clid string, connection entities.RegistrarConnection) (*entities.Registrar, error) {
	if !connection.IsValid() {
		return nil, entities.ErrInvalidRegistrarConnection
	}
	res := dbFrom(ctx, r.db).Model(&Registrar{}).Where("cl_id = ?", clid).UpdateColumn("connection", connection.String())
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, entities.ErrRegistrarNotFound
	}
	return r.GetByClID(ctx, clid, false)
}

// NameTaken reports whether a registrar has name as its name or nickname.
func (r *GormRegistrarRepository) NameTaken(ctx context.Context, name string) (bool, error) {
	var n int64
	err := dbFrom(ctx, r.db).Model(&Registrar{}).Where("name = ? OR nick_name = ?", name, name).Limit(1).Count(&n).Error
	return n > 0, err
}

// Delete Deletes a registrar from the repository
func (r *GormRegistrarRepository) Delete(ctx context.Context, clid string) error {
	return dbFrom(ctx, r.db).Where("cl_id = ?", clid).Delete(&Registrar{}).Error
}

// List returns a list of registrars
func (r *GormRegistrarRepository) List(ctx context.Context, params queries.ListItemsQuery) ([]*entities.RegistrarListItem, string, error) {
	// Base query from table
	dbQuery := dbFrom(ctx, r.db).Table("registrars")

	// Resolve the filter before building the joins: domain_count is scoped to
	// filter.TLD when one is set, so the join depends on it.
	var filter queries.ListRegistrarsFilter
	if params.Filter != nil {
		var ok bool
		filter, ok = params.Filter.(queries.ListRegistrarsFilter)
		if !ok {
			return nil, "", ErrInvalidFilterType
		}
	}

	// Select optimized query fields joining aggregated count and TLD string
	selectFields := "registrars.cl_id, name, gur_id, status, autorenew, iana_status, COALESCE(connection, '') AS connection, " +
		"COALESCE(dc.domain_count, 0) as domain_count, " +
		"COALESCE(ac.tld_list, '') as tld_list, " +
		"fam.family_name, fam.family_display_name"

	// When listing the registrars accredited for one TLD, domain_count has to
	// count only that TLD's domains. An unscoped count would both display and
	// sort by the registrar's global DUMs on a per-TLD page.
	domainCountJoin := "LEFT JOIN (SELECT cl_id AS dc_cl_id, COUNT(*) as domain_count FROM domains GROUP BY cl_id) dc ON dc.dc_cl_id = registrars.cl_id"
	domainCountArgs := []any{}
	if filter.TLD != "" {
		domainCountJoin = "LEFT JOIN (SELECT cl_id AS dc_cl_id, COUNT(*) as domain_count FROM domains WHERE tld_name = ? GROUP BY cl_id) dc ON dc.dc_cl_id = registrars.cl_id"
		domainCountArgs = append(domainCountArgs, filter.TLD)
	}

	dbQuery = dbQuery.Select(selectFields).
		Joins(domainCountJoin, domainCountArgs...).
		Joins("LEFT JOIN (SELECT registrar_cl_id AS ac_cl_id, string_agg(tld_name, ',') as tld_list FROM accreditations GROUP BY registrar_cl_id) ac ON ac.ac_cl_id = registrars.cl_id").
		// A registrar is in at most one family (ADR 0025), so this adds no
		// rows. Its columns are aliased: the filters name registrars'
		// columns without a table.
		Joins("LEFT JOIN (SELECT m.cl_id AS fam_cl_id, f.name AS family_name, f.display_name AS family_display_name " +
			"FROM registrar_family_members m JOIN registrar_families f ON f.name = m.family) fam ON fam.fam_cl_id = registrars.cl_id")
	if filter.FamilyEquals != "" {
		dbQuery = dbQuery.Where("fam.family_name = ?", filter.FamilyEquals)
	}
	if filter.NoFamily {
		dbQuery = dbQuery.Where("fam.family_name IS NULL")
	}

	// Add filters if provided
	if params.Filter != nil {
		var err error
		dbQuery, err = setRegistrarFilters(dbQuery, filter)
		if err != nil {
			return nil, "", err
		}
	}

	// Filter by TLD accreditation if specified
	if filter.TLD != "" {
		dbQuery = dbQuery.Where("registrars.cl_id IN (SELECT registrar_cl_id FROM accreditations WHERE tld_name = ?)", filter.TLD)
	}

	// Apply cursor pagination and sorting
	if filter.SortBy == "domain_count" {
		if params.PageCursor != "" && strings.Contains(params.PageCursor, "|") {
			parts := strings.Split(params.PageCursor, "|")
			if len(parts) == 2 {
				cursorDomainCount, _ := strconv.Atoi(parts[0])
				cursorClID := parts[1]
				if filter.SortOrder == "asc" {
					dbQuery = dbQuery.Where(
						"COALESCE(dc.domain_count, 0) > ? OR (COALESCE(dc.domain_count, 0) = ? AND registrars.cl_id > ?)",
						cursorDomainCount, cursorDomainCount, cursorClID,
					)
				} else { // default desc
					dbQuery = dbQuery.Where(
						"COALESCE(dc.domain_count, 0) < ? OR (COALESCE(dc.domain_count, 0) = ? AND registrars.cl_id > ?)",
						cursorDomainCount, cursorDomainCount, cursorClID,
					)
				}
			}
		}

		if filter.SortOrder == "asc" {
			dbQuery = dbQuery.Order("domain_count ASC, registrars.cl_id ASC")
		} else {
			dbQuery = dbQuery.Order("domain_count DESC, registrars.cl_id ASC")
		}
	} else {
		// Default sorting by Client ID
		if params.PageCursor != "" {
			dbQuery = dbQuery.Where("registrars.cl_id > ?", params.PageCursor)
		}
		dbQuery = dbQuery.Order("registrars.cl_id ASC")
	}

	// Limit the number of results
	dbQuery = dbQuery.Limit(params.PageSize + 1) // Fetch one more than the page size to determine if there is a next page

	// Execute the query
	var dbRars []*dbRegistrarListItem
	err := dbQuery.Scan(&dbRars).Error
	if err != nil {
		return nil, "", err
	}

	// Check if there is a next page
	hasMore := len(dbRars) == params.PageSize+1
	if hasMore {
		// Return up to the page size
		dbRars = dbRars[:params.PageSize]
	}

	// Convert the results to entities
	rarList := make([]*entities.RegistrarListItem, len(dbRars))
	for i, dbRar := range dbRars {
		var tlds []string
		if dbRar.TLDList != "" {
			tlds = strings.Split(dbRar.TLDList, ",")
		} else {
			tlds = []string{}
		}

		rarList[i] = &entities.RegistrarListItem{
			ClID:        entities.ClIDType(dbRar.ClID),
			Name:        dbRar.Name,
			GurID:       dbRar.GurID,
			Status:      entities.RegistrarStatus(dbRar.Status),
			IANAStatus:  entities.IANARegistrarStatus(dbRar.IANAStatus),
			Connection:  entities.RegistrarConnection(dbRar.Connection).OrProvisioned(),
			Autorenew:   dbRar.Autorenew,
			DomainCount: dbRar.DomainCount,
			TLDCount:    len(tlds),
			TLDList:     tlds,
		}
		if dbRar.FamilyName != nil {
			rarList[i].Family = &entities.RegistrarFamilyRef{Name: *dbRar.FamilyName}
			if dbRar.FamilyDisplayName != nil {
				rarList[i].Family.DisplayName = *dbRar.FamilyDisplayName
			}
		}
	}

	// Set the cursor to the last item in the list
	var lastID string
	if hasMore && len(rarList) > 0 {
		lastRar := rarList[len(rarList)-1]
		if filter.SortBy == "domain_count" {
			lastID = fmt.Sprintf("%d|%s", lastRar.DomainCount, lastRar.ClID.String())
		} else {
			lastID = lastRar.ClID.String()
		}
	}

	return rarList, lastID, nil
}

// Count returns the total number of registrars in the repository
func (r *GormRegistrarRepository) Count(ctx context.Context) (int64, error) {
	var count int64
	err := dbFrom(ctx, r.db).Model(&Registrar{}).Count(&count).Error
	if err != nil {
		return 0, err
	}
	return count, nil
}

// IsRegistrarAccreditedForTLD checks whether the specified registrar is accredited
// for a particular top-level domain (TLD). It queries the underlying database to
// match the provided registrar ID and TLD name, returning true if accreditation
// is confirmed, and false otherwise. Any query error is also returned.
func (r *GormRegistrarRepository) IsRegistrarAccreditedForTLD(ctx context.Context, tldName, rarClID string) (bool, error) {
	var rar string
	err := dbFrom(ctx, r.db).Raw("SELECT registrar_cl_id FROM accreditations WHERE registrar_cl_id = ? AND tld_name = ?", rarClID, tldName).Scan(&rar).Error
	if err != nil {
		return false, err
	}

	return rar == rarClID, nil
}

// setRegistrarFilters applies the provided filters to the query
func setRegistrarFilters(dbQuery *gorm.DB, filter queries.ListRegistrarsFilter) (*gorm.DB, error) {
	if filter.ClidLike != "" {
		dbQuery = dbQuery.Where("cl_id ILIKE ?", "%"+filter.ClidLike+"%")
	}
	if filter.NameLike != "" {
		dbQuery = dbQuery.Where("name ILIKE ?", "%"+filter.NameLike+"%")
	}
	if filter.NickNameLike != "" {
		dbQuery = dbQuery.Where("nick_name ILIKE ?", "%"+filter.NickNameLike+"%")
	}
	if filter.GuridEquals != 0 {
		dbQuery = dbQuery.Where("gur_id = ?", filter.GuridEquals)
	}
	if filter.EmailLike != "" {
		dbQuery = dbQuery.Where("email ILIKE ?", "%"+filter.EmailLike+"%")
	}
	if filter.StatusEquals != "" {
		dbQuery = dbQuery.Where("status = ?", filter.StatusEquals)
	}
	if filter.IANAStatusEquals != "" {
		dbQuery = dbQuery.Where("iana_status = ?", filter.IANAStatusEquals)
	}
	if filter.ConnectionEquals != "" {
		dbQuery = dbQuery.Where("connection = ?", filter.ConnectionEquals)
	}
	if filter.AutorenewEquals != "" {
		dbQuery = dbQuery.Where("autorenew = ?", filter.AutorenewEquals)
	}

	return dbQuery, nil
}
