package postgres

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/internal/appcontext"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// The domains list: one filter (queries.ListDomainsFilter) read by the
// list, its count and its export, a choice of orders, and limits that keep
// a broad search from holding the database.

const (
	// domainListTimeout bounds one page of the list; domainCountTimeout the
	// count beside it, which the page can do without.
	domainListTimeout  = 15 * time.Second
	domainCountTimeout = 5 * time.Second
)

// domainStatusColumns is the column each EPP status is stored in.
var domainStatusColumns = map[string]string{
	entities.DomainStatusOK:                       "ok",
	entities.DomainStatusInactive:                 "inactive",
	entities.DomainStatusClientTransferProhibited: "client_transfer_prohibited",
	entities.DomainStatusClientUpdateProhibited:   "client_update_prohibited",
	entities.DomainStatusClientDeleteProhibited:   "client_delete_prohibited",
	entities.DomainStatusClientRenewProhibited:    "client_renew_prohibited",
	entities.DomainStatusClientHold:               "client_hold",
	entities.DomainStatusServerTransferProhibited: "server_transfer_prohibited",
	entities.DomainStatusServerUpdateProhibited:   "server_update_prohibited",
	entities.DomainStatusServerDeleteProhibited:   "server_delete_prohibited",
	entities.DomainStatusServerRenewProhibited:    "server_renew_prohibited",
	entities.DomainStatusServerHold:               "server_hold",
	entities.DomainStatusPendingCreate:            "pending_create",
	entities.DomainStatusPendingRenew:             "pending_renew",
	entities.DomainStatusPendingTransfer:          "pending_transfer",
	entities.DomainStatusPendingUpdate:            "pending_update",
	entities.DomainStatusPendingRestore:           "pending_restore",
	entities.DomainStatusPendingDelete:            "pending_delete",
}

// domainSortColumns is the column each order sorts on. The ROID breaks
// ties in every order but its own.
var domainSortColumns = map[entities.DomainSort]string{
	entities.DomainSortName:    "name",
	entities.DomainSortExpiry:  "expiry_date",
	entities.DomainSortCreated: "created_at",
}

// domainIDNPredicate keeps internationalised names. It is written out, not
// bound, so the planner can match it to idx_domains_idn.
const domainIDNPredicate = "name LIKE 'xn--%'"

// searchIndex is an index a list's search needs, and the statement that
// builds it without blocking writes.
type searchIndex struct{ name, create string }

// domainSearchIndexes serve the list's filters and orders. They are built
// CONCURRENTLY: the domains table takes writes while they build.
var domainSearchIndexes = []searchIndex{
	// name_like: a trigram index answers ILIKE '%text%' from three
	// characters up without reading the table.
	{"idx_domains_name_trgm", "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_domains_name_trgm ON domains USING gin (name gin_trgm_ops)"},
	// created_after / created_before, and the order by creation.
	{"idx_domains_created_at", "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_domains_created_at ON domains (created_at)"},
	// transferred_after: most domains never moved, so only those that did.
	{"idx_domains_transferred_at", "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_domains_transferred_at ON domains (transferred_at) WHERE transferred_at IS NOT NULL"},
	// idn: few names are internationalised.
	{"idx_domains_idn", "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_domains_idn ON domains (ro_id) WHERE " + domainIDNPredicate},
}

// domainSearchIndexLock is the advisory lock one node holds while it builds
// the indexes, so nodes starting together do not build, or drop, each
// other's.
const domainSearchIndexLock = 0x646f6d736561 // "domsea"

// ensureDomainSearchIndexes builds the list's indexes on Postgres. A
// failure is logged and not fatal: the list works without them, slower and
// under its timeout. An index a failed concurrent build left invalid is
// dropped first, or IF NOT EXISTS would keep it forever. Only one node
// does this at a time: a node that finds another at it leaves it to that
// one, since an index still being built looks invalid too.
func ensureDomainSearchIndexes(db *gorm.DB) {
	if db.Dialector.Name() != "postgres" {
		return
	}
	// The lock belongs to a session, so everything runs on one connection.
	err := db.Connection(func(conn *gorm.DB) error {
		var locked bool
		if err := conn.Raw("SELECT pg_try_advisory_lock(?)", int64(domainSearchIndexLock)).Scan(&locked).Error; err != nil {
			return fmt.Errorf("taking the index lock: %w", err)
		}
		if !locked {
			log.Printf("The domain search indexes are being built by another node; leaving them to it")
			return nil
		}
		defer conn.Exec("SELECT pg_advisory_unlock(?)", int64(domainSearchIndexLock))
		buildDomainSearchIndexes(conn)
		return nil
	})
	if err != nil {
		log.Printf("Warning: the domain search indexes were not checked: %v", err)
	}
}

func buildDomainSearchIndexes(db *gorm.DB) {
	trigrams := true
	if err := db.Exec("CREATE EXTENSION IF NOT EXISTS pg_trgm").Error; err != nil {
		trigrams = false
		log.Printf("Warning: pg_trgm is not available, so searching domains, hosts and host names by name and contacts by text has no index: %v", err)
	}
	// The indexes of the contacts list (contact_search.go), the hosts list
	// (host_search.go) and the host names list (host_name_usage.go) are
	// built the same way, under the same lock.
	indexes := append(append([]searchIndex{}, domainSearchIndexes...), contactSearchIndexes...)
	indexes = append(append(indexes, hostSearchIndexes...), hostNameUsageIndexes...)
	for _, idx := range indexes {
		if !trigrams && strings.Contains(idx.create, "gin_trgm_ops") {
			continue
		}
		var invalid int64
		err := db.Raw(`SELECT count(*) FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid
			WHERE c.relname = ? AND NOT i.indisvalid`, idx.name).Scan(&invalid).Error
		if err == nil && invalid > 0 {
			if err := db.Exec("DROP INDEX CONCURRENTLY IF EXISTS " + idx.name).Error; err != nil {
				log.Printf("Warning: failed to drop invalid index %s: %v", idx.name, err)
				continue
			}
		}
		if err := db.Exec(idx.create).Error; err != nil {
			log.Printf("Warning: failed to create index %s: %v", idx.name, err)
		}
	}
}

// withDomainSearchTimeout runs fn with a statement timeout, so a search
// that cannot use an index is stopped and answered with
// entities.ErrDomainSearchTimeout instead of running on.
func withDomainSearchTimeout(ctx context.Context, db *gorm.DB, timeout time.Duration, fn func(tx *gorm.DB) error) error {
	return withSearchTimeout(ctx, db, timeout, entities.ErrDomainSearchTimeout, fn)
}

// withSearchTimeout runs fn with a statement timeout and answers a search
// stopped by it with stopped. Inside a caller's transaction the timeout is
// left alone: it would outlive the search.
func withSearchTimeout(ctx context.Context, db *gorm.DB, timeout time.Duration, stopped error, fn func(tx *gorm.DB) error) error {
	if db.Dialector.Name() != "postgres" || appcontext.Transaction(ctx) != nil {
		return fn(dbFrom(ctx, db))
	}
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(fmt.Sprintf("SET LOCAL statement_timeout = %d", timeout.Milliseconds())).Error; err != nil {
			return fmt.Errorf("setting the search timeout: %w", err)
		}
		return fn(tx)
	})
	var pgErr *pgconn.PgError
	// query_canceled is also what a caller who went away looks like; only
	// a search stopped while its caller still waits is a timeout.
	if errors.As(err, &pgErr) && pgErr.Code == "57014" && ctx.Err() == nil {
		return stopped
	}
	return err
}

// hostRoidNumber reads v as a host ROID. No host name is one: a ROID holds
// an underscore, which no host name does.
func hostRoidNumber(v string) (int64, bool) {
	roid := entities.RoidType(strings.TrimSpace(v))
	if roid.Validate() != nil || roid.ObjectIdentifier() != entities.HOST_ROID_ID {
		return 0, false
	}
	n, err := roid.Int64()
	return n, err == nil
}

// domainRoidBound reads a ROID range bound: a domain ROID, or its number.
func domainRoidBound(v string) (int64, error) {
	if n, err := strconv.ParseInt(v, 10, 64); err == nil {
		return n, nil
	}
	n, err := getInt64RoidFromDomainRoidString(v)
	if err != nil {
		return 0, fmt.Errorf("%w: %q is not a domain ROID or its number", entities.ErrInvalidDomainFilter, v)
	}
	return n, nil
}

// setDomainFilters narrows q to the domains filter matches. now decides
// the lifecycle stages.
func setDomainFilters(q *gorm.DB, filter queries.ListDomainsFilter, now time.Time) (*gorm.DB, error) {
	if err := filter.Validate(); err != nil {
		return nil, err
	}
	if filter.ClidEquals != "" {
		q = q.Where("cl_id = ?", filter.ClidEquals)
	}
	if filter.TldEquals != "" {
		q = q.Where("tld_name = ?", filter.TldEquals)
	}
	if filter.NameLike != "" {
		q = q.Where("name ILIKE ?", "%"+filter.NameLike+"%")
	}
	if filter.NameEquals != "" {
		q = q.Where("name = ?", filter.NameEquals)
	}
	if filter.RoidGreaterThan != "" {
		n, err := domainRoidBound(filter.RoidGreaterThan)
		if err != nil {
			return nil, err
		}
		q = q.Where("ro_id > ?", n)
	}
	if filter.RoidLessThan != "" {
		n, err := domainRoidBound(filter.RoidLessThan)
		if err != nil {
			return nil, err
		}
		q = q.Where("ro_id < ?", n)
	}
	if !filter.ExpiresBefore.IsZero() {
		q = q.Where("expiry_date < ?", filter.ExpiresBefore)
	}
	if !filter.ExpiresAfter.IsZero() {
		q = q.Where("expiry_date > ?", filter.ExpiresAfter)
	}
	if !filter.CreatedBefore.IsZero() {
		q = q.Where("created_at < ?", filter.CreatedBefore)
	}
	if !filter.CreatedAfter.IsZero() {
		q = q.Where("created_at > ?", filter.CreatedAfter)
	}
	for _, status := range filter.Statuses {
		// Validate has checked the name; the column comes from the map,
		// never from the request.
		q = q.Where(domainStatusColumns[status] + " = true")
	}
	switch filter.Lifecycle {
	case entities.DomainLifecycleExpired:
		q = q.Where("expiry_date < ? AND COALESCE(pending_delete, false) = false", now)
	case entities.DomainLifecycleAddGrace:
		q = q.Where("add_period_end > ?", now)
	case entities.DomainLifecycleRenewGrace:
		q = q.Where("renew_period_end > ?", now)
	case entities.DomainLifecycleAutoRenewGrace:
		q = q.Where("auto_renew_period_end > ?", now)
	case entities.DomainLifecycleTransferGrace:
		q = q.Where("transfer_period_end > ?", now)
	case entities.DomainLifecycleRedemption:
		q = q.Where("pending_delete = true AND redemption_period_end > ?", now)
	case entities.DomainLifecyclePendingPurge:
		q = q.Where("pending_delete = true AND redemption_period_end <= ?", now)
	case entities.DomainLifecyclePendingRestore:
		q = q.Where("pending_restore = true")
	}
	if filter.ContactID != "" {
		id := filter.ContactID
		q = q.Where("(registrant_id = ? OR admin_id = ? OR tech_id = ? OR billing_id = ?)", id, id, id, id)
	}
	if filter.Nameserver != "" {
		// A host ROID is one host object, whoever sponsors the domains
		// that use it; a name is every registrar's host of that name.
		if roid, ok := hostRoidNumber(filter.Nameserver); ok {
			q = q.Where("domains.ro_id IN (SELECT dh.domain_ro_id FROM domain_hosts dh WHERE dh.host_ro_id = ?)", roid)
		} else {
			q = q.Where(`domains.ro_id IN (SELECT dh.domain_ro_id FROM domain_hosts dh
				JOIN hosts h ON h.ro_id = dh.host_ro_id WHERE h.name = ?)`, strings.ToLower(strings.TrimSuffix(filter.Nameserver, ".")))
		}
	}
	if filter.NoNameservers {
		q = q.Where("NOT EXISTS (SELECT 1 FROM domain_hosts dh WHERE dh.domain_ro_id = domains.ro_id)")
	}
	switch filter.DNSSEC {
	case entities.DomainDNSSECSigned:
		q = q.Where("EXISTS (SELECT 1 FROM domain_ds_records ds WHERE ds.domain_ro_id = domains.ro_id)")
	case entities.DomainDNSSECUnsigned:
		q = q.Where("NOT EXISTS (SELECT 1 FROM domain_ds_records ds WHERE ds.domain_ro_id = domains.ro_id)")
	}
	if filter.RegistrationPhase != "" {
		q = q.Where("registration_phase_name = ?", filter.RegistrationPhase)
	}
	if !filter.TransferredAfter.IsZero() {
		q = q.Where("transferred_at > ?", filter.TransferredAfter)
	}
	if filter.FamilyEquals != "" {
		q = q.Where("cl_id IN (SELECT m.cl_id FROM registrar_family_members m WHERE m.family = ?)", filter.FamilyEquals)
	}
	if filter.IDN {
		q = q.Where(domainIDNPredicate)
	}
	return q, nil
}

// domainCursorSep separates the sort value from the ROID number in the
// cursor of an order other than by ROID. A domain name holds no "|".
const domainCursorSep = "|"

// domainPage orders q and starts it after cursor. By ROID the cursor is
// the last ROID of the page before, as it always was; in any other order
// it is that row's sort value and ROID number, and the page starts after
// that pair, so rows that share a value are neither repeated nor skipped.
func domainPage(q *gorm.DB, by entities.DomainSort, desc bool, cursor string) (*gorm.DB, error) {
	dir, after := "ASC", ">"
	if desc {
		dir, after = "DESC", "<"
	}
	if by == entities.DomainSortRoID {
		if cursor != "" {
			n, err := getInt64RoidFromDomainRoidString(cursor)
			if err != nil {
				return nil, fmt.Errorf("invalid page cursor: %w", err)
			}
			q = q.Where("ro_id "+after+" ?", n)
		}
		return q.Order("ro_id " + dir), nil
	}

	col := domainSortColumns[by]
	if cursor != "" {
		i := strings.LastIndex(cursor, domainCursorSep)
		if i < 0 {
			return nil, fmt.Errorf("%w: the cursor is not one of this order", entities.ErrInvalidDomainFilter)
		}
		roid, err := strconv.ParseInt(cursor[i+1:], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%w: the cursor is not one of this order", entities.ErrInvalidDomainFilter)
		}
		var value any = cursor[:i]
		if by != entities.DomainSortName {
			at, err := time.Parse(time.RFC3339Nano, cursor[:i])
			if err != nil {
				return nil, fmt.Errorf("%w: the cursor is not one of this order", entities.ErrInvalidDomainFilter)
			}
			value = at
		}
		q = q.Where("("+col+", ro_id) "+after+" (?, ?)", value, roid)
	}
	return q.Order(col + " " + dir).Order("ro_id " + dir), nil
}

// domainCursor is the cursor that starts the page after last.
func domainCursor(last *Domain, by entities.DomainSort, repository entities.RepositoryID) string {
	switch by {
	case entities.DomainSortName:
		return last.Name + domainCursorSep + strconv.FormatInt(last.RoID, 10)
	case entities.DomainSortExpiry:
		return last.ExpiryDate.UTC().Format(time.RFC3339Nano) + domainCursorSep + strconv.FormatInt(last.RoID, 10)
	case entities.DomainSortCreated:
		return last.CreatedAt.UTC().Format(time.RFC3339Nano) + domainCursorSep + strconv.FormatInt(last.RoID, 10)
	default:
		return ToDomain(last, repository).RoID.String()
	}
}

// ListDomains reads one page of the domains a filter matches, in the
// filter's order, with their DS records.
//
// It reads one row more than the page to learn whether a page follows, and
// returns a cursor only then. A filter or cursor the list cannot take is
// entities.ErrInvalidDomainFilter (entities.ErrInvalidRoid for a ROID
// cursor); a search stopped by its timeout is
// entities.ErrDomainSearchTimeout.
func (dr *DomainRepository) ListDomains(ctx context.Context, params queries.ListItemsQuery) ([]*entities.Domain, string, error) {
	filter := queries.ListDomainsFilter{}
	if params.Filter != nil {
		f, ok := params.Filter.(queries.ListDomainsFilter)
		if !ok {
			return nil, "", ErrInvalidFilterType
		}
		filter = f
	}
	by, desc := filter.Sort()

	dbDomains := []*Domain{}
	err := withDomainSearchTimeout(ctx, dr.db, domainListTimeout, func(tx *gorm.DB) error {
		q, err := setDomainFilters(tx.Preload("DSRecords", orderDS), filter, time.Now().UTC())
		if err != nil {
			return err
		}
		if q, err = domainPage(q, by, desc, params.PageCursor); err != nil {
			return err
		}
		return q.Limit(params.PageSize + 1).Find(&dbDomains).Error
	})
	if err != nil {
		return nil, "", err
	}

	hasMore := len(dbDomains) == params.PageSize+1
	if hasMore {
		dbDomains = dbDomains[:params.PageSize]
	}
	domains := make([]*entities.Domain, len(dbDomains))
	for i, d := range dbDomains {
		domains[i] = ToDomain(d, dr.repository)
	}
	cursor := ""
	if hasMore {
		cursor = domainCursor(dbDomains[len(dbDomains)-1], by, dr.repository)
	}
	return domains, cursor, nil
}

// CountMatching counts the domains a filter matches, as far as it is worth
// counting: it stops at entities.DomainCountCap and says so, and with no
// filter it gives the database's estimate of the table instead of reading
// it. A count stopped by its timeout is entities.ErrDomainSearchTimeout.
func (dr *DomainRepository) CountMatching(ctx context.Context, filter queries.ListDomainsFilter) (queries.DomainCount, error) {
	if filter.IsEmpty() && dr.db.Dialector.Name() == "postgres" {
		var estimate int64
		err := dbFrom(ctx, dr.db).Raw("SELECT COALESCE(reltuples::bigint, 0) FROM pg_class WHERE relname = 'domains'").Scan(&estimate).Error
		// A table never analysed has no estimate (0 or -1); a small one is
		// cheap to count exactly.
		if err == nil && estimate > entities.DomainCountCap {
			return queries.DomainCount{Count: estimate, Estimated: true}, nil
		}
	}

	return dr.countMatching(ctx, filter, entities.DomainCountCap)
}

// countMatching counts the domains filter matches and stops reading at
// limit rows plus one, which is how it knows there are more.
func (dr *DomainRepository) countMatching(ctx context.Context, filter queries.ListDomainsFilter, limit int) (queries.DomainCount, error) {
	var count int64
	err := withDomainSearchTimeout(ctx, dr.db, domainCountTimeout, func(tx *gorm.DB) error {
		matching, err := setDomainFilters(tx.Session(&gorm.Session{NewDB: true}).Model(&Domain{}).Select("1"), filter, time.Now().UTC())
		if err != nil {
			return err
		}
		return tx.Table("(?) AS matching", matching.Limit(limit+1)).Count(&count).Error
	})
	if err != nil {
		return queries.DomainCount{}, err
	}
	if count > int64(limit) {
		return queries.DomainCount{Count: int64(limit), Capped: true}, nil
	}
	return queries.DomainCount{Count: count}, nil
}
