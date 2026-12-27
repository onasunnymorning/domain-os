package services

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/go-pg/pg/v10"
)

// HostImportVerification compares what an import staged for a TLD's hosts
// with what the database holds afterwards. Hosts are per registrar (ADR
// 0006), so an import stages more host objects than the deposit held and
// links each domain to its own registrar's; the gate checks the staged
// database, and this checks that the database came out the same.
type HostImportVerification struct {
	// StagedHosts is the number of staged host objects, one a (name, clid).
	// LinkedHosts is the number of stored hosts a domain of the TLD uses.
	// Every staged host is used by a domain, so the two are equal.
	StagedHosts, LinkedHosts int64
	// StagedLinks is the number of staged links whose domain and
	// nameserver are both staged; StoredLinks the links of the TLD's
	// domains.
	StagedLinks, StoredLinks int64
	// CrossSponsorLinks is the number of stored links of the TLD's domains
	// that end at a host of another registrar.
	CrossSponsorLinks int64
	// StagedAddresses is the number of addresses staged for hosts that are
	// imported with them; StoredAddresses the addresses of the hosts the
	// TLD's domains use.
	StagedAddresses, StoredAddresses int64
	// AddressesUnderAnothersDomain is the number of stored hosts the TLD's
	// domains use that have addresses and lie under a domain of the TLD
	// that another registrar sponsors.
	AddressesUnderAnothersDomain int64
}

// importedTables are the tables an import writes in bulk and the
// verification then joins.
var importedTables = []string{"domains", "hosts", "domain_hosts", "host_addresses"}

// analyzeLockWait is how long RefreshStatistics waits for a table that
// something else holds (a VACUUM, an index build, a migration) before it
// gives that table up.
var analyzeLockWait = "10s"

// RefreshStatistics has Postgres sample the tables an import wrote, so that
// the planner knows the TLD's rows are there. Autovacuum does this only once
// a tenth of a table has changed, which an import of a small TLD into a
// large table never reaches: the planner then still expects one domain of
// the TLD, joins the TLD's domains to its hosts row by row, and a count that
// takes milliseconds does not finish. ANALYZE reads a sample, so it takes
// about as long on a large table as on a small one, and it changes no row.
//
// Two things would make it look done when it is not, and both are errors
// here. Postgres only warns when a role analyses a table it may not, and
// analyses nothing: the role is checked first. And ANALYZE waits for a
// table that maintenance holds, for as long as the connection lets it and
// once more for every retry: it runs in a transaction, which the driver does
// not retry, and waits analyzeLockWait at most.
func (s *DirectDBImporter) RefreshStatistics(ctx context.Context) error {
	for _, table := range importedTables {
		var may bool
		if _, err := s.PG.QueryOneContext(ctx, pg.Scan(&may), mayAnalyzeQuery, table); err != nil {
			return fmt.Errorf("RefreshStatistics: look up who may analyse %s: %w", table, err)
		}
		if !may {
			return fmt.Errorf("RefreshStatistics: the import role may not analyse %s: Postgres would warn and analyse nothing", table)
		}
		if err := s.PG.RunInTransaction(ctx, func(tx *pg.Tx) error {
			if _, err := tx.ExecContext(ctx, `SET LOCAL lock_timeout = '`+analyzeLockWait+`'`); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `ANALYZE `+table)
			return err
		}); err != nil {
			return fmt.Errorf("RefreshStatistics: analyze %s: %w", table, err)
		}
	}
	return nil
}

// mayAnalyzeQuery says whether the connected role may analyse the table
// named by its one argument: it owns the table or the database, as a member
// of the owning role or as a superuser, or, where the server has the
// privilege (PostgreSQL 17), it holds MAINTAIN on the table. It returns no
// row for a table that does not exist.
const mayAnalyzeQuery = `
	SELECT pg_has_role(c.relowner, 'USAGE')
		OR (SELECT pg_has_role(d.datdba, 'USAGE') FROM pg_database d WHERE d.datname = current_database())
		OR (current_setting('server_version_num')::int >= 170000
			AND EXISTS (
				SELECT 1 FROM aclexplode(c.relacl) a
				WHERE a.privilege_type = 'MAINTAIN' AND (a.grantee = 0 OR pg_has_role(a.grantee, 'USAGE'))))
	FROM pg_class c
	WHERE c.oid = to_regclass(?)`

// CountDomains counts the stored domains of tld, all of them: the domain
// list's count stops at entities.DomainCountCap, which a verification that
// compares the number with a deposit's cannot use. Call RefreshStatistics
// first after an import if the count has to be fast: without it the count
// may read the whole table.
func (s *DirectDBImporter) CountDomains(ctx context.Context, tld string) (int64, error) {
	var n int64
	if _, err := s.PG.QueryOneContext(ctx, pg.Scan(&n), `SELECT COUNT(*) FROM domains WHERE tld_name = ?`, tld); err != nil {
		return 0, fmt.Errorf("CountDomains: count the stored domains of %s: %w", tld, err)
	}
	return n, nil
}

// VerifyHostImport counts, for tld, the staged hosts, links and addresses
// and what the database holds of them. It reads and changes nothing. Call
// RefreshStatistics first after an import: see there.
func (s *DirectDBImporter) VerifyHostImport(ctx context.Context, sqliteDB *sql.DB, tld string) (HostImportVerification, error) {
	var v HostImportVerification

	staged := func(dest *int64, what, query string) error {
		if err := sqliteDB.QueryRowContext(ctx, query).Scan(dest); err != nil {
			return fmt.Errorf("VerifyHostImport: count staged %s: %w", what, err)
		}
		return nil
	}
	hasStaged := func(table string) (bool, error) {
		var n int64
		if err := sqliteDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&n); err != nil {
			return false, fmt.Errorf("VerifyHostImport: look for staged table %s: %w", table, err)
		}
		return n > 0, nil
	}
	if err := staged(&v.StagedHosts, "hosts", `SELECT COUNT(*) FROM (SELECT DISTINCT name, TRIM(clid) FROM hosts)`); err != nil {
		return v, err
	}
	if err := staged(&v.StagedLinks, "links", `
		SELECT COUNT(*) FROM (
			SELECT DISTINCT dn.domain_name, dn.nameserver
			FROM domain_nameservers dn
			JOIN domains d ON d.name = dn.domain_name
			WHERE EXISTS (SELECT 1 FROM hosts h WHERE h.name = dn.nameserver))`); err != nil {
		return v, err
	}
	addressed, err := hasStaged("host_addresses")
	if err != nil {
		return v, err
	}
	if addressed {
		without, err := hasStaged(StagedHostsWithoutAddressesTable)
		if err != nil {
			return v, err
		}
		kept := ``
		if without {
			kept = ` WHERE NOT EXISTS (SELECT 1 FROM ` + StagedHostsWithoutAddressesTable + ` x WHERE x.name = h.name AND TRIM(x.clid) = TRIM(h.clid))`
		}
		if err := staged(&v.StagedAddresses, "addresses", `
			SELECT COUNT(*) FROM (
				SELECT DISTINCT h.name, TRIM(h.clid), a.ip_address
				FROM host_addresses a JOIN hosts h ON h.name = a.host_name`+kept+`)`); err != nil {
			return v, err
		}
	}

	// The hosts a domain of the TLD uses.
	const linked = `SELECT dh.host_ro_id FROM domain_hosts dh JOIN domains d ON d.ro_id = dh.domain_ro_id WHERE d.tld_name = ?`
	stored := func(dest *int64, what, query string, params ...any) error {
		if _, err := s.PG.QueryOneContext(ctx, pg.Scan(dest), query, params...); err != nil {
			return fmt.Errorf("VerifyHostImport: count stored %s: %w", what, err)
		}
		return nil
	}
	if err := stored(&v.StoredLinks, "links", `SELECT COUNT(*) FROM (`+linked+`) l`, tld); err != nil {
		return v, err
	}
	if err := stored(&v.LinkedHosts, "hosts", `SELECT COUNT(DISTINCT l.host_ro_id) FROM (`+linked+`) l`, tld); err != nil {
		return v, err
	}
	if err := stored(&v.CrossSponsorLinks, "cross-sponsor links", `
		SELECT COUNT(*)
		FROM domain_hosts dh
		JOIN domains d ON d.ro_id = dh.domain_ro_id
		JOIN hosts h ON h.ro_id = dh.host_ro_id
		WHERE d.tld_name = ? AND h.cl_id <> d.cl_id`, tld); err != nil {
		return v, err
	}
	if err := stored(&v.StoredAddresses, "addresses", `
		SELECT COUNT(*) FROM host_addresses ha WHERE ha.host_ro_id IN (`+linked+`)`, tld); err != nil {
		return v, err
	}
	// The name registered in the TLD that a host is at or below is its last
	// label before the TLD, and the TLD.
	if err := stored(&v.AddressesUnderAnothersDomain, "hosts with addresses under another registrar's domain", `
		SELECT COUNT(*)
		FROM hosts h
		JOIN domains p ON p.tld_name = ?
			AND p.name = substring(left(h.name, length(h.name) - length(?) - 1) from '[^.]+$') || '.' || ?
		WHERE right(h.name, length(?) + 1) = '.' || ?
		  AND p.cl_id <> h.cl_id
		  AND EXISTS (SELECT 1 FROM host_addresses ha WHERE ha.host_ro_id = h.ro_id)
		  AND h.ro_id IN (`+linked+`)`, tld, tld, tld, tld, tld, tld); err != nil {
		return v, err
	}
	return v, nil
}
