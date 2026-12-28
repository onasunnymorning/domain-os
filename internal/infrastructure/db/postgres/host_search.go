package postgres

import (
	"context"
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// The hosts list (ADR 0034): one filter (queries.ListHostsFilter) read by
// the list and its count, pages by ROID, limits that keep a broad search
// from holding the database, and where one host is used.

const (
	// hostListTimeout bounds one page of the list; hostCountTimeout the
	// count beside it and the usage of one host.
	hostListTimeout  = 15 * time.Second
	hostCountTimeout = 5 * time.Second
)

// hostSearchIndexes serve the list's filters. They are built CONCURRENTLY,
// with the domains list's (ensureDomainSearchIndexes): the tables take
// writes while they build.
var hostSearchIndexes = []searchIndex{
	// q: a trigram index answers "contains" from three characters up
	// without reading the table. Host names are stored in lower case.
	{"idx_hosts_name_trgm", "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_hosts_name_trgm ON hosts USING gin (name gin_trgm_ops)"},
	// clid_equals: a registrar's hosts in ROID order, so a page of them is
	// read from the index and never sorted.
	{"idx_hosts_cl_id_ro_id", "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_hosts_cl_id_ro_id ON hosts (cl_id, ro_id)"},
	// created_after / created_before.
	{"idx_hosts_created_at", "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_hosts_created_at ON hosts (created_at)"},
	// address: the hosts at one address. The table's key starts with the
	// host, so without this an address is found by reading every row.
	{"idx_host_addresses_address", "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_host_addresses_address ON host_addresses (address)"},
}

// hostNameContains holds for a host, or a host name, whose name contains
// the text. Names are stored in lower case.
const hostNameContains = "name LIKE ('%' || lower(?) || '%')"

// hostStatusColumns is the column each status the list is narrowed by is
// stored in.
var hostStatusColumns = map[string]string{
	entities.HostStatusOK:                     "ok",
	entities.HostStatusPendingCreate:          "pending_create",
	entities.HostStatusPendingUpdate:          "pending_update",
	entities.HostStatusPendingTransfer:        "pending_transfer",
	entities.HostStatusPendingDelete:          "pending_delete",
	entities.HostStatusClientDeleteProhibited: "client_delete_prohibited",
	entities.HostStatusClientUpdateProhibited: "client_update_prohibited",
	entities.HostStatusServerDeleteProhibited: "server_delete_prohibited",
	entities.HostStatusServerUpdateProhibited: "server_update_prohibited",
}

// What uses a host: a domain that has it as a nameserver, or a launch
// application of its registrar, not yet final, that names it (ADR 0024 §3),
// which is what GetHostAssociationCount counts. Each is one probe of an
// index (idx_domain_hosts_host_ro_id; the name index of
// launch_application_hosts). The statuses are written out, not bound: they
// are constants of the domain, never from a request.
var (
	hostOpenApplications = "a.status IN ('" + string(entities.ApplicationStatusPendingValidation) + "', '" + string(entities.ApplicationStatusPendingAllocation) + "')"
	// hostUsedPredicate holds for a host something uses;
	// hostUnusedPredicate for one nothing does.
	hostUsedPredicate   = "(" + hostLinked("hosts") + " OR " + hostApplied("hosts") + ")"
	hostUnusedPredicate = "(NOT " + hostLinked("hosts") + " AND NOT " + hostApplied("hosts") + ")"
)

// hostLinked holds for the host of table (or alias) h that a domain has as
// a nameserver.
func hostLinked(h string) string {
	return "EXISTS (SELECT 1 FROM domain_hosts dh WHERE dh.host_ro_id = " + h + ".ro_id)"
}

// hostApplied holds for the host of table (or alias) h that an open launch
// application of its registrar names.
func hostApplied(h string) string {
	return "EXISTS (SELECT 1 FROM launch_application_hosts lh JOIN launch_applications a ON a.id = lh.application_id" +
		" WHERE lh.name = " + h + ".name AND a.cl_id = " + h + ".cl_id AND " + hostOpenApplications + ")"
}

// setHostFilters narrows q to the hosts filter matches.
func setHostFilters(q *gorm.DB, f queries.ListHostsFilter) (*gorm.DB, error) {
	if err := f.Validate(); err != nil {
		return nil, err
	}
	if f.RoidGreaterThan != "" {
		n, err := getInt64RoidFromHostRoidString(f.RoidGreaterThan)
		if err != nil {
			return nil, err
		}
		q = q.Where("ro_id > ?", n)
	}
	if f.RoidLessThan != "" {
		n, err := getInt64RoidFromHostRoidString(f.RoidLessThan)
		if err != nil {
			return nil, err
		}
		q = q.Where("ro_id < ?", n)
	}
	if f.NameEquals != "" {
		q = q.Where("name = ?", f.HostName())
	}
	if f.ClidEquals != "" {
		q = q.Where("cl_id = ?", f.ClidEquals)
	}
	if search := strings.TrimSpace(f.Search); search != "" {
		q = q.Where(hostNameContains, likeEscaper.Replace(search))
	}
	if f.Address != "" {
		// Validate has parsed it; an address is stored as netip writes it.
		addr, _ := netip.ParseAddr(f.Address)
		q = q.Where("ro_id IN (SELECT ha.host_ro_id FROM host_addresses ha WHERE ha.address = ?)", addr.String())
	}
	for _, status := range f.Statuses {
		// Validate has checked the name; the column comes from the map,
		// never from the request.
		q = q.Where(hostStatusColumns[status] + " = true")
	}
	switch f.Usage {
	case entities.HostUsageUsed:
		q = q.Where(hostUsedPredicate)
	case entities.HostUsageUnused:
		q = q.Where(hostUnusedPredicate)
	}
	if !f.CreatedBefore.IsZero() {
		q = q.Where("created_at < ?", f.CreatedBefore)
	}
	if !f.CreatedAfter.IsZero() {
		q = q.Where("created_at > ?", f.CreatedAfter)
	}
	return q, nil
}

// hostListColumns are the columns a row of the list is made from.
var hostListColumns = []string{"ro_id", "name", "cl_id", "created_at", "updated_at"}

// ListHosts reads one page of the hosts a filter matches, by ROID in the
// filter's direction, with each host's addresses and how much uses it.
//
// It reads one row more than the page to learn whether a page follows, and
// returns a cursor (the last ROID) only then. A filter the list cannot take
// is entities.ErrInvalidHostFilter (entities.ErrInvalidRoid for a ROID); a
// search stopped by its timeout is entities.ErrHostSearchTimeout.
func (r *HostRepository) ListHosts(ctx context.Context, params queries.ListItemsQuery) ([]*entities.HostListItem, string, error) {
	filter := queries.ListHostsFilter{}
	if params.Filter != nil {
		f, ok := params.Filter.(queries.ListHostsFilter)
		if !ok {
			return nil, "", ErrInvalidFilterType
		}
		filter = f
	}
	dir, after := "ASC", ">"
	if filter.Descending() {
		dir, after = "DESC", "<"
	}

	rows := []*Host{}
	type use struct {
		RoID    int64
		Domains int64
		Applied bool
	}
	uses := map[int64]use{}
	addresses := map[int64][]netip.Addr{}
	err := withSearchTimeout(ctx, r.db, hostListTimeout, entities.ErrHostSearchTimeout, func(tx *gorm.DB) error {
		q, err := setHostFilters(tx.Model(&Host{}).Select(hostListColumns), filter)
		if err != nil {
			return err
		}
		if params.PageCursor != "" {
			n, err := getInt64RoidFromHostRoidString(params.PageCursor)
			if err != nil {
				return fmt.Errorf("invalid cursor: %w", err)
			}
			q = q.Where("ro_id "+after+" ?", n)
		}
		order := "ro_id"
		if search := strings.TrimSpace(filter.Search); search != "" {
			few, err := fewMatch(tx, "hosts", hostNameContains, likeEscaper.Replace(search))
			if err != nil {
				return err
			}
			order = orderFor(order, few)
		}
		if err := q.Order(order + " " + dir).Limit(params.PageSize + 1).Find(&rows).Error; err != nil {
			return err
		}
		ids := make([]int64, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.RoID)
		}
		if len(ids) == 0 {
			return nil
		}
		// How much uses each host of the page: its links counted from the
		// index as far as the row's cap, and one probe for an application.
		// Only for the rows shown.
		var found []use
		if err := tx.Raw(`SELECT h.ro_id,
				(SELECT count(*) FROM (SELECT 1 FROM domain_hosts dh WHERE dh.host_ro_id = h.ro_id LIMIT ?) AS links) AS domains,
				`+hostApplied("h")+` AS applied
			FROM hosts h WHERE h.ro_id IN ?`, entities.HostListLinkCap+1, ids).Scan(&found).Error; err != nil {
			return err
		}
		for _, u := range found {
			uses[u.RoID] = u
		}
		var stored []HostAddress
		if err := tx.Session(&gorm.Session{NewDB: true}).Where("host_ro_id IN ?", ids).Find(&stored).Error; err != nil {
			return err
		}
		for i := range stored {
			addresses[stored[i].HostRoID] = append(addresses[stored[i].HostRoID], ToHostAddress(&stored[i]))
		}
		return nil
	})
	if err != nil {
		return nil, "", err
	}

	hasMore := len(rows) == params.PageSize+1
	if hasMore {
		rows = rows[:params.PageSize]
	}
	items := make([]*entities.HostListItem, len(rows))
	for i, row := range rows {
		// The stored number always makes a ROID, as in ToHost.
		roid, _ := entities.NewRoidType(row.RoID, entities.RoidTypeHost, r.repository)
		u := uses[row.RoID]
		addrs := addresses[row.RoID]
		if addrs == nil {
			addrs = []netip.Addr{}
		}
		sort.Slice(addrs, func(a, b int) bool { return addrs[a].Less(addrs[b]) })
		item := &entities.HostListItem{
			RoID:      roid,
			Name:      entities.DomainName(row.Name),
			Addresses: addrs,
			ClID:      entities.ClIDType(row.ClID),
			CreatedAt: row.CreatedAt,
			UpdatedAt: row.UpdatedAt,
			Domains:   u.Domains,
			Used:      u.Domains > 0 || u.Applied,
		}
		if item.Domains > entities.HostListLinkCap {
			item.Domains, item.DomainsCapped = entities.HostListLinkCap, true
		}
		items[i] = item
	}
	cursor := ""
	if hasMore {
		cursor = items[len(items)-1].RoID.String()
	}
	return items, cursor, nil
}

// CountMatching counts the hosts a filter matches, as far as it is worth
// counting. Up to entities.HostCountCap it is exact. Past that it is the
// database's estimate for the same filter (Estimated), which costs no read
// of the table, or failing that the cap with Capped. With no filter it is
// the estimate of the table. A count stopped by its timeout is
// entities.ErrHostSearchTimeout.
func (r *HostRepository) CountMatching(ctx context.Context, filter queries.ListHostsFilter) (queries.HostCount, error) {
	postgres := r.db.Dialector.Name() == "postgres"
	if filter.IsEmpty() && postgres {
		var estimate int64
		err := dbFrom(ctx, r.db).Raw("SELECT COALESCE(reltuples::bigint, 0) FROM pg_class WHERE relname = 'hosts'").Scan(&estimate).Error
		// A table never analysed has no estimate (0 or -1); a small one is
		// cheap to count exactly.
		if err == nil && estimate > entities.HostCountCap {
			return queries.HostCount{Count: estimate, Estimated: true}, nil
		}
	}
	return r.countMatching(ctx, filter, entities.HostCountCap, postgres)
}

// countMatching counts the hosts filter matches, as far as limit.
func (r *HostRepository) countMatching(ctx context.Context, filter queries.ListHostsFilter, limit int, estimate bool) (queries.HostCount, error) {
	result := queries.HostCount{}
	err := withSearchTimeout(ctx, r.db, hostCountTimeout, entities.ErrHostSearchTimeout, func(tx *gorm.DB) error {
		matching := func(db *gorm.DB) (*gorm.DB, error) {
			return setHostFilters(db.Session(&gorm.Session{NewDB: true}).Model(&Host{}).Select("1"), filter)
		}
		count, capped, estimated, err := countUpTo(tx, matching, limit, estimate)
		if err != nil {
			return err
		}
		result = queries.HostCount{Count: count, Capped: capped, Estimated: estimated}
		return nil
	})
	if err != nil {
		return queries.HostCount{}, err
	}
	return result, nil
}

// HostUsage says where the host is used. It reads at most
// entities.HostCountCap of the domains that have it as a nameserver, so a
// host on millions of domains costs no more than one on that many. A host
// that does not exist is entities.ErrHostNotFound.
func (r *HostRepository) HostUsage(ctx context.Context, roid int64) (*entities.HostUsage, error) {
	return r.hostUsage(ctx, roid, entities.HostCountCap)
}

func (r *HostRepository) hostUsage(ctx context.Context, roid int64, limit int) (*entities.HostUsage, error) {
	usage := &entities.HostUsage{}
	err := withSearchTimeout(ctx, r.db, hostCountTimeout, entities.ErrHostSearchTimeout, func(tx *gorm.DB) error {
		var hosts []Host
		if err := tx.Model(&Host{}).Select("ro_id", "name", "cl_id").Where("ro_id = ?", roid).Limit(1).Find(&hosts).Error; err != nil {
			return err
		}
		if len(hosts) == 0 {
			return entities.ErrHostNotFound
		}
		host := hosts[0]
		usage.RoID, _ = entities.NewRoidType(host.RoID, entities.RoidTypeHost, r.repository)
		usage.Name, usage.ClID = entities.DomainName(host.Name), entities.ClIDType(host.ClID)

		var counts struct{ Domains, OtherRegistrar int64 }
		err := tx.Raw(`SELECT count(*) AS domains, count(*) FILTER (WHERE cl_id <> @clid) AS other_registrar
			FROM (SELECT d.cl_id FROM domain_hosts dh JOIN domains d ON d.ro_id = dh.domain_ro_id
				WHERE dh.host_ro_id = @roid LIMIT @limit) AS uses`,
			map[string]any{"roid": roid, "clid": host.ClID, "limit": limit + 1}).Scan(&counts).Error
		if err != nil {
			return err
		}
		usage.Domains, usage.OtherRegistrarDomains = counts.Domains, counts.OtherRegistrar
		if usage.Domains > int64(limit) {
			usage.Domains, usage.Capped = int64(limit), true
		}

		err = tx.Raw(`SELECT count(*) FROM launch_application_hosts lh
			JOIN launch_applications a ON a.id = lh.application_id
			WHERE lh.name = ? AND a.cl_id = ? AND `+hostOpenApplications, host.Name, host.ClID).Scan(&usage.OpenApplications).Error
		if err != nil {
			return err
		}
		// One host object per registrar that made the name.
		return tx.Session(&gorm.Session{NewDB: true}).Model(&Host{}).Where("name = ?", host.Name).Count(&usage.SameName).Error
	})
	if err != nil {
		return nil, err
	}
	return usage, nil
}
