package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// The contacts list (ADR 0033): one filter (queries.ListContactsFilter)
// read by the list and its count, pages by ROID, limits that keep a broad
// search from holding the database, and where one contact is used.

const (
	// contactListTimeout bounds one page of the list; contactCountTimeout
	// the count beside it and the usage of one contact.
	contactListTimeout  = 15 * time.Second
	contactCountTimeout = 5 * time.Second
)

// contactSearchText is the text the list's search reads: the ID, the email
// and both forms of the name and organisation, in lower case. It is written
// the same in the index and in the predicate, or the planner would not
// match them.
const contactSearchText = `lower(coalesce(id, '') || ' ' || coalesce(email, '') || ' ' || coalesce(name_int, '') || ' ' || coalesce(org_int, '') || ' ' || coalesce(name_loc, '') || ' ' || coalesce(org_loc, ''))`

// contactSearchIndexes serve the list's filters. They are built
// CONCURRENTLY, with the domains list's (ensureDomainSearchIndexes): the
// contacts table takes writes while they build.
var contactSearchIndexes = []searchIndex{
	// q: one trigram index answers "contains" over every searched column
	// from three characters up.
	{"idx_contacts_search_trgm", "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_contacts_search_trgm ON contacts USING gin ((" + contactSearchText + ") gin_trgm_ops)"},
	// clid_equals: a registrar's contacts in ROID order, so a page of them
	// is read from the index and never sorted.
	{"idx_contacts_cl_id_ro_id", "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_contacts_cl_id_ro_id ON contacts (cl_id, ro_id)"},
	// created_after / created_before.
	{"idx_contacts_created_at", "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_contacts_created_at ON contacts (created_at)"},
}

// contactStatusColumns is the column each status the list is narrowed by is
// stored in.
var contactStatusColumns = map[entities.ContactStatusType]string{
	entities.ContactStatusOK:                       "ok",
	entities.ContactStatusPendingCreate:            "pending_create",
	entities.ContactStatusPendingUpdate:            "pending_update",
	entities.ContactStatusPendingTransfer:          "pending_transfer",
	entities.ContactStatusPendingDelete:            "pending_delete",
	entities.ContactStatusClientDeleteProhibited:   "client_delete_prohibited",
	entities.ContactStatusClientUpdateProhibited:   "client_update_prohibited",
	entities.ContactStatusClientTransferProhibited: "client_transfer_prohibited",
	entities.ContactStatusServerDeleteProhibited:   "server_delete_prohibited",
	entities.ContactStatusServerUpdateProhibited:   "server_update_prohibited",
	entities.ContactStatusServerTransferProhibited: "server_transfer_prohibited",
}

// What uses a contact: a domain that names it in a role, or a launch
// application not yet final that does (ADR 0024 §3), which is what
// CountContactLinks counts. Each role is asked on its own so that each is
// one probe of that column's index. The statuses are written out, not
// bound: they are constants of the domain, never from a request.
var (
	contactRoleColumns      = []string{"registrant_id", "admin_id", "tech_id", "billing_id"}
	contactOpenApplications = "a.status IN ('" + string(entities.ApplicationStatusPendingValidation) + "', '" + string(entities.ApplicationStatusPendingAllocation) + "')"
	// contactUsedPredicate holds for a contact something uses;
	// contactUnusedPredicate for one nothing does.
	contactUsedPredicate, contactUnusedPredicate = contactUsagePredicates()
)

func contactUsagePredicates() (used, unused string) {
	var exists []string
	for _, col := range contactRoleColumns {
		exists = append(exists, "EXISTS (SELECT 1 FROM domains d WHERE d."+col+" = contacts.id)")
	}
	for _, col := range contactRoleColumns {
		exists = append(exists, "EXISTS (SELECT 1 FROM launch_applications a WHERE a."+col+" = contacts.id AND "+contactOpenApplications+")")
	}
	return "(" + strings.Join(exists, " OR ") + ")", "(NOT " + strings.Join(exists, " AND NOT ") + ")"
}

// setContactFilters narrows q to the contacts filter matches.
func setContactFilters(q *gorm.DB, f queries.ListContactsFilter) (*gorm.DB, error) {
	if err := f.Validate(); err != nil {
		return nil, err
	}
	if f.RoidGreaterThan != "" {
		n, err := getInt64RoidFromContactRoidString(f.RoidGreaterThan)
		if err != nil {
			return nil, err
		}
		q = q.Where("ro_id > ?", n)
	}
	if f.RoidLessThan != "" {
		n, err := getInt64RoidFromContactRoidString(f.RoidLessThan)
		if err != nil {
			return nil, err
		}
		q = q.Where("ro_id < ?", n)
	}
	if f.IDEquals != "" {
		q = q.Where("id = ?", f.IDEquals)
	}
	if f.ClidEquals != "" {
		q = q.Where("cl_id = ?", f.ClidEquals)
	}
	if search := strings.TrimSpace(f.Search); search != "" {
		q = q.Where(contactSearchText+" LIKE ('%' || lower(?) || '%')", likeEscaper.Replace(search))
	}
	if f.CountryEquals != "" {
		cc := strings.ToUpper(f.CountryEquals)
		q = q.Where("(cc_int = ? OR cc_loc = ?)", cc, cc)
	}
	for _, status := range f.Statuses {
		// Validate has checked the name; the column comes from the map,
		// never from the request.
		q = q.Where(contactStatusColumns[entities.ContactStatusType(status)] + " = true")
	}
	switch f.Usage {
	case entities.ContactUsageUsed:
		q = q.Where(contactUsedPredicate)
	case entities.ContactUsageUnused:
		q = q.Where(contactUnusedPredicate)
	}
	if !f.CreatedBefore.IsZero() {
		q = q.Where("created_at < ?", f.CreatedBefore)
	}
	if !f.CreatedAfter.IsZero() {
		q = q.Where("created_at > ?", f.CreatedAfter)
	}
	return q, nil
}

// contactListColumns are the columns a row of the list is made from.
var contactListColumns = []string{"id", "ro_id", "email", "cl_id", "created_at", "updated_at",
	"name_int", "org_int", "cc_int", "name_loc", "org_loc", "cc_loc"}

// ListContacts reads one page of the contacts a filter matches, by ROID in
// the filter's direction, and says of each whether anything uses it.
//
// It reads one row more than the page to learn whether a page follows, and
// returns a cursor (the last ROID) only then. A filter the list cannot take
// is entities.ErrInvalidContactFilter (entities.ErrInvalidRoid for a ROID);
// a search stopped by its timeout is entities.ErrContactSearchTimeout.
func (r *ContactRepository) ListContacts(ctx context.Context, params queries.ListItemsQuery) ([]*entities.ContactListItem, string, error) {
	filter := queries.ListContactsFilter{}
	if params.Filter != nil {
		f, ok := params.Filter.(queries.ListContactsFilter)
		if !ok {
			return nil, "", ErrInvalidFilterType
		}
		filter = f
	}
	dir, after := "ASC", ">"
	if filter.Descending() {
		dir, after = "DESC", "<"
	}

	rows := []*Contact{}
	used := map[string]bool{}
	err := withSearchTimeout(ctx, r.db, contactListTimeout, entities.ErrContactSearchTimeout, func(tx *gorm.DB) error {
		q, err := setContactFilters(tx.Model(&Contact{}).Select(contactListColumns), filter)
		if err != nil {
			return err
		}
		if params.PageCursor != "" {
			n, err := getInt64RoidFromContactRoidString(params.PageCursor)
			if err != nil {
				return fmt.Errorf("invalid cursor: %w", err)
			}
			q = q.Where("ro_id "+after+" ?", n)
		}
		if err := q.Order("ro_id " + dir).Limit(params.PageSize + 1).Find(&rows).Error; err != nil {
			return err
		}
		// Which of the page's contacts are used: a few index probes for
		// each, and only for the rows shown.
		ids := make([]string, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.ID)
		}
		if len(ids) == 0 {
			return nil
		}
		var usedIDs []string
		if err := tx.Session(&gorm.Session{NewDB: true}).Model(&Contact{}).
			Where("id IN ?", ids).Where(contactUsedPredicate).Pluck("id", &usedIDs).Error; err != nil {
			return err
		}
		for _, id := range usedIDs {
			used[id] = true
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
	items := make([]*entities.ContactListItem, len(rows))
	for i, row := range rows {
		items[i] = contactListItem(row, used[row.ID], r.repository)
	}
	cursor := ""
	if hasMore {
		cursor = items[len(items)-1].RoID.String()
	}
	return items, cursor, nil
}

// contactListItem is the row of the list for a stored contact.
func contactListItem(c *Contact, used bool, repository entities.RepositoryID) *entities.ContactListItem {
	// The stored number always makes a ROID, as in FromDBContact.
	roid, _ := entities.NewRoidType(c.RoID, entities.RoidTypeContact, repository)
	item := &entities.ContactListItem{
		ID:        entities.ClIDType(c.ID),
		RoID:      roid,
		Name:      c.NameInt,
		Org:       c.OrgInt,
		CC:        c.CCInt,
		Email:     c.Email,
		ClID:      entities.ClIDType(c.ClID),
		CreatedAt: c.CreatedAt,
		UpdatedAt: c.UpdatedAt,
		Used:      used,
	}
	// A contact with only a localised form is shown by it.
	if c.NameInt == "" && c.CCInt == "" {
		item.Name, item.Org, item.CC = c.NameLoc, c.OrgLoc, c.CCLoc
	}
	return item
}

// CountMatching counts the contacts a filter matches, as far as it is worth
// counting. Up to entities.ContactCountCap it is exact. Past that it is the
// database's estimate for the same filter (Estimated), which costs no read
// of the table, or failing that the cap with Capped. With no filter it is
// the estimate of the table. A count stopped by its timeout is
// entities.ErrContactSearchTimeout.
func (r *ContactRepository) CountMatching(ctx context.Context, filter queries.ListContactsFilter) (queries.ContactCount, error) {
	postgres := r.db.Dialector.Name() == "postgres"
	if filter.IsEmpty() && postgres {
		var estimate int64
		err := dbFrom(ctx, r.db).Raw("SELECT COALESCE(reltuples::bigint, 0) FROM pg_class WHERE relname = 'contacts'").Scan(&estimate).Error
		// A table never analysed has no estimate (0 or -1); a small one is
		// cheap to count exactly.
		if err == nil && estimate > entities.ContactCountCap {
			return queries.ContactCount{Count: estimate, Estimated: true}, nil
		}
	}
	return r.countMatching(ctx, filter, entities.ContactCountCap, postgres)
}

// countMatching counts the contacts filter matches and stops reading at
// limit rows plus one, which is how it knows there are more. Then, with
// estimate, it asks the planner how many it expects.
func (r *ContactRepository) countMatching(ctx context.Context, filter queries.ListContactsFilter, limit int, estimate bool) (queries.ContactCount, error) {
	result := queries.ContactCount{}
	err := withSearchTimeout(ctx, r.db, contactCountTimeout, entities.ErrContactSearchTimeout, func(tx *gorm.DB) error {
		matching := func(db *gorm.DB) (*gorm.DB, error) {
			return setContactFilters(db.Session(&gorm.Session{NewDB: true}).Model(&Contact{}).Select("1"), filter)
		}
		q, err := matching(tx)
		if err != nil {
			return err
		}
		var count int64
		if err := tx.Table("(?) AS matching", q.Limit(limit+1)).Count(&count).Error; err != nil {
			return err
		}
		if count <= int64(limit) {
			result = queries.ContactCount{Count: count}
			return nil
		}
		result = queries.ContactCount{Count: int64(limit), Capped: true}
		if !estimate {
			return nil
		}
		// The estimate is a courtesy: without it the answer is the cap. It
		// runs in a transaction of its own (a savepoint here), so that if
		// it fails it is undone alone and the count still stands. It is
		// only believed when it agrees that there are more than the cap.
		var rows int64
		estimated := tx.Transaction(func(sp *gorm.DB) error {
			q, err := matching(sp)
			if err != nil {
				return err
			}
			rows, err = plannedRows(sp, q)
			return err
		})
		if estimated == nil && rows > int64(limit) {
			result = queries.ContactCount{Count: rows, Estimated: true}
		}
		return nil
	})
	if err != nil {
		return queries.ContactCount{}, err
	}
	return result, nil
}

// plannedRows asks the planner how many rows it expects q to return. It
// plans the query and does not run it, so it costs the same whatever q
// matches; how close it comes depends on the table's statistics and on the
// filters (an equality on an indexed column is estimated well, a text
// search roughly).
func plannedRows(tx *gorm.DB, q *gorm.DB) (int64, error) {
	var plan string
	if err := tx.Raw("EXPLAIN (FORMAT JSON) SELECT * FROM (?) AS matching", q).Row().Scan(&plan); err != nil {
		return 0, err
	}
	var plans []struct {
		Plan struct {
			Rows float64 `json:"Plan Rows"`
		} `json:"Plan"`
	}
	if err := json.Unmarshal([]byte(plan), &plans); err != nil {
		return 0, err
	}
	if len(plans) == 0 {
		return 0, errors.New("the planner gave no plan")
	}
	return int64(plans[0].Plan.Rows), nil
}

// ContactUsage says where the contact is used. It reads at most
// entities.ContactCountCap of the domains that name it, in one pass over
// the four role indexes, so a contact on millions of domains costs no more
// than one on that many. A contact that does not exist is
// entities.ErrContactNotFound.
func (r *ContactRepository) ContactUsage(ctx context.Context, id string) (*entities.ContactUsage, error) {
	usage := &entities.ContactUsage{ContactID: entities.ClIDType(id)}
	err := withSearchTimeout(ctx, r.db, contactCountTimeout, entities.ErrContactSearchTimeout, func(tx *gorm.DB) error {
		var clIDs []string
		if err := tx.Model(&Contact{}).Where("id = ?", id).Limit(1).Pluck("cl_id", &clIDs).Error; err != nil {
			return err
		}
		if len(clIDs) == 0 {
			return entities.ErrContactNotFound
		}
		usage.ClID = entities.ClIDType(clIDs[0])

		var counts struct {
			Domains, Registrant, Admin, Tech, Billing, OtherRegistrar int64
		}
		err := tx.Raw(`SELECT count(*) AS domains,
				count(*) FILTER (WHERE registrant_id = @id) AS registrant,
				count(*) FILTER (WHERE admin_id = @id) AS admin,
				count(*) FILTER (WHERE tech_id = @id) AS tech,
				count(*) FILTER (WHERE billing_id = @id) AS billing,
				count(*) FILTER (WHERE cl_id <> @clid) AS other_registrar
			FROM (SELECT registrant_id, admin_id, tech_id, billing_id, cl_id FROM domains
				WHERE registrant_id = @id OR admin_id = @id OR tech_id = @id OR billing_id = @id
				LIMIT @limit) AS uses`,
			map[string]any{"id": id, "clid": clIDs[0], "limit": entities.ContactCountCap + 1}).Scan(&counts).Error
		if err != nil {
			return err
		}
		usage.Domains, usage.Registrant, usage.Admin, usage.Tech, usage.Billing = counts.Domains, counts.Registrant, counts.Admin, counts.Tech, counts.Billing
		usage.OtherRegistrarDomains = counts.OtherRegistrar
		if usage.Domains > entities.ContactCountCap {
			usage.Domains, usage.Capped = entities.ContactCountCap, true
		}

		return tx.Model(&LaunchApplicationRecord{}).
			Where("status IN ?", []string{string(entities.ApplicationStatusPendingValidation), string(entities.ApplicationStatusPendingAllocation)}).
			Where("registrant_id = ? OR admin_id = ? OR tech_id = ? OR billing_id = ?", id, id, id, id).
			Count(&usage.OpenApplications).Error
	})
	if err != nil {
		return nil, err
	}
	return usage, nil
}
