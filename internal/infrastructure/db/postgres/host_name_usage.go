package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"github.com/onasunnymorning/domain-os/pkg/domain/queries"
)

// The figures kept per host name (ADR 0034): how many registrars hold a
// host of the name and how many domains use them. Ranking names by either
// figure means counting every link in the registry, which no request may
// do, so the worker counts a range of names at a time and the list reads
// what it wrote.

// HostNameUsage is the stored figures of one host name.
type HostNameUsage struct {
	Name      string    `gorm:"primaryKey"`
	Hosts     int64     `gorm:"not null"`
	Domains   int64     `gorm:"not null"`
	CountedAt time.Time `gorm:"not null"`
}

// TableName returns the table name for the HostNameUsage model.
func (HostNameUsage) TableName() string { return "host_name_usage" }

// HostNameCountRun is the last complete pass of the count. There is one
// row, with ID 1.
type HostNameCountRun struct {
	ID          int       `gorm:"primaryKey;autoIncrement:false"`
	StartedAt   time.Time `gorm:"not null"`
	CompletedAt time.Time `gorm:"not null"`
	Names       int64     `gorm:"not null"`
	Changed     int64     `gorm:"not null"`
	Removed     int64     `gorm:"not null"`
}

// TableName returns the table name for the HostNameCountRun model.
func (HostNameCountRun) TableName() string { return "host_name_count_runs" }

const (
	// hostNameListTimeout bounds one page of the host names list.
	hostNameListTimeout = 15 * time.Second
	// hostNameBatchTimeout bounds the count of one range of names. A range
	// holds a few thousand names and is counted from indexes; only a name
	// on tens of millions of domains comes near it.
	hostNameBatchTimeout = 2 * time.Minute
)

// hostNameUsageIndexes serve the host names list. They are built
// CONCURRENTLY with the other lists' (ensureDomainSearchIndexes).
var hostNameUsageIndexes = []searchIndex{
	// The two orders, each ending on the name so that a page is read from
	// the index and never sorted.
	{"idx_host_name_usage_domains", "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_host_name_usage_domains ON host_name_usage (domains DESC, name)"},
	{"idx_host_name_usage_hosts", "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_host_name_usage_hosts ON host_name_usage (hosts DESC, name)"},
	// q: "contains" from three characters up.
	{"idx_host_name_usage_name_trgm", "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_host_name_usage_name_trgm ON host_name_usage USING gin (name gin_trgm_ops)"},
}

// HostNameUsageRepository reads and counts the figures kept per host name.
type HostNameUsageRepository struct {
	db *gorm.DB
}

// NewHostNameUsageRepository creates a new instance of HostNameUsageRepository.
func NewHostNameUsageRepository(db *gorm.DB) *HostNameUsageRepository {
	return &HostNameUsageRepository{db: db}
}

func toHostNameUsage(u *HostNameUsage) *entities.HostNameUsage {
	return &entities.HostNameUsage{Name: entities.DomainName(u.Name), Hosts: u.Hosts, Domains: u.Domains, CountedAt: u.CountedAt}
}

// hostNameCursor is where a page of the host names list ended: the figure
// the list is ordered by and the name, which together place a row.
func hostNameCursor(figure int64, name string) string {
	return strconv.FormatInt(figure, 10) + " " + name
}

func parseHostNameCursor(cursor string) (int64, string, error) {
	figure, name, ok := strings.Cut(cursor, " ")
	n, err := strconv.ParseInt(figure, 10, 64)
	if !ok || err != nil || name == "" {
		return 0, "", fmt.Errorf("%w: invalid cursor", entities.ErrInvalidHostFilter)
	}
	return n, name, nil
}

// ListHostNames reads one page of the host names a filter matches, from the
// name with the highest figure down, names with the same figure in name
// order. It returns a cursor only when a page follows. A filter or cursor
// the list cannot take is entities.ErrInvalidHostFilter; a search stopped
// by its timeout is entities.ErrHostSearchTimeout.
func (r *HostNameUsageRepository) ListHostNames(ctx context.Context, filter queries.ListHostNamesFilter, pageSize int, cursor string) ([]*entities.HostNameUsage, string, error) {
	if err := filter.Validate(); err != nil {
		return nil, "", err
	}
	// The column is one of two constants, never from the request.
	col := "domains"
	if filter.Sort() == entities.HostNameSortHosts {
		col = "hosts"
	}
	rows := []*HostNameUsage{}
	err := withSearchTimeout(ctx, r.db, hostNameListTimeout, entities.ErrHostSearchTimeout, func(tx *gorm.DB) error {
		q := tx.Model(&HostNameUsage{})
		order := col
		if search := strings.TrimSpace(filter.Search); search != "" {
			q = q.Where(hostNameContains, likeEscaper.Replace(search))
			few, err := fewMatch(tx, "host_name_usage", hostNameContains, likeEscaper.Replace(search))
			if err != nil {
				return err
			}
			order = orderFor(col, few)
		}
		if filter.Shared {
			q = q.Where("hosts > 1")
		}
		switch filter.Usage {
		case entities.HostUsageUsed:
			q = q.Where("domains > 0")
		case entities.HostUsageUnused:
			q = q.Where("domains = 0")
		}
		if cursor != "" {
			figure, name, err := parseHostNameCursor(cursor)
			if err != nil {
				return err
			}
			// The first condition is the one the index is entered by.
			q = q.Where(col+" <= ? AND ("+col+" < ? OR name > ?)", figure, figure, name)
		}
		return q.Order(order + " DESC, name ASC").Limit(pageSize + 1).Find(&rows).Error
	})
	if err != nil {
		return nil, "", err
	}
	hasMore := len(rows) == pageSize+1
	if hasMore {
		rows = rows[:pageSize]
	}
	out := make([]*entities.HostNameUsage, len(rows))
	for i, row := range rows {
		out[i] = toHostNameUsage(row)
	}
	next := ""
	if hasMore {
		last := rows[len(rows)-1]
		figure := last.Domains
		if col == "hosts" {
			figure = last.Hosts
		}
		next = hostNameCursor(figure, last.Name)
	}
	return out, next, nil
}

// GetHostName reads the figures kept for one name. A name with none is
// entities.ErrHostNameNotCounted.
func (r *HostNameUsageRepository) GetHostName(ctx context.Context, name string) (*entities.HostNameUsage, error) {
	var row HostNameUsage
	err := dbFrom(ctx, r.db).Where("name = ?", queries.NormalizeHostName(name)).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, entities.ErrHostNameNotCounted
	}
	if err != nil {
		return nil, err
	}
	return toHostNameUsage(&row), nil
}

// LastHostNameCount reads the last complete pass of the count, or nil when
// none has finished.
func (r *HostNameUsageRepository) LastHostNameCount(ctx context.Context) (*entities.HostNameCount, error) {
	var rows []HostNameCountRun
	if err := dbFrom(ctx, r.db).Where("id = 1").Limit(1).Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	run := rows[0]
	return &entities.HostNameCount{StartedAt: run.StartedAt, CompletedAt: run.CompletedAt, Names: run.Names, Changed: run.Changed, Removed: run.Removed}, nil
}

// RecordHostNameCount keeps count as the last complete pass.
func (r *HostNameUsageRepository) RecordHostNameCount(ctx context.Context, count entities.HostNameCount) error {
	run := HostNameCountRun{ID: 1, StartedAt: count.StartedAt, CompletedAt: count.CompletedAt, Names: count.Names, Changed: count.Changed, Removed: count.Removed}
	return dbFrom(ctx, r.db).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, UpdateAll: true}).Create(&run).Error
}

// CountHostNames counts the next size host names after after, in name
// order: for each, how many hosts carry it and how many domains use them.
// It writes only the names whose figures differ from those kept, and
// removes the kept names of the range that no host carries any more.
//
// One call is one short transaction over one range of names, read from the
// indexes of hosts and domain_hosts, so a pass over the whole registry
// never holds a long transaction or a lock a registrar's command waits on.
// The caller passes the returned Next as the next call's after until Done.
// A range that takes longer than its timeout is
// entities.ErrHostSearchTimeout.
func (r *HostNameUsageRepository) CountHostNames(ctx context.Context, after string, size int, at time.Time) (queries.HostNameBatch, error) {
	batch := queries.HostNameBatch{}
	if r.db.Dialector.Name() != "postgres" {
		return batch, errors.New("host names are counted on Postgres only")
	}
	err := withSearchTimeout(ctx, r.db, hostNameBatchTimeout, entities.ErrHostSearchTimeout, func(tx *gorm.DB) error {
		// Where the range ends: the size-th distinct name after after,
		// read from the unique index on (name, cl_id).
		var edge struct {
			Upto  *string
			Names int64
		}
		if err := tx.Raw(`SELECT max(name) AS upto, count(*) AS names
			FROM (SELECT DISTINCT name FROM hosts WHERE name > ? ORDER BY name LIMIT ?) AS n`, after, size).Scan(&edge).Error; err != nil {
			return err
		}
		batch.Names = edge.Names
		// Fewer names than asked for: this is the end of the table, and the
		// range has no upper edge.
		batch.Done = edge.Names < int64(size) || edge.Upto == nil
		args := map[string]any{"after": after, "upto": "", "at": at}
		if edge.Upto != nil {
			args["upto"] = *edge.Upto
			batch.Next = *edge.Upto
		}
		if edge.Names > 0 {
			res := tx.Exec(`INSERT INTO host_name_usage (name, hosts, domains, counted_at)
				SELECT h.name, count(*),
					COALESCE(sum((SELECT count(*) FROM domain_hosts dh WHERE dh.host_ro_id = h.ro_id)), 0)::bigint, @at
				FROM hosts h WHERE h.name > @after AND h.name <= @upto GROUP BY h.name
				ON CONFLICT (name) DO UPDATE SET hosts = EXCLUDED.hosts, domains = EXCLUDED.domains, counted_at = EXCLUDED.counted_at
				WHERE host_name_usage.hosts <> EXCLUDED.hosts OR host_name_usage.domains <> EXCLUDED.domains`, args)
			if res.Error != nil {
				return res.Error
			}
			batch.Changed = res.RowsAffected
		}
		gone := "DELETE FROM host_name_usage u WHERE u.name > @after"
		if !batch.Done {
			gone += " AND u.name <= @upto"
		}
		res := tx.Exec(gone+" AND NOT EXISTS (SELECT 1 FROM hosts h WHERE h.name = u.name)", args)
		if res.Error != nil {
			return res.Error
		}
		batch.Removed = res.RowsAffected
		return nil
	})
	if err != nil {
		return queries.HostNameBatch{}, err
	}
	return batch, nil
}
