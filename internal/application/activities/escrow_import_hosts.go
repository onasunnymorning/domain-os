package activities

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"go.temporal.io/sdk/activity"

	"github.com/onasunnymorning/domain-os/internal/application/dataqa"
	"github.com/onasunnymorning/domain-os/internal/application/services"
)

// Hosts are per registrar here (ADR 0006): a registrar has its own host
// object for a name, and a domain's nameservers are its sponsor's host
// objects. A deposit from a registry that keeps one host object per name,
// whoever uses it, does not fit as it is, so the staged database is made to
// fit before anything is ingested. Whatever the deposit holds, what is staged
// is what the registry needs and no more (ADR 0006, amendment of 2026-12-24):
//
//   - Every registrar with a domain that uses a name has its own host of
//     that name, copied from the deposit's where it had none.
//   - A host no domain of its own registrar uses is not staged, whatever
//     the deposit says of its status.
//   - A registrar's host under another registrar's domain is staged without
//     addresses. It can be a nameserver only of its own registrar's domains,
//     never of the domain it is under, so it yields no glue, and EPP would
//     not let its registrar create it with addresses.
//
// Before any of that, a host name that is not valid only for an invisible
// character in it is staged without it (repairStagedHostNames), so that the
// registrars' copies carry the repaired name.
//
// A host under the TLD with no superordinate domain in the deposit is treated
// like any other here. The gate refuses it when it has addresses: nothing
// delegates to it, and it would put address records in the zone.

// stagedHostConformanceTable holds what conformStagedHosts did, one row a
// metric. A staged database without it was built before hosts were made to
// fit, and is reused as it is when it is already in storage.
const stagedHostConformanceTable = "staged_host_conformance"

// StagedHostsWithoutAddressesTable names the hosts, by (name, clid), that are
// imported without the addresses staged under their name: a registrar's host
// under another registrar's domain. Addresses are staged by host name alone,
// so the importer reads this to tell such a host from the one of the
// superordinate domain's registrar, which keeps them.
const stagedHostsWithoutAddressesTable = services.StagedHostsWithoutAddressesTable

// The gate's host checks.
const (
	qaRuleHostsPerRegistrar            = "hosts_per_registrar"
	qaRuleHostsUnused                  = "hosts_unused"
	qaRuleHostsCopiesAddresses         = "hosts_copies_with_addresses"
	qaRuleHostsInternalCopies          = "hosts_internal_copies"
	qaRuleHostsNoSuperordinateGlue     = "hosts_no_superordinate_with_addresses"
	qaRuleHostsInternalNoSuperordinate = "hosts_internal_no_superordinate"
	qaRuleHostsGlueMissing             = "hosts_glue_missing"
)

// hostConformance is what conformStagedHosts found and changed.
type hostConformance struct {
	// InDeposit is the number of host objects before anything was changed.
	InDeposit int64
	// Created is the number of hosts created for registrars whose domains
	// use a name they had no host for.
	Created int64
	// Dropped is the number of hosts of the deposit that no domain of their
	// own registrar uses, and that are not staged.
	Dropped int64
	// WithoutAddresses is the number of hosts staged without addresses: a
	// registrar's host under another registrar's domain.
	WithoutAddresses int64
	// After is the number of host objects afterwards.
	After int64
}

// hostStepHeartbeat is how often heartbeatWhile reports while fn runs.
const hostStepHeartbeat = 30 * time.Second

// heartbeatWhile runs fn, recording an activity heartbeat every
// hostStepHeartbeat until it returns. The host statements run over every
// link of the deposit and build indexes, and none of them reports anything
// while it runs.
func heartbeatWhile(ctx context.Context, what string, fn func() error) error {
	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(hostStepHeartbeat)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				activity.RecordHeartbeat(ctx, what)
			}
		}
	}()
	return fn()
}

// sqliteRunner is the one connection or transaction the host statements run
// on. The classification is a TEMP table, which only its own connection sees.
type sqliteRunner interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// indexStagedHosts adds the indexes the host statements and the linker look
// names up by. A staged table is a copy and carries none.
func indexStagedHosts(ctx context.Context, db sqliteRunner) error {
	for _, stmt := range []string{
		`CREATE INDEX IF NOT EXISTS idx_staged_domains_name ON domains(name)`,
		`CREATE INDEX IF NOT EXISTS idx_staged_hosts_name_clid ON hosts(name, clid)`,
		`CREATE INDEX IF NOT EXISTS idx_staged_domain_nameservers_nameserver ON domain_nameservers(nameserver)`,
		// The order the linker reads links in (services.stagedLinkBatchQuery).
		`CREATE INDEX IF NOT EXISTS idx_staged_domain_nameservers_domain_ns ON domain_nameservers(domain_name, nameserver)`,
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("index staged hosts: %w", err)
		}
	}
	return nil
}

// classifyStagedHosts builds the TEMP table _host_class on db's connection:
// one row for every host name under the TLD. parent and sponsor are the
// host's superordinate domain in the deposit and that domain's sponsor;
// both are NULL when the deposit has no such domain. A host name with no row
// is external.
//
// The superordinate domain is the deposit's domain the host is named as or
// below. Were the deposit to hold two such domains, one below the other, the
// longer name is taken.
func classifyStagedHosts(ctx context.Context, db sqliteRunner, tld string) error {
	forms := tldForms(tld)
	if forms == nil {
		return fmt.Errorf("classify staged hosts: tld is required")
	}
	if err := indexStagedHosts(ctx, db); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `DROP TABLE IF EXISTS temp._host_class`); err != nil {
		return fmt.Errorf("classify staged hosts: %w", err)
	}
	if _, err := db.ExecContext(ctx, `CREATE TEMP TABLE _host_class (name TEXT PRIMARY KEY, parent TEXT, sponsor TEXT)`); err != nil {
		return fmt.Errorf("classify staged hosts: %w", err)
	}
	// Every suffix of a host name that starts at a label, the name itself
	// included, looked up among the deposit's domains.
	if _, err := db.ExecContext(ctx, `
		INSERT INTO _host_class (name, parent, sponsor)
		WITH RECURSIVE suffix(host, rest) AS (
			SELECT name, name FROM (SELECT DISTINCT name FROM hosts WHERE name IS NOT NULL AND name <> '')
			UNION ALL
			SELECT host, substr(rest, instr(rest, '.') + 1) FROM suffix WHERE instr(rest, '.') > 0
		),
		matched AS (
			SELECT s.host, d.name AS parent, d.clid AS sponsor,
				ROW_NUMBER() OVER (PARTITION BY s.host ORDER BY length(d.name) DESC) AS nth
			FROM suffix s JOIN domains d ON d.name = s.rest
		)
		SELECT host, parent, sponsor FROM matched WHERE nth = 1`); err != nil {
		return fmt.Errorf("classify staged hosts: find superordinate domains: %w", err)
	}

	const nameExpr = "rtrim(lower(trim(name)), '.')"
	var conds []string
	var args []any
	for _, f := range forms {
		conds = append(conds, nameExpr+" = ? OR "+nameExpr+" LIKE ?")
		args = append(args, f, "%."+f)
	}
	// #nosec G202 -- the concatenated text is a constant column expression and "?" placeholders; the TLD forms are bound as parameters
	if _, err := db.ExecContext(ctx, `
		INSERT INTO _host_class (name, parent, sponsor)
		SELECT DISTINCT name, NULL, NULL FROM hosts
		WHERE name IS NOT NULL AND name <> ''
		  AND name NOT IN (SELECT name FROM _host_class)
		  AND (`+strings.Join(conds, " OR ")+`)`, args...); err != nil {
		return fmt.Errorf("classify staged hosts: find hosts without a superordinate domain: %w", err)
	}
	return nil
}

// findUsedHosts builds the TEMP table _host_used on db's connection: once
// each, the (name, clid) of the host object every link should end at, which
// is the nameserver's name and the sponsor of the domain that uses it. It is
// one pass over the links. Asking link by link whether a registrar uses a
// name would read every link of a popular nameserver once a registrar.
func findUsedHosts(ctx context.Context, db sqliteRunner) error {
	for _, stmt := range []string{
		`DROP TABLE IF EXISTS temp._host_used`,
		`CREATE TEMP TABLE _host_used (name TEXT NOT NULL, clid TEXT NOT NULL, PRIMARY KEY (name, clid)) WITHOUT ROWID`,
		`INSERT OR IGNORE INTO _host_used (name, clid)
			SELECT dn.nameserver, d.clid
			FROM domain_nameservers dn
			JOIN domains d ON d.name = dn.domain_name
			WHERE dn.nameserver IS NOT NULL AND d.clid IS NOT NULL AND d.clid <> ''`,
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("find used hosts: %w", err)
		}
	}
	return nil
}

// conformStagedHosts makes the staged hosts follow the per-registrar host
// model, as the comment at the top of this file has it, in one transaction.
// It changes the hosts table and names the hosts to import without addresses
// (stagedHostsWithoutAddressesTable). Addresses and statuses are staged by
// host name and are left as they are, so a registrar's copy has the statuses
// of the deposit's host. Run again on its own result it changes nothing.
func conformStagedHosts(ctx context.Context, db *sql.DB, tld string) (hostConformance, error) {
	var res hostConformance
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return res, fmt.Errorf("conform staged hosts: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // no-op once committed

	if err := classifyStagedHosts(ctx, tx, tld); err != nil {
		return res, err
	}
	if err := findUsedHosts(ctx, tx); err != nil {
		return res, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM hosts`).Scan(&res.InDeposit); err != nil {
		return res, fmt.Errorf("conform staged hosts: count hosts: %w", err)
	}

	affected := func(what, stmt string) (int64, error) {
		r, err := tx.ExecContext(ctx, stmt)
		if err != nil {
			return 0, fmt.Errorf("conform staged hosts: %s: %w", what, err)
		}
		n, err := r.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("conform staged hosts: %s: %w", what, err)
		}
		return n, nil
	}

	// A name is one object per registrar that uses it, copied from the
	// deposit's. The copy has no ROID of the deposit's: the importer mints
	// one for every host.
	if res.Created, err = affected("create registrars' hosts", `
		INSERT INTO hosts (name, roid, clid, crrr, crdate, uprr, "update")
		SELECT src.name, NULL, t.clid, src.crrr, src.crdate, src.uprr, src."update"
		FROM _host_used t
		JOIN hosts src ON src.rowid = (SELECT MIN(h.rowid) FROM hosts h WHERE h.name = t.name)
		WHERE NOT EXISTS (SELECT 1 FROM hosts h WHERE h.name = t.name AND h.clid = t.clid)`); err != nil {
		return res, err
	}
	// A host no domain of its own registrar uses is not staged. This runs
	// after the copies are made: the deposit's host of a name is what they
	// are copied from, and is often used by no domain of its own registrar.
	// A deposit can hold two objects of one name for one registrar (two of
	// its registrars mapped to one here); those are left, and the importer
	// keeps one.
	if res.Dropped, err = affected("drop unused hosts", `
		DELETE FROM hosts
		WHERE NOT EXISTS (SELECT 1 FROM _host_used u WHERE u.name = hosts.name AND u.clid = hosts.clid)`); err != nil {
		return res, err
	}
	// A registrar's host under another registrar's domain keeps no
	// addresses. Written anew every time, so that a second run leaves the
	// same rows.
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS ` + stagedHostsWithoutAddressesTable + ` (name TEXT NOT NULL, clid TEXT NOT NULL, PRIMARY KEY (name, clid))`,
		`DELETE FROM ` + stagedHostsWithoutAddressesTable,
	} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return res, fmt.Errorf("conform staged hosts: %w", err)
		}
	}
	if res.WithoutAddresses, err = affected("mark hosts staged without addresses", `
		INSERT OR IGNORE INTO `+stagedHostsWithoutAddressesTable+` (name, clid)
		SELECT h.name, h.clid
		FROM hosts h JOIN _host_class c ON c.name = h.name
		WHERE c.parent IS NOT NULL AND h.clid IS NOT c.sponsor AND h.clid IS NOT NULL`); err != nil {
		return res, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM hosts`).Scan(&res.After); err != nil {
		return res, fmt.Errorf("conform staged hosts: count hosts: %w", err)
	}
	for _, table := range []string{"_host_class", "_host_used"} {
		if _, err := tx.ExecContext(ctx, `DROP TABLE IF EXISTS temp.`+table); err != nil {
			return res, fmt.Errorf("conform staged hosts: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return res, fmt.Errorf("conform staged hosts: %w", err)
	}
	return res, nil
}

// recordHostConformance writes res to stagedHostConformanceTable, for the
// gate to report.
func recordHostConformance(ctx context.Context, db *sql.DB, res hostConformance) error {
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS `+stagedHostConformanceTable+` (metric TEXT PRIMARY KEY, value INTEGER NOT NULL)`); err != nil {
		return fmt.Errorf("record host conformance: %w", err)
	}
	for metric, value := range map[string]int64{
		"hosts_in_deposit":        res.InDeposit,
		"hosts_created":           res.Created,
		"hosts_dropped_unused":    res.Dropped,
		"hosts_without_addresses": res.WithoutAddresses,
	} {
		if _, err := db.ExecContext(ctx, `INSERT OR REPLACE INTO `+stagedHostConformanceTable+` (metric, value) VALUES (?, ?)`, metric, value); err != nil {
			return fmt.Errorf("record host conformance: %w", err)
		}
	}
	return nil
}

// checkStagedHosts reports whether the staged hosts follow the per-registrar
// host model and adds the counts to summary. It classifies the hosts again
// from the staged data and counts what it finds, so a staged database built
// before hosts were made to fit, which is reused as it is when it is already
// in storage, fails here instead of being imported as the deposit has it.
//
// Four checks close the gate: a link to a host that is not the domain's
// sponsor's; a staged host no domain of its own registrar uses; a
// registrar's host under another registrar's domain that would be imported
// with addresses; and a host under the TLD, under no domain of the deposit,
// that has addresses. Other registrars' hosts under a domain are what the
// model expects and are only counted. Hosts under the TLD with no
// superordinate domain and no addresses are a warning.
func checkStagedHosts(ctx context.Context, db *sql.DB, tld string, summary map[string]int64) ([]QACheck, error) {
	perRegistrar := QACheck{
		Rule:        qaRuleHostsPerRegistrar,
		Description: "Every domain's nameserver is a host of the domain's own registrar",
		Severity:    dataqa.SeverityError,
	}
	unused := QACheck{
		Rule:        qaRuleHostsUnused,
		Description: "Every staged host is a nameserver of a domain of its own registrar",
		Severity:    dataqa.SeverityError,
	}
	copyAddresses := QACheck{
		Rule:        qaRuleHostsCopiesAddresses,
		Description: "A registrar's host under another registrar's domain is imported without addresses",
		Severity:    dataqa.SeverityError,
	}
	copies := QACheck{
		Rule:        qaRuleHostsInternalCopies,
		Description: "Other registrars' hosts under a domain of the deposit, which cannot yield glue",
		Severity:    dataqa.SeverityInfo,
		Passed:      true,
	}
	orphanGlue := QACheck{
		Rule:        qaRuleHostsNoSuperordinateGlue,
		Description: "No host under the TLD has addresses without a domain of the deposit above it",
		Severity:    dataqa.SeverityError,
	}
	orphans := QACheck{
		Rule:        qaRuleHostsInternalNoSuperordinate,
		Description: "Every host under the TLD is under a domain of the deposit",
		Severity:    dataqa.SeverityWarning,
	}
	glueMissing := QACheck{
		Rule:        qaRuleHostsGlueMissing,
		Description: "A domain's nameserver directly under it has addresses",
		Severity:    dataqa.SeverityWarning,
	}
	checks := func() []QACheck {
		return []QACheck{perRegistrar, unused, copies, copyAddresses, orphanGlue, orphans, glueMissing}
	}

	if tldForms(tld) == nil {
		for _, c := range []*QACheck{&perRegistrar, &unused, &copyAddresses, &orphanGlue, &orphans, &glueMissing} {
			c.AffectedCount = -1
			c.Message = "No TLD given — unable to verify"
		}
		copies.Message = "No TLD given — not counted"
		return checks(), nil
	}

	// The classification is a TEMP table: everything below runs on the one
	// connection that has it.
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("check staged hosts: %w", err)
	}
	defer conn.Close()
	if err := classifyStagedHosts(ctx, conn, tld); err != nil {
		return nil, err
	}
	if err := findUsedHosts(ctx, conn); err != nil {
		return nil, err
	}
	defer func() { // best-effort cleanup of scratch objects
		_, _ = conn.ExecContext(ctx, `DROP TABLE IF EXISTS temp._host_class`)
		_, _ = conn.ExecContext(ctx, `DROP TABLE IF EXISTS temp._host_used`)
	}()

	count := func(what, query string) (int64, error) {
		var n int64
		if err := conn.QueryRowContext(ctx, query).Scan(&n); err != nil {
			return 0, fmt.Errorf("check staged hosts: %s: %w", what, err)
		}
		return n, nil
	}
	sample := func(what, query string, cols ...string) ([]map[string]string, error) {
		rows, err := conn.QueryContext(ctx, query)
		if err != nil {
			return nil, fmt.Errorf("check staged hosts: sample %s: %w", what, err)
		}
		defer rows.Close()
		var out []map[string]string
		for rows.Next() {
			vals := make([]sql.NullString, len(cols))
			dest := make([]any, len(cols))
			for i := range vals {
				dest[i] = &vals[i]
			}
			if err := rows.Scan(dest...); err != nil {
				return nil, fmt.Errorf("check staged hosts: sample %s: %w", what, err)
			}
			item := map[string]string{}
			for i, col := range cols {
				item[col] = vals[i].String
			}
			out = append(out, item)
		}
		return out, rows.Err()
	}
	// Asked on conn, not db: with a pool of one connection, db would wait
	// for the connection held here.
	hasTable := func(table string) (bool, error) {
		var n int64
		if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&n); err != nil {
			return false, fmt.Errorf("check staged hosts: %w", err)
		}
		return n > 0, nil
	}

	conformed, err := hasTable(stagedHostConformanceTable)
	if err != nil {
		return nil, err
	}
	const rebuild = ". The staging database was built before hosts were made per registrar: delete it and build it again"
	hint := ""
	if !conformed {
		hint = rebuild
	}

	hostsAfter, err := count("count hosts", `SELECT COUNT(*) FROM hosts`)
	if err != nil {
		return nil, err
	}
	summary["hosts_after_fanout"] = hostsAfter
	hostsInDeposit := hostsAfter
	if conformed {
		rows, err := conn.QueryContext(ctx, `SELECT metric, value FROM `+stagedHostConformanceTable)
		if err != nil {
			return nil, fmt.Errorf("check staged hosts: read what was changed: %w", err)
		}
		for rows.Next() {
			var metric string
			var value int64
			if err := rows.Scan(&metric, &value); err != nil {
				rows.Close()
				return nil, fmt.Errorf("check staged hosts: read what was changed: %w", err)
			}
			summary[metric] = value
		}
		if err := rows.Close(); err != nil {
			return nil, fmt.Errorf("check staged hosts: read what was changed: %w", err)
		}
		hostsInDeposit = summary["hosts_in_deposit"]
	} else {
		summary["hosts_in_deposit"] = hostsInDeposit
	}

	// Links to a name that has a host object under some registrar and none
	// under the domain's own. A nameserver no host object has at all is not
	// counted here: the linker has nothing to link it to, and
	// referential_hosts reports it.
	const crossSponsor = `
		FROM domain_nameservers dn
		JOIN domains d ON d.name = dn.domain_name
		WHERE EXISTS (SELECT 1 FROM hosts h WHERE h.name = dn.nameserver)
		  AND NOT EXISTS (SELECT 1 FROM hosts h WHERE h.name = dn.nameserver AND h.clid = d.clid)`
	n, err := count("count cross-sponsor links", `SELECT COUNT(*)`+crossSponsor)
	if err != nil {
		return nil, err
	}
	summary["host_links_cross_sponsor"] = n
	perRegistrar.AffectedCount = int(n)
	perRegistrar.Passed = n == 0
	if perRegistrar.Passed {
		perRegistrar.Message = fmt.Sprintf("%d host(s) in the deposit, %d staged: %d created for registrars that use a name and had no host of it, %d left out because no domain of their registrar uses them. No domain links to another registrar's host",
			hostsInDeposit, hostsAfter, summary["hosts_created"], summary["hosts_dropped_unused"])
	} else {
		perRegistrar.Message = fmt.Sprintf("%d link(s) join a domain to a host of another registrar (%d host(s) staged)%s", n, hostsAfter, hint)
		if perRegistrar.SampledItems, err = sample("cross-sponsor links", `SELECT dn.domain_name, dn.nameserver, d.clid`+crossSponsor+` LIMIT 50`, "domain", "host", "domainClID"); err != nil {
			return nil, err
		}
	}

	// Staged hosts that no domain of their own registrar uses.
	const notUsed = `
		FROM hosts h
		WHERE NOT EXISTS (SELECT 1 FROM _host_used u WHERE u.name = h.name AND u.clid = h.clid)`
	if n, err = count("count unused hosts", `SELECT COUNT(*)`+notUsed); err != nil {
		return nil, err
	}
	summary["hosts_unused"] = n
	unused.AffectedCount = int(n)
	unused.Passed = n == 0
	if unused.Passed {
		unused.Message = fmt.Sprintf("All %d staged host(s) are a nameserver of a domain of their own registrar", hostsAfter)
	} else {
		unused.Message = fmt.Sprintf("%d of %d staged host(s) are used by no domain of their own registrar%s", n, hostsAfter, hint)
		if unused.SampledItems, err = sample("unused hosts", `SELECT h.name, h.clid`+notUsed+` LIMIT 50`, "host", "clID"); err != nil {
			return nil, err
		}
	}

	internalTotal, err := count("count internal hosts", `SELECT COUNT(*) FROM _host_class WHERE parent IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	summary["hosts_internal"] = internalTotal
	if n, err = count("count other registrars' internal hosts", `
		SELECT COUNT(*)
		FROM hosts h JOIN _host_class c ON c.name = h.name
		WHERE c.parent IS NOT NULL AND h.clid IS NOT c.sponsor`); err != nil {
		return nil, err
	}
	summary["hosts_internal_copies"] = n
	copies.AffectedCount = int(n)
	copies.Message = fmt.Sprintf("%d host(s) are a registrar's own host under another registrar's domain. Such a host is a nameserver only of its own registrar's domains, never of the domain it is under, so it yields no glue and is imported without addresses (ADR 0006)", n)
	if n > 0 {
		if copies.SampledItems, err = sample("other registrars' internal hosts", `
			SELECT h.name, h.clid, c.parent, c.sponsor
			FROM hosts h JOIN _host_class c ON c.name = h.name
			WHERE c.parent IS NOT NULL AND h.clid IS NOT c.sponsor
			ORDER BY h.name, h.clid LIMIT 50`, "host", "clID", "superordinateDomain", "superordinateDomainClID"); err != nil {
			return nil, err
		}
	}

	addressed, err := hasTable("host_addresses")
	if err != nil {
		return nil, err
	}
	withAddresses := `0 = 1`
	if addressed {
		withAddresses = `EXISTS (SELECT 1 FROM host_addresses a WHERE a.host_name = c.name)`
	}

	// A registrar's host under another registrar's domain that the importer
	// would give the addresses staged under its name: one the staging step
	// has not marked.
	marked, err := hasTable(stagedHostsWithoutAddressesTable)
	if err != nil {
		return nil, err
	}
	notMarked := `1 = 1`
	if marked {
		notMarked = `NOT EXISTS (SELECT 1 FROM ` + stagedHostsWithoutAddressesTable + ` x WHERE x.name = h.name AND x.clid = h.clid)`
	}
	copiesWithAddresses := `
		FROM hosts h JOIN _host_class c ON c.name = h.name
		WHERE c.parent IS NOT NULL AND h.clid IS NOT c.sponsor
		  AND ` + withAddresses + ` AND ` + notMarked
	if n, err = count("count other registrars' internal hosts with addresses", `SELECT COUNT(*)`+copiesWithAddresses); err != nil {
		return nil, err
	}
	summary["hosts_copies_with_addresses"] = n
	copyAddresses.AffectedCount = int(n)
	copyAddresses.Passed = n == 0
	if copyAddresses.Passed {
		copyAddresses.Message = "No registrar's host under another registrar's domain is imported with addresses"
	} else {
		copyAddresses.Message = fmt.Sprintf("%d host(s) under another registrar's domain would be imported with addresses%s", n, hint)
		if copyAddresses.SampledItems, err = sample("other registrars' internal hosts with addresses", `SELECT h.name, h.clid, c.parent`+copiesWithAddresses+` LIMIT 50`, "host", "clID", "superordinateDomain"); err != nil {
			return nil, err
		}
	}

	// Hosts under the TLD and under no domain of the deposit. With addresses
	// they are refused: nothing delegates to them, and their addresses
	// would be records in the zone that no domain accounts for.
	orphanedGlue := ` FROM _host_class c WHERE c.parent IS NULL AND ` + withAddresses
	orphaned := ` FROM _host_class c WHERE c.parent IS NULL AND NOT ` + withAddresses
	if n, err = count("count hosts with addresses and no superordinate domain", `SELECT COUNT(*)`+orphanedGlue); err != nil {
		return nil, err
	}
	summary["hosts_no_superordinate_with_addresses"] = n
	orphanGlue.AffectedCount = int(n)
	orphanGlue.Passed = n == 0
	if orphanGlue.Passed {
		orphanGlue.Message = "No host under the TLD has addresses without a domain of the deposit above it"
	} else {
		orphanGlue.Message = fmt.Sprintf("%d host name(s) under the TLD have addresses and are under no domain of the deposit. They are not imported: the registry would hold address records for a name nothing delegates to. Remove the hosts or their addresses from the deposit, or add the domain", n)
		if orphanGlue.SampledItems, err = sample("hosts with addresses and no superordinate domain", `SELECT c.name`+orphanedGlue+` ORDER BY c.name LIMIT 50`, "host"); err != nil {
			return nil, err
		}
	}
	if n, err = count("count hosts with no superordinate domain", `SELECT COUNT(*)`+orphaned); err != nil {
		return nil, err
	}
	summary["hosts_internal_no_superordinate"] = n
	orphans.AffectedCount = int(n)
	orphans.Passed = n == 0
	if orphans.Passed {
		orphans.Message = "Every host under the TLD without addresses is under a domain of the deposit"
	} else {
		orphans.Message = fmt.Sprintf("%d host name(s) without addresses are under the TLD and under no domain of the deposit. They are imported as they are: no registrar could create them over EPP", n)
		if orphans.SampledItems, err = sample("hosts with no superordinate domain", `SELECT c.name`+orphaned+` ORDER BY c.name LIMIT 50`, "host"); err != nil {
			return nil, err
		}
	}

	// A domain delegated to a host directly under itself needs that host's
	// addresses in the zone. Without them the delegation cannot be followed,
	// in the deposit's zone as in this one.
	noGlue := `
		FROM domain_nameservers dn
		WHERE substr(dn.nameserver, instr(dn.nameserver, '.') + 1) = dn.domain_name
		  AND NOT ` + strings.ReplaceAll(withAddresses, "c.name", "dn.nameserver")
	if n, err = count("count nameservers under their domain without addresses", `SELECT COUNT(*)`+noGlue); err != nil {
		return nil, err
	}
	summary["hosts_glue_missing"] = n
	glueMissing.AffectedCount = int(n)
	glueMissing.Passed = n == 0
	if glueMissing.Passed {
		glueMissing.Message = "Every nameserver directly under the domain that uses it has addresses"
	} else {
		glueMissing.Message = fmt.Sprintf("%d domain(s) use a nameserver directly under themselves that has no addresses. They are imported as they are and get no glue", n)
		if glueMissing.SampledItems, err = sample("nameservers under their domain without addresses", `SELECT dn.domain_name, dn.nameserver`+noGlue+` ORDER BY dn.domain_name LIMIT 50`, "domain", "host"); err != nil {
			return nil, err
		}
	}
	return checks(), nil
}
