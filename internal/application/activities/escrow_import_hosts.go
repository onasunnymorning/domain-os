package activities

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"go.temporal.io/sdk/activity"

	"github.com/onasunnymorning/domain-os/internal/application/dataqa"
)

// Hosts are per registrar here (ADR 0006): a registrar has its own host
// object for a name, and a domain's nameservers are its sponsor's host
// objects. A deposit from a registry that keeps one host object per name,
// whoever uses it, does not fit as it is, so the staged database is made to
// fit before anything is ingested. By where a host's name lies:
//
//   - External (not under the TLD being imported): every registrar with a
//     domain that uses the name gets its own host of that name, copied from
//     the deposit's. The deposit's own host stays with its sponsor, used or
//     not.
//   - Internal (the name is a domain of the deposit, or below one): one host
//     object, sponsored by that domain's sponsor, whichever registrar the
//     deposit names. Other registrars' domains that use it link to that one
//     object: only the superordinate domain's sponsor may hold a host under
//     it, and a copy would publish a second set of glue (ADR 0006, amendment
//     of 2026-10-22).
//   - Under the TLD with no superordinate domain in the deposit: left as the
//     deposit has it. ADR 0006 has no rule for it; the gate counts it.
//
// A host no domain uses keeps the deposit's sponsor, unless it is internal.

// stagedHostConformanceTable holds what conformStagedHosts did, one row a
// metric. A staged database without it was built before hosts were made to
// fit, and is reused as it is when it is already in storage.
const stagedHostConformanceTable = "staged_host_conformance"

// The gate's host checks.
const (
	qaRuleHostsExternalPerRegistrar    = "hosts_external_per_registrar"
	qaRuleHostsInternalSponsor         = "hosts_internal_sponsor"
	qaRuleHostsInternalSharedLinks     = "hosts_internal_shared_links"
	qaRuleHostsInternalNoSuperordinate = "hosts_internal_no_superordinate"
)

// hostConformance is what conformStagedHosts found and changed.
type hostConformance struct {
	// InDeposit is the number of host objects before anything was changed.
	InDeposit int64
	// Collapsed is the number of extra objects of an internal name removed,
	// so that one is left.
	Collapsed int64
	// Responsored is the number of internal hosts moved to their
	// superordinate domain's sponsor.
	Responsored int64
	// Created is the number of external hosts created for registrars whose
	// domains use a name they had no host for.
	Created int64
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

// externalLinkTargets selects, once each, the (name, clid) of the host object
// every link to an external host should end at: the name, and the sponsor of
// the domain that uses it. It needs _host_class.
const externalLinkTargets = `
	SELECT DISTINCT dn.nameserver AS name, d.clid AS clid
	FROM domain_nameservers dn
	JOIN domains d ON d.name = dn.domain_name
	WHERE d.clid IS NOT NULL AND d.clid <> ''
	  AND NOT EXISTS (SELECT 1 FROM _host_class c WHERE c.name = dn.nameserver)`

// conformStagedHosts makes the staged hosts follow the per-registrar host
// model, as the comment at the top of this file has it, in one transaction.
// It changes the hosts table only: addresses and statuses are staged by host
// name, so a registrar's copy has the addresses and statuses of the
// deposit's host. Run again on its own result it changes nothing.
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

	// An internal name is one object. The base database has more than one
	// when a host-only registrar's hosts were handed to each registrar that
	// uses them (autoFixHostOnlyRegistrars).
	if res.Collapsed, err = affected("collapse internal hosts", `
		DELETE FROM hosts
		WHERE name IN (SELECT name FROM _host_class WHERE parent IS NOT NULL)
		  AND rowid NOT IN (SELECT MIN(rowid) FROM hosts GROUP BY name)`); err != nil {
		return res, err
	}
	// It belongs to its superordinate domain's sponsor. A domain with no
	// sponsor is the gate's to refuse; its hosts are left alone.
	if res.Responsored, err = affected("re-sponsor internal hosts", `
		UPDATE hosts
		SET clid = (SELECT c.sponsor FROM _host_class c WHERE c.name = hosts.name)
		WHERE EXISTS (
			SELECT 1 FROM _host_class c
			WHERE c.name = hosts.name AND c.parent IS NOT NULL
			  AND c.sponsor IS NOT NULL AND c.sponsor <> ''
			  AND c.sponsor IS NOT hosts.clid)`); err != nil {
		return res, err
	}
	// An external name is one object per registrar that uses it, copied from
	// the deposit's. The copy has no ROID of the deposit's: the importer
	// mints one for every host.
	if res.Created, err = affected("create registrars' external hosts", `
		INSERT INTO hosts (name, roid, clid, crrr, crdate, uprr, "update")
		SELECT src.name, NULL, t.clid, src.crrr, src.crdate, src.uprr, src."update"
		FROM (`+externalLinkTargets+`) t
		JOIN hosts src ON src.rowid = (SELECT MIN(h.rowid) FROM hosts h WHERE h.name = t.name)
		WHERE NOT EXISTS (SELECT 1 FROM hosts h WHERE h.name = t.name AND h.clid = t.clid)`); err != nil {
		return res, err
	}
	// The registry's own rule, held here too: a registrar has one host of a
	// name.
	if _, err := tx.ExecContext(ctx, `CREATE UNIQUE INDEX IF NOT EXISTS idx_staged_hosts_unique_name_clid ON hosts(name, clid)`); err != nil {
		return res, fmt.Errorf("conform staged hosts: a registrar has two hosts of one name: %w", err)
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM hosts`).Scan(&res.After); err != nil {
		return res, fmt.Errorf("conform staged hosts: count hosts: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DROP TABLE IF EXISTS temp._host_class`); err != nil {
		return res, fmt.Errorf("conform staged hosts: %w", err)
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
		"hosts_in_deposit":  res.InDeposit,
		"hosts_collapsed":   res.Collapsed,
		"hosts_responsored": res.Responsored,
		"hosts_created":     res.Created,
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
// Two checks close the gate: a link to an external host that is not the
// domain's sponsor's, and an internal host that is not the one object of its
// superordinate domain's sponsor. Links from other registrars' domains to an
// internal host are what the model expects and are only counted. Hosts under
// the TLD with no superordinate domain in the deposit are a warning: ADR 0006
// has no rule for them and they are imported as the deposit has them.
func checkStagedHosts(ctx context.Context, db *sql.DB, tld string, summary map[string]int64) ([]QACheck, error) {
	external := QACheck{
		Rule:        qaRuleHostsExternalPerRegistrar,
		Description: "Every domain's external nameserver is a host of the domain's own registrar",
		Severity:    dataqa.SeverityError,
	}
	internal := QACheck{
		Rule:        qaRuleHostsInternalSponsor,
		Description: "A host under a domain of the deposit is one object, sponsored by that domain's registrar",
		Severity:    dataqa.SeverityError,
	}
	shared := QACheck{
		Rule:        qaRuleHostsInternalSharedLinks,
		Description: "Domains that use a host under another registrar's domain link to that registrar's host",
		Severity:    dataqa.SeverityInfo,
		Passed:      true,
	}
	orphans := QACheck{
		Rule:        qaRuleHostsInternalNoSuperordinate,
		Description: "Every host under the TLD is under a domain of the deposit",
		Severity:    dataqa.SeverityWarning,
	}
	checks := func() []QACheck { return []QACheck{external, internal, shared, orphans} }

	if tldForms(tld) == nil {
		for _, c := range []*QACheck{&external, &internal, &orphans} {
			c.AffectedCount = -1
			c.Message = "No TLD given — unable to verify"
		}
		shared.Message = "No TLD given — not counted"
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
	defer func() { _, _ = conn.ExecContext(ctx, `DROP TABLE IF EXISTS temp._host_class`) }() // best-effort cleanup of a scratch object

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
	var tables int64
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, stagedHostConformanceTable).Scan(&tables); err != nil {
		return nil, fmt.Errorf("check staged hosts: %w", err)
	}
	conformed := tables > 0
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

	// Links to an external host object that exists under some registrar and
	// not under the domain's own. A nameserver no host object has at all is
	// not counted here: the linker has nothing to link it to.
	const crossExternal = `
		FROM domain_nameservers dn
		JOIN domains d ON d.name = dn.domain_name
		WHERE NOT EXISTS (SELECT 1 FROM _host_class c WHERE c.name = dn.nameserver)
		  AND EXISTS (SELECT 1 FROM hosts h WHERE h.name = dn.nameserver)
		  AND NOT EXISTS (SELECT 1 FROM hosts h WHERE h.name = dn.nameserver AND h.clid = d.clid)`
	n, err := count("count cross-sponsor links to external hosts", `SELECT COUNT(*)`+crossExternal)
	if err != nil {
		return nil, err
	}
	summary["host_links_cross_sponsor_external"] = n
	external.AffectedCount = int(n)
	external.Passed = n == 0
	if external.Passed {
		external.Message = fmt.Sprintf("%d host(s) in the deposit, %d after each registrar was given its own (%d created, %d moved to their superordinate domain's registrar). No domain links to another registrar's external host",
			hostsInDeposit, hostsAfter, summary["hosts_created"], summary["hosts_responsored"])
	} else {
		external.Message = fmt.Sprintf("%d link(s) join a domain to an external host of another registrar (%d host(s) staged)%s", n, hostsAfter, hint)
		if external.SampledItems, err = sample("cross-sponsor links", `SELECT dn.domain_name, dn.nameserver, d.clid`+crossExternal+` LIMIT 50`, "domain", "host", "domainClID"); err != nil {
			return nil, err
		}
	}

	// Internal names whose host is not exactly one object of the
	// superordinate domain's sponsor.
	const badInternal = `
		FROM _host_class c
		WHERE c.parent IS NOT NULL
		  AND ((SELECT COUNT(*) FROM hosts h WHERE h.name = c.name) <> 1
		    OR EXISTS (SELECT 1 FROM hosts h WHERE h.name = c.name AND h.clid IS NOT c.sponsor))`
	internalTotal, err := count("count internal hosts", `SELECT COUNT(*) FROM _host_class WHERE parent IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	summary["hosts_internal"] = internalTotal
	if n, err = count("count internal hosts of the wrong sponsor", `SELECT COUNT(*)`+badInternal); err != nil {
		return nil, err
	}
	summary["hosts_internal_wrong_sponsor"] = n
	internal.AffectedCount = int(n)
	internal.Passed = n == 0
	if internal.Passed {
		internal.Message = fmt.Sprintf("All %d host(s) under a domain of the deposit are one object each, sponsored by that domain's registrar", internalTotal)
	} else {
		internal.Message = fmt.Sprintf("%d of %d host name(s) under a domain of the deposit are not one object sponsored by that domain's registrar%s", n, internalTotal, hint)
		if internal.SampledItems, err = sample("internal hosts of the wrong sponsor", `SELECT c.name, c.parent, c.sponsor`+badInternal+` LIMIT 50`, "host", "superordinateDomain", "domainClID"); err != nil {
			return nil, err
		}
	}

	if n, err = count("count links to another registrar's internal host", `
		SELECT COUNT(*)
		FROM domain_nameservers dn
		JOIN domains d ON d.name = dn.domain_name
		JOIN _host_class c ON c.name = dn.nameserver
		WHERE c.parent IS NOT NULL AND d.clid IS NOT c.sponsor`); err != nil {
		return nil, err
	}
	summary["host_links_cross_sponsor_internal"] = n
	shared.AffectedCount = int(n)
	shared.Message = fmt.Sprintf("%d link(s) join a domain to a host under another registrar's domain. They are kept: only that domain's registrar may hold a host under it (ADR 0006)", n)

	const orphaned = ` FROM _host_class c WHERE c.parent IS NULL`
	if n, err = count("count hosts with no superordinate domain", `SELECT COUNT(*)`+orphaned); err != nil {
		return nil, err
	}
	summary["hosts_internal_no_superordinate"] = n
	orphans.AffectedCount = int(n)
	orphans.Passed = n == 0
	if orphans.Passed {
		orphans.Message = "Every host under the TLD is under a domain of the deposit"
	} else {
		orphans.Message = fmt.Sprintf("%d host name(s) are under the TLD and under no domain of the deposit. They are imported with the deposit's sponsor, one object each: no registrar could create them over EPP, and ADR 0006 does not say whose they are", n)
		if orphans.SampledItems, err = sample("hosts with no superordinate domain", `SELECT c.name`+orphaned+` LIMIT 50`, "host"); err != nil {
			return nil, err
		}
	}
	return checks(), nil
}
