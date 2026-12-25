package postgres

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/miekg/dns"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
	"gorm.io/gorm"
)

// DomainRepository is the postgres implementation of the DomainRepository Interface
type DomainRepository struct {
	db         *gorm.DB
	repository entities.RepositoryID
}

// NewDomainRepository creates a new DomainRepository.
// The repository stores a ROID's number only; it reads it back with
// repository, the installation's repository ID (ADR 0017).
func NewDomainRepository(db *gorm.DB, repository entities.RepositoryID) *DomainRepository {
	return &DomainRepository{db: db, repository: repository}
}

// orderDS keeps a domain's DS records in the order they were written.
func orderDS(db *gorm.DB) *gorm.DB { return db.Order("domain_ds_records.id") }

// Create stores a new domain with its DS records and its nameservers, in
// one transaction, and returns it as stored.
//
// d.Hosts are host objects the caller read and checked: each is linked only
// if it is still as it was checked, its version (UpdatedAt) and its sponsor.
// The hosts are locked in ROID order after the domain's row is written, the
// order every domain and host write takes them in (UpdateDomainIfUnchanged),
// so the check cannot pass a host that another command is changing: an
// approved transfer that takes a host with its domain (ADR 0006, one host
// model) either commits first, and the create is refused, or finds the new
// link when it gets the lock, and leaves the host with its sponsor. A host
// changed or deleted since it was checked is ErrDomainChanged and nothing
// is written: the command is to be checked again, as an update is. The
// hosts' linked and in-bailiwick flags are recomputed and their versions
// advanced, as an update does.
//
// A name already registered is ErrDomainAlreadyExists.
func (dr *DomainRepository) Create(ctx context.Context, d *entities.Domain) (*entities.Domain, error) {
	dbDomain := ToDBDomain(d)
	type checkedHost struct {
		version time.Time
		sponsor string
	}
	checked := map[int64]checkedHost{}
	hostIDs := make([]int64, 0, len(d.Hosts))
	for _, h := range d.Hosts {
		id, err := h.RoID.Int64()
		if err != nil {
			return nil, err
		}
		if _, twice := checked[id]; twice {
			continue
		}
		hostIDs = append(hostIDs, id)
		// To the microsecond, as a version is stored: a host just created
		// is returned with the clock's nanoseconds.
		checked[id] = checkedHost{version: h.UpdatedAt.Truncate(time.Microsecond), sponsor: h.ClID.String()}
	}
	stored := &Domain{}
	err := dbFrom(ctx, dr.db).Transaction(func(tx *gorm.DB) error {
		// The host rows are not this write's to make or change: only the
		// links are.
		if err := tx.Omit("Hosts").Create(dbDomain).Error; err != nil {
			return err
		}
		if len(hostIDs) > 0 {
			var locked []struct {
				RoID      int64
				ClID      string
				UpdatedAt time.Time
			}
			if err := tx.Raw("SELECT ro_id, cl_id, updated_at FROM hosts WHERE ro_id IN ? ORDER BY ro_id FOR UPDATE", hostIDs).Scan(&locked).Error; err != nil {
				return err
			}
			if len(locked) != len(hostIDs) {
				return errNotWritten // one was deleted since it was checked
			}
			for _, l := range locked {
				if c := checked[l.RoID]; !l.UpdatedAt.Equal(c.version) || l.ClID != c.sponsor {
					return errNotWritten // the host changed since it was checked
				}
			}
			for _, id := range hostIDs {
				if err := tx.Exec("INSERT INTO domain_hosts (domain_ro_id, host_ro_id) VALUES (?, ?)", dbDomain.RoID, id).Error; err != nil {
					return err
				}
			}
			if err := recomputeHostLinks(tx, hostIDs, time.Now().UTC()); err != nil {
				return err
			}
		}
		// Read back in the transaction: the hosts as this create left them,
		// with their addresses, as the caller gave them and as the
		// domain.registered event records them.
		return tx.Preload("Hosts.Addresses").Preload("DSRecords", orderDS).First(stored, dbDomain.RoID).Error
	})
	switch {
	case errors.Is(err, errNotWritten):
		return nil, entities.ErrDomainChanged
	case isUniqueViolation(err):
		return nil, entities.ErrDomainAlreadyExists
	case err != nil:
		return nil, err
	}
	return ToDomain(stored, dr.repository), nil
}

// Bulk Create Creates multiple domains in the repository, useful when importing data. Does not persist Hosts if present
func (r *DomainRepository) BulkCreate(ctx context.Context, doms []*entities.Domain) error {
	dbdoms := make([]*Domain, len(doms))
	for i, dom := range doms {
		dbdoms[i] = ToDBDomain(dom)
	}
	return dbFrom(ctx, r.db).Omit("Hosts").Create(dbdoms).Error // We omit Hosts as we manage these through the Host linking functions; DS records are written with their domain
}

// GetDomainByID retrieves a domain from the database by its ID
func (dr *DomainRepository) GetDomainByID(ctx context.Context, id int64, preloadHosts bool) (*entities.Domain, error) {
	var err error
	d := &Domain{}
	if preloadHosts {
		err = dbFrom(ctx, dr.db).Preload("Hosts").Preload("DSRecords", orderDS).First(d, id).Error
	} else {
		err = dbFrom(ctx, dr.db).Preload("DSRecords", orderDS).First(d, id).Error
	}
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, entities.ErrDomainNotFound
		}
		return nil, err
	}
	return ToDomain(d, dr.repository), err
}

// GetDomainByName retrieves a domain from the database by its name it returns ErrDomainNotFound if the domain does not exist
func (dr *DomainRepository) GetDomainByName(ctx context.Context, name string, preloadHosts bool) (*entities.Domain, error) {
	var err error
	d := &Domain{}
	if preloadHosts {
		// With their addresses, the glue of in-bailiwick nameservers.
		err = dbFrom(ctx, dr.db).Preload("Hosts.Addresses").Preload("DSRecords", orderDS).Where("name = ?", name).First(d).Error
	} else {
		err = dbFrom(ctx, dr.db).Preload("DSRecords", orderDS).Where("name = ?", name).First(d).Error
	}
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, entities.ErrDomainNotFound
		}
		return nil, err
	}
	return ToDomain(d, dr.repository), nil
}

// GetDomainsByNames retrieves multiple domains from the database by their names.
// Returns the found domains; names that don't exist are silently skipped.
func (dr *DomainRepository) GetDomainsByNames(ctx context.Context, names []string, preloadHosts bool) ([]*entities.Domain, error) {
	if len(names) == 0 {
		return nil, nil
	}

	var dbDomains []Domain
	q := dbFrom(ctx, dr.db).Preload("DSRecords", orderDS)
	if preloadHosts {
		q = q.Preload("Hosts")
	}
	if err := q.Where("name IN ?", names).Find(&dbDomains).Error; err != nil {
		return nil, err
	}

	result := make([]*entities.Domain, len(dbDomains))
	for i := range dbDomains {
		result[i] = ToDomain(&dbDomains[i], dr.repository)
	}
	return result, nil
}

// ExistingNames returns the names among names that are registered, from the
// unique index on name alone: no row is read.
func (dr *DomainRepository) ExistingNames(ctx context.Context, names []string) ([]string, error) {
	if len(names) == 0 {
		return nil, nil
	}
	var found []string
	err := dbFrom(ctx, dr.db).Model(&Domain{}).Where("name IN ?", names).Pluck("name", &found).Error
	return found, err
}

// UpdateDomain updates a domain in the database.
//
// It is an UPDATE, not a Save. Save() writes the row by primary key and inserts
// it when no row matches, so a stale or hand-built entity could create a domain
// through an update path, and it writes the Hosts association too — links have
// their own methods (AddHostToDomain, RemoveHostFromDomain) and do not belong
// in a column update. DS records are left alone for the same reason: a column
// update never adds or drops one.
//
// The tld_name in the WHERE is the #415 guard: an entity whose TLDName has been
// changed away from the row's own TLD matches nothing and is reported as
// missing, rather than moving the domain between TLDs — and therefore between
// operators (ADR-0006).
func (dr *DomainRepository) UpdateDomain(ctx context.Context, d *entities.Domain) (*entities.Domain, error) {
	dbDomain := ToDBDomain(d)
	// Save() let GORM stamp updated_at; an explicit Select("*") does not, and
	// no caller sets it. Stamp it here so the column keeps meaning what it did.
	dbDomain.UpdatedAt = time.Now().UTC()
	res := dbFrom(ctx, dr.db).
		Model(&Domain{}).
		Where("ro_id = ? AND tld_name = ?", dbDomain.RoID, dbDomain.TLDName).
		Select("*").
		Omit("Hosts", "DSRecords").
		Updates(dbDomain)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, entities.ErrDomainNotFound
	}
	return ToDomain(dbDomain, dr.repository), nil
}

// UpdateDomainColumnsIfUnchanged saves the domain's own columns, not its
// nameservers or DS records, if the stored domain still has the version and
// sponsor of d as read; otherwise it is ErrDomainChanged, or
// ErrDomainNotFound if the domain is gone. msgs, the poll messages the
// change causes, are queued in the same transaction, so a message is never
// sent for a change that was not written. The lifecycle processing (expiry,
// auto-renewal, restore) and the admin status changes write through it, so
// none of them overwrites a change it did not see, such as a renew.
func (dr *DomainRepository) UpdateDomainColumnsIfUnchanged(ctx context.Context, d *entities.Domain, msgs ...*entities.PollMessage) (*entities.Domain, error) {
	dbDomain := ToDBDomain(d)
	err := dbFrom(ctx, dr.db).Transaction(func(tx *gorm.DB) error {
		if err := updateDomainRowIfAt(tx, dbDomain, d.UpdatedAt); err != nil {
			return err
		}
		return queueMessages(tx, msgs, 0)
	})
	if err != nil {
		return nil, dr.notWritten(ctx, dbDomain.RoID, err)
	}
	return dr.GetDomainByID(ctx, dbDomain.RoID, true)
}

// updateDomainRowIfAt writes the domain's own columns if the stored domain
// still has version read and the same sponsor, stamping a new version. The
// row stays locked until the transaction ends.
func updateDomainRowIfAt(tx *gorm.DB, dbDomain *Domain, read time.Time) error {
	return updateDomainRowIfAtFrom(tx, dbDomain, read, dbDomain.ClID)
}

// updateDomainRowIfAtFrom is updateDomainRowIfAt for a write that changes
// the sponsor: the stored domain must still have version read and sponsor
// readSponsor.
func updateDomainRowIfAtFrom(tx *gorm.DB, dbDomain *Domain, read time.Time, readSponsor string) error {
	dbDomain.UpdatedAt = time.Now().UTC()
	return written(updateIfAt(tx.Model(&Domain{}).Where("ro_id = ? AND cl_id = ?", dbDomain.RoID, readSponsor), read).
		Select("*").Omit("ro_id", "created_at", "Hosts", "DSRecords").Updates(dbDomain))
}

// notWritten turns a conditional write's errNotWritten into
// ErrDomainChanged, or ErrDomainNotFound if the domain is gone.
func (dr *DomainRepository) notWritten(ctx context.Context, roid int64, err error) error {
	if !errors.Is(err, errNotWritten) {
		return err
	}
	var n int64
	if err := dbFrom(ctx, dr.db).Model(&Domain{}).Where("ro_id = ?", roid).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return entities.ErrDomainNotFound
	}
	return entities.ErrDomainChanged
}

// UpdateDomainIfUnchanged saves the domain, its nameservers and its DS
// records in one transaction, and returns the domain as stored. It is the
// EPP server's write.
//
// d.UpdatedAt is the version the caller read: the domain is written only if
// the stored domain still has it and the same sponsor, so two commands that
// read the same domain cannot each overwrite the other's change; the second
// is ErrDomainChanged, to be read and checked again. A domain deleted since
// it was read is ErrDomainNotFound, never written back.
//
// Locks are taken in one order, domains before hosts, as the host writes
// take them: the domain's row, then every host linked before or after, in
// ROID order. A host newly linked must still be as the caller checked it
// (its version), or the write is ErrDomainChanged, to be checked again. The
// hosts' linked and in-bailiwick flags are recomputed after the links
// change, in a statement of its own, and their versions advanced so a host
// update that read them before cannot write the old flags back.
//
// A domain written pendingDelete must have no host objects under it
// (ErrEPPSubordinateHosts). Host writes that place a host under a domain
// lock the domain's row first, so the check cannot miss one placed
// meanwhile.
func (dr *DomainRepository) UpdateDomainIfUnchanged(ctx context.Context, d *entities.Domain) (*entities.Domain, error) {
	dbDomain := ToDBDomain(d)
	checked := map[int64]time.Time{}
	hostIDs := make([]int64, 0, len(d.Hosts))
	for _, h := range d.Hosts {
		id, err := h.RoID.Int64()
		if err != nil {
			return nil, err
		}
		hostIDs = append(hostIDs, id)
		checked[id] = h.UpdatedAt
	}
	stored := &Domain{}
	err := dbFrom(ctx, dr.db).Transaction(func(tx *gorm.DB) error {
		if err := updateDomainRowIfAt(tx, dbDomain, d.UpdatedAt); err != nil {
			return err
		}
		var before []int64
		if err := tx.Raw("SELECT host_ro_id FROM domain_hosts WHERE domain_ro_id = ?", dbDomain.RoID).Scan(&before).Error; err != nil {
			return err
		}
		affected := unionIDs(before, hostIDs)
		if len(affected) > 0 {
			var locked []struct {
				RoID      int64
				UpdatedAt time.Time
			}
			if err := tx.Raw("SELECT ro_id, updated_at FROM hosts WHERE ro_id IN ? ORDER BY ro_id FOR UPDATE", affected).Scan(&locked).Error; err != nil {
				return err
			}
			versions := map[int64]time.Time{}
			for _, l := range locked {
				versions[l.RoID] = l.UpdatedAt
			}
			for _, id := range hostIDs {
				if slices.Contains(before, id) {
					continue // linked already: not checked now
				}
				if v, ok := versions[id]; !ok || !v.Equal(checked[id]) {
					return errNotWritten // the host changed since it was checked
				}
			}
		}
		if err := tx.Exec("DELETE FROM domain_hosts WHERE domain_ro_id = ?", dbDomain.RoID).Error; err != nil {
			return err
		}
		for _, id := range hostIDs {
			if err := tx.Exec("INSERT INTO domain_hosts (domain_ro_id, host_ro_id) VALUES (?, ?)", dbDomain.RoID, id).Error; err != nil {
				return err
			}
		}
		if err := recomputeHostLinks(tx, affected, dbDomain.UpdatedAt); err != nil {
			return err
		}
		if err := tx.Where("domain_ro_id = ?", dbDomain.RoID).Delete(&DomainDSRecord{}).Error; err != nil {
			return err
		}
		if len(dbDomain.DSRecords) > 0 {
			for i := range dbDomain.DSRecords {
				dbDomain.DSRecords[i].ID = 0
				dbDomain.DSRecords[i].DomainRoID = dbDomain.RoID
			}
			if err := tx.Create(&dbDomain.DSRecords).Error; err != nil {
				return err
			}
		}
		if d.Status.PendingDelete {
			var sub int64
			if err := tx.Table("hosts h").Where("h.cl_id = ? AND "+hostUnderDomainSQL, dbDomain.ClID, dbDomain.Name).Count(&sub).Error; err != nil {
				return err
			}
			if sub > 0 {
				return fmt.Errorf("%w: %s", entities.ErrEPPSubordinateHosts, dbDomain.Name)
			}
		}
		// Read back in the transaction, which holds the row: the result is
		// this update, not a later one.
		return tx.Preload("Hosts").Preload("DSRecords", orderDS).First(stored, dbDomain.RoID).Error
	})
	if err != nil {
		return nil, dr.notWritten(ctx, dbDomain.RoID, err)
	}
	return ToDomain(stored, dr.repository), nil
}

// recomputeHostLinks sets the linked and in-bailiwick flags of hosts ids
// from the links as they now are, and advances their versions to at, so a
// host update that read them before cannot write the old flags back.
func recomputeHostLinks(tx *gorm.DB, ids []int64, at time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	return tx.Exec(`UPDATE hosts h SET
		linked = EXISTS (SELECT 1 FROM domain_hosts dh WHERE dh.host_ro_id = h.ro_id),
		in_bailiwick = EXISTS (SELECT 1 FROM domain_hosts dh JOIN domains d ON d.ro_id = dh.domain_ro_id
			WHERE dh.host_ro_id = h.ro_id AND substring(h.name from position('.' in h.name) + 1) = d.name),
		updated_at = ?
		WHERE h.ro_id IN ?`, at, ids).Error
}

// unionIDs is the IDs in a or b, each once.
func unionIDs(a, b []int64) []int64 {
	seen := map[int64]bool{}
	var out []int64
	for _, id := range append(append([]int64{}, a...), b...) {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// DeleteDomainByID deletes a domain by its roid, within scope. A domain that
// does not exist, or that is in a TLD outside the scope, is ErrDomainNotFound.
func (dr *DomainRepository) DeleteDomainByID(ctx context.Context, scope entities.RegistryScope, id int64) error {
	q, err := scopeToTLDs(dbFrom(ctx, dr.db).Where("ro_id = ?", id), scope)
	if err != nil {
		return err
	}
	return deletedOrNotFound(q.Delete(&Domain{}), entities.ErrDomainNotFound)
}

// DeleteDomainByName deletes a domain by its name, within scope. A domain that
// does not exist, or that is in a TLD outside the scope, is ErrDomainNotFound.
func (dr *DomainRepository) DeleteDomainByName(ctx context.Context, scope entities.RegistryScope, name string) error {
	q, err := scopeToTLDs(dbFrom(ctx, dr.db).Where("name = ?", name), scope)
	if err != nil {
		return err
	}
	return deletedOrNotFound(q.Delete(&Domain{}), entities.ErrDomainNotFound)
}

// ListDomains retrieves domains from the database applying optional filters and cursor-based pagination.
// It constructs a query that orders domain records by their primary key (ro_id) in ascending order.
// It supports filtering by various domain attributes such as client ID, TLD name, domain name (both exact and partial matches),
// ROID, and by creation or expiry dates (before/after).
//
// If a page cursor is provided, the query starts after the given ro_id. The query limits the results to
// (PageSize + 1) records to determine if there is an additional page. If more results exist than PageSize,
// a new cursor is set to the ro_id of the last returned domain, enabling further pagination.
func (dr *DomainRepository) ListDomains(ctx context.Context, params queries.ListItemsQuery) ([]*entities.Domain, string, error) {
	// Create a query and order by our pk
	dbQuery := dbFrom(ctx, dr.db).Preload("DSRecords", orderDS).Order("ro_id ASC")

	// Add cursor pagination if a cursor is provided
	if params.PageCursor != "" {
		cursor, err := getInt64RoidFromDomainRoidString(params.PageCursor)
		if err != nil {
			return nil, "", fmt.Errorf("invalid page cursor: %w", err)
		}
		dbQuery = dbQuery.Where("ro_id > ?", cursor)
	}

	// Add filters if provided
	var err error
	if params.Filter != nil {
		// cast interface to ListDomainsQueryFilter
		if filter, ok := params.Filter.(queries.ListDomainsFilter); !ok {
			return nil, "", ErrInvalidFilterType
		} else {
			if dbQuery, err = setDomainFilters(dbQuery, filter); err != nil {
				return nil, "", err
			}
		}
	}

	// Limit the number of results
	dbQuery = dbQuery.Limit(params.PageSize + 1) // Fetch one more than the page size to determine if there is a next page

	// Execute the query
	dbDomains := []*Domain{}
	err = dbQuery.Find(&dbDomains).Error
	if err != nil {
		return nil, "", err
	}

	// Check if there is a next page
	hasMore := len(dbDomains) == params.PageSize+1
	if hasMore {
		// Return up to PageSize
		dbDomains = dbDomains[:params.PageSize]
	}

	// Map the DBDomains to Domains
	domains := make([]*entities.Domain, len(dbDomains))
	for i, d := range dbDomains {
		domains[i] = ToDomain(d, dr.repository)
	}

	// Set the cursor to the last element if needed
	var newCursor string
	if hasMore {
		newCursor = domains[len(domains)-1].RoID.String()
	}

	return domains, newCursor, nil
}

// AddHostToDomain adds a domain_hosts association to the database
func (dr *DomainRepository) AddHostToDomain(ctx context.Context, domRoID int64, hostRoid int64) error {
	return dbFrom(ctx, dr.db).Model(&Domain{RoID: domRoID}).Association("Hosts").Append(&Host{RoID: hostRoid})
}

// RemoveHostFromDomain removes a domain_hosts association from the
// database, and recomputes the host's linked and in-bailiwick flags from the
// links that are left: a create or an update stored them when it linked the
// host, and a purge removes the domain's links through here.
func (dr *DomainRepository) RemoveHostFromDomain(ctx context.Context, domRoID int64, hostRoid int64) error {
	return dbFrom(ctx, dr.db).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&Domain{RoID: domRoID}).Association("Hosts").Delete(&Host{RoID: hostRoid}); err != nil {
			return err
		}
		return recomputeHostLinks(tx, []int64{hostRoid}, time.Now().UTC())
	})
}

// GetHostsForDomain retrieves the hosts associated with an active domain
type ActiveDomainQueryResult struct {
	Domain string
	Host   string
}

// GetActiveDomainsWithHosts gets the domains that are flagged as active and their associated hosts
// This data is used to build the NS records for a given TLD
func (dr *DomainRepository) GetActiveDomainsWithHosts(ctx context.Context, params queries.ActiveDomainsWithHostsQuery) ([]dns.RR, error) {
	var queryResults []ActiveDomainQueryResult
	err := dr.db.Raw(`
		SELECT dom.name AS domain, ho.name AS host
		FROM public.domains dom
		LEFT JOIN domain_hosts dh ON dh.domain_ro_id = dom.ro_id
		LEFT JOIN hosts ho ON dh.host_ro_id = ho.ro_id
		WHERE dom.tld_name = ?
		AND COALESCE(dom.inactive, false) = false
		AND COALESCE(dom.pending_delete, false) = false
		AND COALESCE(dom.client_hold, false) = false
		AND COALESCE(dom.server_hold, false) = false
	`, params.TldName).Scan(&queryResults).Error
	if err != nil {
		return nil, err
	}

	// Convert to DNS NS
	response := make([]dns.RR, len(queryResults))
	for i, result := range queryResults {
		ns, err := dns.NewRR(fmt.Sprintf("%s. 3600 IN NS %s", result.Domain, result.Host))
		if err != nil {
			return nil, err
		}
		response[i] = ns
	}

	return response, nil
}

// GetActiveDomainDS returns the DS records of the TLD's delegated domains:
// active, not pending delete, and linked to at least one nameserver. The
// link is checked itself, not inferred from the inactive flag, which is
// written separately from it: a DS record is only meaningful beside an NS.
func (dr *DomainRepository) GetActiveDomainDS(ctx context.Context, tld string) ([]dns.RR, error) {
	var rows []struct {
		Domain     string
		KeyTag     int
		Algorithm  int
		DigestType int
		Digest     string
	}
	err := dbFrom(ctx, dr.db).Raw(`
		SELECT dom.name AS domain, ds.key_tag, ds.algorithm, ds.digest_type, ds.digest
		FROM public.domains dom
		JOIN domain_ds_records ds ON ds.domain_ro_id = dom.ro_id
		WHERE dom.tld_name = ?
		AND COALESCE(dom.inactive, false) = false
		AND COALESCE(dom.pending_delete, false) = false
		AND COALESCE(dom.client_hold, false) = false
		AND COALESCE(dom.server_hold, false) = false
		AND EXISTS (SELECT 1 FROM domain_hosts dh WHERE dh.domain_ro_id = dom.ro_id)
		ORDER BY dom.name, ds.id
	`, tld).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]dns.RR, 0, len(rows))
	for _, r := range rows {
		rr, err := dns.NewRR(fmt.Sprintf("%s. 3600 IN DS %d %d %d %s", r.Domain, r.KeyTag, r.Algorithm, r.DigestType, r.Digest))
		if err != nil {
			return nil, fmt.Errorf("DS record of %s: %w", r.Domain, err)
		}
		out = append(out, rr)
	}
	return out, nil
}

// GlueQueryResult is a struct to hold the results of a query for glue records
// This is used to build the A or AAAA records (GLUE) for a given TLD
// These records are needed for in-bailiwick NS records
type GlueQueryResult struct {
	Host    string
	Address string
	Version int
}

// glueDomainSQL is, for a host h and the TLD @tld, the name registered in
// the TLD that the host is at or below, and NULL for a host that is not
// below the TLD. It is entities.DomainName.GlueDomainIn in SQL, and a test
// holds the two together. The condition is hostUnderDomainSQL's, so
// idx_hosts_name_reverse serves it.
const glueDomainSQL = `CASE WHEN reverse(h.name) LIKE reverse('.' || @tld) || '%'
	THEN substring(left(h.name, length(h.name) - length(@tld) - 1) from '[^.]+$') || '.' || @tld END`

// delegatedDomainSQL is the condition on the domains row alias that the
// TLD's zone delegates it: active, not held, not pending delete and with at
// least one nameserver, as GetActiveDomainDS reads it.
func delegatedDomainSQL(alias string) string {
	return strings.ReplaceAll(`COALESCE(dom.inactive, false) = false
		AND COALESCE(dom.pending_delete, false) = false
		AND COALESCE(dom.client_hold, false) = false
		AND COALESCE(dom.server_hold, false) = false
		AND EXISTS (SELECT 1 FROM domain_hosts l WHERE l.domain_ro_id = dom.ro_id)`, "dom.", alias+".")
}

// GetActiveDomainGlue returns the glue of a TLD's zone: the addresses of
// the hosts that are in the zone's bailiwick, each once, in a stable order.
//
// A host's addresses are published when all four hold:
//
//  1. the host's name is below the TLD (in-bailiwick, RFC 9499 section 7);
//  2. the name registered in the TLD that it is at or below
//     (entities.DomainName.GlueDomainIn) is delegated in the zone, so the
//     address sits below a zone cut and is glue, not authoritative data,
//     and is not left behind when its domain leaves the zone (orphan glue,
//     SAC048);
//  3. a delegated domain of the TLD has the host as a nameserver, so the
//     zone refers to it;
//  4. the host is sponsored by the sponsor of that registered name. Host
//     names are unique per registrar only, and no registrar publishes an
//     address under another's domain (ADR 0020, the "wide glue" risk).
//     It also leaves one host per name, so no record comes twice.
//
// That is in-domain glue and sibling glue in the terms of RFC 9471, and
// nothing else. It is decided by name and by the zone as it is now: the
// stored hosts.in_bailiwick flag is not read, because it belongs to the
// host and not to a zone (a host of one TLD that a domain of another uses
// carries it into both), and an import can leave it unset.
func (dr *DomainRepository) GetActiveDomainGlue(ctx context.Context, tld string) ([]dns.RR, error) {
	var queryResults []GlueQueryResult
	err := dbFrom(ctx, dr.db).Raw(`
		SELECT h.name AS host, ha.address, ha.version
		FROM hosts h
		JOIN host_addresses ha ON ha.host_ro_id = h.ro_id
		JOIN domains cut ON cut.name = `+glueDomainSQL+` AND cut.cl_id = h.cl_id
		WHERE reverse(h.name) LIKE reverse('.' || @tld) || '%'
		AND cut.tld_name = @tld
		AND `+delegatedDomainSQL("cut")+`
		AND EXISTS (SELECT 1 FROM domain_hosts dh JOIN domains dom ON dom.ro_id = dh.domain_ro_id
			WHERE dh.host_ro_id = h.ro_id AND dom.tld_name = @tld
			AND `+delegatedDomainSQL("dom")+`)
		ORDER BY h.name, ha.version, ha.address
	`, map[string]any{"tld": tld}).Scan(&queryResults).Error
	if err != nil {
		return nil, err
	}

	// Convert to DNS A or AAAA
	response := make([]dns.RR, len(queryResults))
	for i, result := range queryResults {
		t := "A"
		if result.Version == 6 {
			t = "AAAA"
		}
		rr, err := dns.NewRR(fmt.Sprintf("%s. 3600 IN %s %s", result.Host, t, result.Address))
		if err != nil {
			return nil, err
		}
		response[i] = rr

	}

	return response, nil
}

// Count returns the number of domains in the database
func (dr *DomainRepository) Count(ctx context.Context, filter queries.ListDomainsFilter) (int64, error) {
	var count int64

	// If no filters are provided, attempt to use pg_class estimates for performance (except in tests).
	if filter.IsEmpty() && flag.Lookup("test.v") == nil {
		err := dbFrom(ctx, dr.db).Raw("SELECT COALESCE(reltuples::bigint, 0) FROM pg_class WHERE relname = 'domains'").Scan(&count).Error
		if err == nil && count > 0 {
			return count, nil
		}
	}

	// Create a query object
	dbQuery := dbFrom(ctx, dr.db).Model(&Domain{})

	// Add filters
	var err error
	if dbQuery, err = setDomainFilters(dbQuery, filter); err != nil {
		return 0, err
	}

	// Execute the query
	err = dbQuery.Count(&count).Error

	// Return the count
	return count, err
}

// activeGAPhaseFilter is a SQL condition that restricts results to domains whose
// TLD has at least one currently active GA phase. A phase is active when its
// start date is in the past and it either has no end date or the end date is in
// the future. This prevents lifecycle workflows from processing domains in
// "sleeping" TLDs that have no active phase.
const activeGAPhaseFilter = `EXISTS (
	SELECT 1 FROM phases
	WHERE phases.tld_name = domains.tld_name
	  AND phases.type = 'GA'
	  AND phases.starts <= NOW()
	  AND (phases.ends IS NULL OR phases.ends > NOW())
)`

// ListExpiringDomains returns a list of domains that are expiring before the given time. These domain objects have minimal properties filled: RoID, Name and ExpiryDate.
// Domains in a TLD with no active GA phase are never listed. held says what to do with the domains of a registrar whose expiry processing is held (ADR 0028): the expiry loop works from this listing and asks for them to be left out.
func (dr *DomainRepository) ListExpiringDomains(ctx context.Context, before time.Time, pagesize int, clid, tld, cursor string, held entities.HeldFilter) ([]*entities.Domain, error) {
	roidInt, err := getInt64RoidFromDomainRoidString(cursor)
	if err != nil {
		return nil, err
	}

	var dbDomains []*Domain
	err = dbFrom(ctx, dr.db).Order("ro_id ASC").Select("ro_id", "name", "expiry_date").Where(&Domain{ClID: clid, TLDName: tld}).Where("expiry_date <= ? AND COALESCE(pending_delete, false) = false AND COALESCE(pending_renew, false) = false AND COALESCE(pending_restore, false) = false", before).Where(activeGAPhaseFilter).Scopes(heldScope(held)).Limit(pagesize).Find(&dbDomains, "ro_id > ?", roidInt).Error
	if err != nil {
		return nil, err
	}

	domains := make([]*entities.Domain, len(dbDomains))
	for i, d := range dbDomains {
		domains[i] = ToDomain(d, dr.repository)
	}

	return domains, nil
}

// CountExiringDomains returns the number of domains that are expiring within the given number of days
func (dr *DomainRepository) CountExpiringDomains(ctx context.Context, before time.Time, clid, tld string, held entities.HeldFilter) (int64, error) {
	var count int64
	err := dbFrom(ctx, dr.db).Model(&Domain{}).Where(&Domain{ClID: clid, TLDName: tld}).Where("expiry_date <= ? AND COALESCE(pending_delete, false) = false AND COALESCE(pending_renew, false) = false AND COALESCE(pending_restore, false) = false", before).Where(activeGAPhaseFilter).Scopes(heldScope(held)).Count(&count).Error
	return count, err
}

// ListPurgeableDomains returns a list of domains that are pending deletion and
// whose purge date falls on or before the given cutoff time.
//
// Note: the parameter order (clid, tld, cursor) matches the
// repositories.DomainRepository interface. A previous version of this method
// declared (clid, cursor, tld), silently swapping the two string arguments at
// the call site and dropping the TLD filter entirely.
func (dr *DomainRepository) ListPurgeableDomains(ctx context.Context, before time.Time, pagesize int, clid, tld, cursor string) ([]*entities.Domain, error) {
	roidInt, err := getInt64RoidFromDomainRoidString(cursor)
	if err != nil {
		return nil, err
	}

	var dbDomains []*Domain
	err = dbFrom(ctx, dr.db).Order("ro_id ASC").Select("ro_id", "name", "expiry_date", "purge_date").Where(&Domain{ClID: clid, TLDName: tld}).Where(purgeableFilter, before).Where(activeGAPhaseFilter).Limit(pagesize).Find(&dbDomains, "ro_id > ?", roidInt).Error
	if err != nil {
		return nil, err
	}

	domains := make([]*entities.Domain, len(dbDomains))
	for i, d := range dbDomains {
		domains[i] = ToDomain(d, dr.repository)
	}

	return domains, nil
}

// CountPurgeableDomains returns the number of domains that are pending deletion
// and whose purge date falls on or before the given cutoff time.
func (dr *DomainRepository) CountPurgeableDomains(ctx context.Context, before time.Time, clid, tld string) (int64, error) {
	var count int64
	err := dbFrom(ctx, dr.db).Model(&Domain{}).Where(&Domain{ClID: clid, TLDName: tld}).Where(purgeableFilter, before).Where(activeGAPhaseFilter).Count(&count).Error
	return count, err
}

// purgeableFilter selects the domains to purge by a time (its one
// parameter): pendingDelete with a purge date at or before it. A domain
// whose restore was requested is not purged while the restore is pending:
// it stays pendingDelete meanwhile (RFC 3915 §4), and its pending restore
// period can outlast its purge date. A lapsed restore is reverted first
// (Domain.RevertRestore), then purged.
const purgeableFilter = "purge_date <= ? AND purge_date > '0001-01-01' AND pending_delete = true AND COALESCE(pending_restore, false) = false"

// ListLapsedRestores returns the domains whose restore lapsed by dueBy
// (repositories.DomainRepository), served by idx_domains_pending_restore_pending_end:
// the predicate is written as the index's, so the planner can match it.
func (dr *DomainRepository) ListLapsedRestores(ctx context.Context, dueBy, afterEnd time.Time, afterRoID int64, limit int) ([]*entities.Domain, error) {
	var rows []*Domain
	err := dbFrom(ctx, dr.db).Select("ro_id", "name", "pending_restore_end").
		Where("pending_restore = true AND pending_restore_end <= ?", dueBy).
		Where("(pending_restore_end, ro_id) > (?, ?)", afterEnd, afterRoID).
		Order("pending_restore_end ASC, ro_id ASC").Limit(limit).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]*entities.Domain, len(rows))
	for i, d := range rows {
		out[i] = ToDomain(d, dr.repository)
	}
	return out, nil
}

// CountRestoredDomains returns the number of domains whose restore was requested and is pending (pendingRestore)
func (dr *DomainRepository) CountRestoredDomains(ctx context.Context, clid, tld string) (int64, error) {
	var count int64
	err := dbFrom(ctx, dr.db).Model(&Domain{}).Where(&Domain{ClID: clid, TLDName: tld}).Where("COALESCE(pending_restore, false) = true").Where(activeGAPhaseFilter).Count(&count).Error
	return count, err
}

// ListRestoredDomains returns a list of domains whose restore was requested and is pending (pendingRestore)
func (dr *DomainRepository) ListRestoredDomains(ctx context.Context, pagesize int, clid, tld, cursor string) ([]*entities.Domain, error) {
	roidInt, err := getInt64RoidFromDomainRoidString(cursor)
	if err != nil {
		return nil, err
	}

	var dbDomains []*Domain
	err = dbFrom(ctx, dr.db).Order("ro_id ASC").Select("ro_id", "name", "cl_id").Where(&Domain{ClID: clid, TLDName: tld}).Where("COALESCE(pending_restore, false) = true").Where(activeGAPhaseFilter).Limit(pagesize).Find(&dbDomains, "ro_id > ?", roidInt).Error
	if err != nil {
		return nil, err
	}

	domains := make([]*entities.Domain, len(dbDomains))
	for i, d := range dbDomains {
		domains[i] = ToDomain(d, dr.repository)
	}

	return domains, nil
}

// getInt64RoidFromDomainRoidString converts a ROID string (1234_DOM-APEX) to an int64 (1234) if it is a valid DOMAIN_ROID_ID.
// It returns an error if the ROID is invalid.
// If the ROID is empty, it returns 0 and no error (e.g. no pagination is neeced)
func getInt64RoidFromDomainRoidString(roidString string) (int64, error) {
	// If the cursor is empty, we don't need to paginate, this is not an error
	if roidString == "" {
		return 0, nil
	}
	roid := entities.RoidType(roidString)
	if validationErr := roid.Validate(); validationErr != nil {
		return 0, validationErr
	}
	if roid.ObjectIdentifier() != entities.DOMAIN_ROID_ID {
		return 0, entities.ErrInvalidRoid
	}
	return roid.Int64()
}

func setDomainFilters(dbQuery *gorm.DB, filter queries.ListDomainsFilter) (*gorm.DB, error) {

	if filter.ClidEquals != "" {
		dbQuery = dbQuery.Where("cl_id = ?", filter.ClidEquals)
	}
	if filter.TldEquals != "" {
		dbQuery = dbQuery.Where("tld_name = ?", filter.TldEquals)
	}
	if filter.NameLike != "" {
		dbQuery = dbQuery.Where("name ILIKE ?", "%"+filter.NameLike+"%")
	}
	if filter.NameEquals != "" {
		dbQuery = dbQuery.Where("name = ?", filter.NameEquals)
	}
	if filter.RoidGreaterThan != "" {
		roidInt, err := getInt64RoidFromDomainRoidString(filter.RoidGreaterThan)
		if err != nil {
			return nil, fmt.Errorf("invalid RoId for greater than filter: %w", err)
		}
		dbQuery = dbQuery.Where("ro_id > ?", roidInt)
	}
	if filter.RoidLessThan != "" {
		roidInt, err := getInt64RoidFromDomainRoidString(filter.RoidLessThan)
		if err != nil {
			return nil, fmt.Errorf("invalid RoId for less than filter: %w", err)
		}
		dbQuery = dbQuery.Where("ro_id < ?", roidInt)
	}
	if !filter.ExpiresBefore.IsZero() {
		dbQuery = dbQuery.Where("expiry_date < ?", filter.ExpiresBefore)
	}
	if !filter.ExpiresAfter.IsZero() {
		dbQuery = dbQuery.Where("expiry_date > ?", filter.ExpiresAfter)
	}
	if !filter.CreatedBefore.IsZero() {
		dbQuery = dbQuery.Where("created_at < ?", filter.CreatedBefore)
	}
	if !filter.CreatedAfter.IsZero() {
		dbQuery = dbQuery.Where("created_at > ?", filter.CreatedAfter)
	}

	return dbQuery, nil
}

// ListEventsByDomain lists events matching the subject (domain name) in reverse chronological order.
// Results are capped at 1000 to prevent unbounded queries at scale.
func (dr *DomainRepository) ListEventsByDomain(ctx context.Context, domainName string) ([]entities.DomainEvent, error) {
	var dbEvents []DomainEventRecord
	err := dbFrom(ctx, dr.db).
		Where("subject = ?", domainName).
		Order("occurred_at DESC").
		Limit(1000).
		Find(&dbEvents).Error
	if err != nil {
		return nil, fmt.Errorf("ListEventsByDomain(domain=%s) database query failed: %w. Check that the database is accessible and the domain_events table exists", domainName, err)
	}

	events := make([]entities.DomainEvent, len(dbEvents))
	for i, dbEvent := range dbEvents {
		e, err := dbEvent.ToDomainEvent()
		if err != nil {
			return nil, fmt.Errorf("ListEventsByDomain(domain=%s) deserialization error for event ID %s: %w", domainName, dbEvent.ID, err)
		}
		events[i] = e
	}
	return events, nil
}

// ListRecentEvents lists the most recent events across all subjects in reverse chronological order
func (dr *DomainRepository) ListRecentEvents(ctx context.Context, limit int) ([]entities.DomainEvent, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	var dbEvents []DomainEventRecord
	err := dbFrom(ctx, dr.db).
		Order("occurred_at DESC").
		Limit(limit).
		Find(&dbEvents).Error
	if err != nil {
		return nil, fmt.Errorf("ListRecentEvents(limit=%d) database query failed: %w. Check that the database is accessible and the domain_events table exists", limit, err)
	}

	events := make([]entities.DomainEvent, len(dbEvents))
	for i, dbEvent := range dbEvents {
		e, err := dbEvent.ToDomainEvent()
		if err != nil {
			return nil, fmt.Errorf("ListRecentEvents(limit=%d) deserialization error for event ID %s: %w", limit, dbEvent.ID, err)
		}
		events[i] = e
	}
	return events, nil
}
